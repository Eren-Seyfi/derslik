package teacher

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"os"
	"sync/atomic"
	"time"

	"derslik/internal/identity"
	"derslik/internal/protocol"
	"derslik/internal/release"
	"derslik/internal/transport"
)

// What became of the update of one student computer.
const (
	UpdateSending    = "sending"
	UpdateInstalling = "installing" // the student took it and is installing
	UpdateFailed     = "failed"
)

const (
	EventUpdateSent   = "update_sent"
	EventUpdateFailed = "update_failed"

	updateAnswerTime = 60 * time.Second
	reasonLost       = "Bağlantı koptu."
	reasonNoAnswer   = "Öğrenci yanıt vermedi."
)

// DeviceUpdate is the update shown on a tile.
type DeviceUpdate struct {
	State   string `json:"state"`
	Percent int    `json:"percent"`
	Reason  string `json:"reason"`
}

// updateDelivery is one sending of the update file to one student.
type updateDelivery struct {
	id      uint32
	version string
	size    int64
	sent    atomic.Int64
	state   string
	reason  string
	result  chan protocol.UpdateResult
}

var errFileChanged = errors.New("Güncelleme dosyası gönderilirken değişti.")

var errNoUpdate = errors.New("Önce bu bilgisayarın sürümündeki güncelleme dosyasını seçin.")

// noteHello takes what a hello says about updates. The caller holds mu.
func (s *Server) noteHello(fp identity.Fingerprint, h protocol.Hello) {
	s.versions[fp] = h.AppVersion
	own := s.ownVersion()
	if h.AppVersion == own {
		delete(s.updates, fp)
		delete(s.failedUpdate, fp)
		return
	}
	if o := h.LastUpdate; o != nil && o.Error != "" && o.Version == own && !o.At.Equal(s.setAside[fp]) {
		s.reported[fp] = o.At
		s.failedUpdate[fp] = own
		if d := s.updates[fp]; d == nil || d.state != UpdateSending {
			s.updates[fp] = &updateDelivery{version: own, state: UpdateFailed, reason: o.Error}
		}
	}
}

// startUpdate begins a sending to a student at version, if it is due. The
// caller holds mu.
func (s *Server) startUpdate(fp identity.Fingerprint, version string) *updateDelivery {
	own := s.ownVersion()
	if len(s.cfg.ReleaseKey) == 0 || s.update == nil || s.update.h.Version != own || !release.Newer(own, version) ||
		s.updateBusy() != "" || s.failedUpdate[fp] == own {
		return nil
	}
	if d := s.updates[fp]; d != nil && d.state == UpdateSending {
		return nil
	}
	fi, err := os.Stat(s.update.path)
	if err != nil {
		return nil
	}
	s.updateID++
	d := &updateDelivery{id: s.updateID, version: own, size: fi.Size(), state: UpdateSending, result: make(chan protocol.UpdateResult, 1)}
	s.updates[fp] = d
	return d
}

// sendUpdate sends the file and waits for the answer. Writes use the
// connection's context; a stop is noticed between pieces. Nothing is sent
// before welcomed closes; nil means Welcome is already written.
func (s *Server) sendUpdate(ctx context.Context, c *transport.Conn, fp identity.Fingerprint, d *updateDelivery, welcomed <-chan struct{}) {
	s.cfg.OnChange()
	var err error
	if welcomed != nil {
		select {
		case <-welcomed:
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	if err == nil {
		err = s.transferUpdate(ctx, c, d)
	}
	if err == nil {
		t := time.NewTimer(updateAnswerTime)
		defer t.Stop()
		select {
		case r := <-d.result:
			if !r.OK {
				err = errors.New(r.Reason)
			}
		case <-ctx.Done():
			err = errors.New(reasonLost)
		case <-t.C:
			err = errors.New(reasonNoAnswer)
			c.Send(ctx, protocol.UpdateCancel{UpdateID: d.id})
		}
	} else if !errors.Is(err, errFileChanged) {
		err = errors.New(reasonLost) // the connection broke while sending
	}
	s.mu.Lock()
	switch {
	case err == nil:
		d.state = UpdateInstalling
	case err.Error() == reasonLost:
		d.state, d.reason = UpdateFailed, reasonLost // not the student's fault: tried again
	default:
		d.state, d.reason = UpdateFailed, err.Error()
		s.failedUpdate[fp] = d.version
	}
	s.mu.Unlock()
	if err == nil {
		s.record(EventUpdateSent, fp, d.version)
		s.cfg.Log.Info("güncelleme gönderildi", "cihaz", fp.Short(), "sürüm", d.version)
	} else {
		s.record(EventUpdateFailed, fp, err.Error())
		s.cfg.Log.Warn("güncelleme gönderilemedi", "cihaz", fp.Short(), "hata", err)
	}
	s.cfg.OnChange()
}

func (s *Server) transferUpdate(ctx context.Context, c *transport.Conn, d *updateDelivery) error {
	s.mu.Lock()
	path := s.update.path
	s.mu.Unlock()
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := c.Send(ctx, protocol.UpdateOffer{UpdateID: d.id, Version: d.version, Size: d.size}); err != nil {
		return err
	}
	buf := make([]byte, protocol.ChunkSize)
	r := io.LimitReader(f, d.size)
	var seq uint32
	for left := d.size; left > 0; {
		if ctx.Err() != nil || s.ctx.Err() != nil {
			return context.Canceled
		}
		n, err := io.ReadFull(r, buf[:min(int64(len(buf)), left)])
		if err != nil {
			return errFileChanged
		}
		b, err := protocol.EncodeUpdateChunk(protocol.UpdateChunk{UpdateID: d.id, Seq: seq, Data: buf[:n]})
		if err != nil {
			return err
		}
		if err := c.SendChunk(ctx, b); err != nil {
			return err
		}
		seq++
		left -= int64(n)
		d.sent.Add(int64(n))
	}
	return c.Send(ctx, protocol.UpdateEnd{UpdateID: d.id})
}

func (s *Server) onUpdateResult(fp identity.Fingerprint, m protocol.UpdateResult) {
	s.mu.Lock()
	d := s.updates[fp]
	s.mu.Unlock()
	if d != nil && d.id == m.UpdateID && d.result != nil {
		select {
		case d.result <- m:
		default:
		}
	}
}

// onUpdateRequest offers the update again to a student who asks.
func (s *Server) onUpdateRequest(ctx context.Context, c *transport.Conn, fp identity.Fingerprint) {
	s.mu.Lock()
	delete(s.failedUpdate, fp)
	if at, ok := s.reported[fp]; ok {
		s.setAside[fp] = at
	}
	d := s.startUpdate(fp, s.versions[fp])
	s.mu.Unlock()
	if d != nil {
		go s.sendUpdate(ctx, c, fp, d, nil) // it asked after its Welcome
	}
}

// UpdateStudents sends the update to every connected student of an older
// version, also to those that failed before. Those not connected get it when
// they connect. It returns how many it started.
func (s *Server) UpdateStudents() (int, error) {
	s.mu.Lock()
	if busy := s.updateBusy(); busy != "" {
		s.mu.Unlock()
		return 0, errUpdateBusy
	}
	if len(s.cfg.ReleaseKey) == 0 {
		s.mu.Unlock()
		return 0, errNoKey
	}
	if s.update == nil || s.update.h.Version != s.ownVersion() {
		s.mu.Unlock()
		return 0, errNoUpdate
	}
	clear(s.failedUpdate)
	for fp, at := range s.reported {
		s.setAside[fp] = at
	}
	type start struct {
		sess *session
		d    *updateDelivery
	}
	var starts []start
	for fp, sess := range s.sessions {
		if d := s.startUpdate(fp, sess.version); d != nil {
			starts = append(starts, start{sess, d})
		}
	}
	s.mu.Unlock()
	for _, st := range starts {
		go s.sendUpdate(st.sess.ctx, st.sess.conn, st.sess.fp, st.d, st.sess.welcomed)
	}
	s.cfg.OnChange()
	return len(starts), nil
}

// serveUpdateOnly serves a student of another protocol that is due an
// update. Nothing but update messages is sent or taken: no watching, no
// control, no lock, no files.
func (s *Server) serveUpdateOnly(ctx context.Context, c *transport.Conn, fp identity.Fingerprint, from netip.Addr, d *updateDelivery) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	s.mu.Lock()
	s.updateOnly[fp]++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.updateOnly[fp]--; s.updateOnly[fp] <= 0 {
			delete(s.updateOnly, fp)
		}
		s.mu.Unlock()
		s.cfg.OnChange()
	}()
	s.cfg.Log.Info("eski sürümdeki öğrenci güncelleniyor", "cihaz", fp.Short(), "adres", from)
	if err := c.Send(ctx, protocol.Welcome{Protocol: protocol.Version, AppVersion: s.ownVersion()}); err != nil {
		s.mu.Lock()
		d.state, d.reason = UpdateFailed, reasonLost
		s.mu.Unlock()
		return
	}
	go func() {
		for {
			m, _, err := c.Recv(ctx)
			if err != nil {
				cancel()
				return
			}
			switch m := m.(type) {
			case protocol.UpdateResult:
				s.onUpdateResult(fp, m)
			case protocol.UpdateRequest:
			default:
				cancel()
				return
			}
		}
	}()
	s.sendUpdate(ctx, c, fp, d, nil)
	<-ctx.Done() // the student closes once it has its answer
}
