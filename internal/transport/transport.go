// Package transport carries protocol messages over WebSocket and TLS.
package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/coder/websocket"

	"derslik/internal/netguard"
	"derslik/internal/protocol"
)

const (
	writeTimeout = 10 * time.Second
	pingInterval = 10 * time.Second
	dialTimeout  = 5 * time.Second
)

// CloseUpdateRequired tells the student its version does not match.
const CloseUpdateRequired websocket.StatusCode = 4001

// Conn is one WebSocket that accepts messages from a single direction.
type Conn struct {
	ws *websocket.Conn
	in protocol.Direction
}

func newConn(ws *websocket.Conn, in protocol.Direction) *Conn {
	limit := int64(protocol.MaxText)
	if protocol.CarriesFrames(in) {
		limit = protocol.MaxFrame
	}
	ws.SetReadLimit(limit)
	return &Conn{ws, in}
}

// Dial connects to a teacher. in is the direction expected from it.
func Dial(ctx context.Context, addr netip.AddrPort, cfg *tls.Config, policy netguard.Policy, in protocol.Direction) (*Conn, *tls.ConnectionState, error) {
	if !policy.Allows(addr.Addr()) {
		return nil, nil, netguard.ErrNotLocal
	}
	ctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	// No proxy and no redirects: the connection goes straight to addr.
	client := &http.Client{
		Transport:     &http.Transport{TLSClientConfig: cfg, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	ws, resp, err := websocket.Dial(ctx, "wss://"+addr.String()+"/", &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		return nil, nil, err
	}
	if resp.TLS == nil {
		ws.CloseNow()
		return nil, nil, errors.New("TLS bağlantısı yok")
	}
	return newConn(ws, in), resp.TLS, nil
}

// Serve accepts WebSocket connections on ln until it is closed.
func Serve(ln net.Listener, cfg *tls.Config, policy netguard.Policy, in protocol.Direction, handle func(ctx context.Context, c *Conn, cs *tls.ConnectionState, from netip.Addr)) error {
	srv := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    8 << 10,
		ErrorLog:          log.New(io.Discard, "", 0), // rejected handshakes are expected noise
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			from, err := netip.ParseAddrPort(r.RemoteAddr)
			if err != nil || r.TLS == nil || r.Header.Get("Origin") != "" { // no browser may connect
				http.Error(w, "", http.StatusForbidden)
				return
			}
			ws, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer ws.CloseNow()
			handle(r.Context(), newConn(ws, in), r.TLS, from.Addr().Unmap())
		}),
	}
	err := srv.Serve(tls.NewListener(policy.Listener(ln), cfg))
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (c *Conn) Send(ctx context.Context, m protocol.Message) error {
	b, err := protocol.Encode(m)
	if err != nil {
		return err
	}
	return c.write(ctx, websocket.MessageText, b)
}

// SendFrame sends bytes made by protocol.EncodeFrame.
func (c *Conn) SendFrame(ctx context.Context, b []byte) error {
	return c.write(ctx, websocket.MessageBinary, b)
}

func (c *Conn) write(ctx context.Context, t websocket.MessageType, b []byte) error {
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return c.ws.Write(ctx, t, b)
}

// Recv returns either a message or a binary one: a picture or a piece of a
// file. Anything invalid is an error, and the caller must then drop the
// connection.
func (c *Conn) Recv(ctx context.Context) (protocol.Message, protocol.Binary, error) {
	t, b, err := c.ws.Read(ctx)
	if err != nil {
		return nil, nil, err
	}
	if t == websocket.MessageText {
		m, err := protocol.Decode(c.in, b)
		return m, nil, err
	}
	bin, err := protocol.DecodeBinary(c.in, b)
	if err != nil {
		return nil, nil, err
	}
	return nil, bin, nil
}

// SendChunk sends a piece of a file made by protocol.EncodeChunk.
func (c *Conn) SendChunk(ctx context.Context, b []byte) error {
	return c.write(ctx, websocket.MessageBinary, b)
}

// RecvMessage waits for one message of type T.
func RecvMessage[T protocol.Message](ctx context.Context, c *Conn) (T, error) {
	var zero T
	m, _, err := c.Recv(ctx)
	if err != nil {
		return zero, err
	}
	got, ok := m.(T)
	if !ok {
		return zero, fmt.Errorf("%w: beklenmeyen sıra", protocol.ErrInvalid)
	}
	return got, nil
}

// KeepAlive pings until the peer stops answering or ctx ends. Someone must be
// reading from the connection meanwhile.
func (c *Conn) KeepAlive(ctx context.Context) error {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, pingInterval)
			err := c.ws.Ping(pctx)
			cancel()
			if err != nil {
				return err
			}
		}
	}
}

// Close says goodbye with a code; CloseNow drops the connection.
func (c *Conn) Close(code websocket.StatusCode, reason string) { c.ws.Close(code, reason) }
func (c *Conn) CloseNow()                                      { c.ws.CloseNow() }
