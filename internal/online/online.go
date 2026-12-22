// Package online asks GitHub for the newest release of the program and
// downloads its update file. It is the program's only way to the internet, and
// only the teacher program uses it. Nothing here is trusted: the file is
// believed only once its signature is checked (internal/release).
package online

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"derslik/internal/config"
	"derslik/internal/release"
)

var (
	ErrNoRelease  = errors.New("GitHub'da güncelleme dosyası yok")
	ErrBadRelease = errors.New("GitHub'ın yanıtı beklenen biçimde değil")
)

const (
	maxAnswer     = 1 << 20
	askTimeout    = 15 * time.Second
	fetchTimeout  = 10 * time.Minute
	maxRedirects  = 5
	assetPrefix   = "Sinif-"
	defaultAPI    = "https://api.github.com"
	connectWithin = 10 * time.Second
)

// MaxNotes is the most bytes of release notes kept; longer notes are cut.
const MaxNotes = 8 << 10

// Source is a GitHub repository with releases.
type Source struct {
	API    string // https://api.github.com, a test server in tests
	Repo   string // owner/name
	Client *http.Client
}

func GitHub(repo string) Source { return Source{API: defaultAPI, Repo: repo, Client: NewClient()} }

// NewClient connects only over HTTPS, also after a redirect.
func NewClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         (&net.Dialer{Timeout: connectWithin}).DialContext,
			TLSHandshakeTimeout: connectWithin,
		},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("çok fazla yönlendirme")
			}
			if r.URL.Scheme != "https" {
				return errors.New("yalnızca https adreslere gidilir")
			}
			return nil
		},
	}
}

// Latest is the update file of the newest release.
type Latest struct {
	Version string
	URL     string
	Size    int64
	Notes   string // the release's notes as GitHub has them, plain text
}

// cutNotes keeps at most MaxNotes bytes, cut where a character starts.
func cutNotes(s string) string {
	if len(s) <= MaxNotes {
		return s
	}
	end := MaxNotes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + "…"
}

// Page is where people download the program by hand.
func (s Source) Page() string { return "https://github.com/" + s.Repo + "/releases/latest" }

func (s Source) get(ctx context.Context, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "sinif/"+config.Version)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub %d yanıtı verdi", resp.StatusCode)
	}
	return resp, nil
}

// Latest asks for the newest release that is neither a draft nor a pre-release.
func (s Source) Latest(ctx context.Context) (Latest, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	resp, err := s.get(ctx, s.API+"/repos/"+s.Repo+"/releases/latest")
	if err != nil {
		return Latest{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer+1))
	if err != nil {
		return Latest{}, err
	}
	if len(body) > maxAnswer {
		return Latest{}, ErrBadRelease
	}
	var answer struct {
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Body       string `json:"body"`
		Assets     []struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return Latest{}, fmt.Errorf("%w (%v)", ErrBadRelease, err)
	}
	if answer.Draft || answer.Prerelease {
		return Latest{}, ErrNoRelease
	}
	for _, a := range answer.Assets {
		if !strings.HasPrefix(a.Name, assetPrefix) || !strings.HasSuffix(a.Name, release.Extension) {
			continue
		}
		version := strings.TrimSuffix(strings.TrimPrefix(a.Name, assetPrefix), release.Extension)
		u, err := url.Parse(a.URL)
		if !release.Valid(version) || a.Size <= 0 || a.Size > release.MaxSize || err != nil || u.Scheme != "https" || u.Host == "" {
			return Latest{}, ErrBadRelease
		}
		return Latest{Version: version, URL: a.URL, Size: a.Size, Notes: cutNotes(answer.Body)}, nil
	}
	return Latest{}, ErrNoRelease
}

// Download writes exactly l.Size bytes of the file to w. progress, if set,
// hears how many bytes are written so far.
func (s Source) Download(ctx context.Context, l Latest, w io.Writer, progress func(done int64)) error {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	resp, err := s.get(ctx, l.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var done int64
	buf := make([]byte, 64<<10)
	body := io.LimitReader(resp.Body, l.Size+1)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if done+int64(n) > l.Size {
				return errors.New("dosya beklenenden büyük")
			}
			if _, err := w.Write(buf[:n]); err != nil {
				return err
			}
			done += int64(n)
			if progress != nil {
				progress(done)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	if done != l.Size {
		return errors.New("dosya eksik indi")
	}
	return nil
}
