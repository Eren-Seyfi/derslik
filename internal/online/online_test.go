package online

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"derslik/internal/release"
)

type asset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

// server answers the release question with body and serves /file.
func server(t *testing.T, handle func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, Source) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(handle))
	t.Cleanup(srv.Close)
	c := srv.Client()
	c.CheckRedirect = NewClient().CheckRedirect
	return srv, Source{API: srv.URL, Repo: "a/b", Client: c}
}

func releaseJSON(assets ...asset) []byte { return releaseWithNotes("", assets...) }

func releaseWithNotes(notes string, assets ...asset) []byte {
	b, _ := json.Marshal(map[string]any{"tag_name": "v1", "draft": false, "prerelease": false, "body": notes, "assets": assets})
	return b
}

func notesOf(t *testing.T, notes string) string {
	t.Helper()
	var srv *httptest.Server
	srv, src := server(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write(releaseWithNotes(notes, asset{"Sinif-0.11.0.sinifguncelleme", 10, srv.URL + "/file"}))
	})
	l, err := src.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return l.Notes
}

func TestLatestNotes(t *testing.T) {
	if got := notesOf(t, "Yenilikler\n- a"); got != "Yenilikler\n- a" {
		t.Fatalf("notes %q", got)
	}
}

func TestLatestNotesCut(t *testing.T) {
	got := notesOf(t, strings.Repeat("ş", 9000))
	if !utf8.ValidString(got) || len(got) > MaxNotes+len("…") || !strings.HasSuffix(got, "…") {
		t.Fatalf("len %d valid %v", len(got), utf8.ValidString(got))
	}
}

func TestLatestPicksUpdateAsset(t *testing.T) {
	var path, agent string
	var srv *httptest.Server
	srv, src := server(t, func(w http.ResponseWriter, r *http.Request) {
		path, agent = r.URL.Path, r.Header.Get("User-Agent")
		w.Write(releaseJSON(
			asset{"SinifKurulum.exe", 99, srv.URL + "/k"},
			// What a release carries besides the update file.
			asset{"Sinif-Kurulum-0.11.0-windows-amd64.exe", 99, srv.URL + "/k"},
			asset{"Sinif-Ogretmen-0.11.0-windows-amd64.exe", 99, srv.URL + "/t"},
			asset{"SHA256SUMS", 9, srv.URL + "/s"},
			asset{"manifest.json", 9, srv.URL + "/m"},
			asset{"Sinif-0.11.0.sinifguncelleme", 1234, srv.URL + "/file"},
		))
	})
	l, err := src.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if l != (Latest{Version: "0.11.0", URL: srv.URL + "/file", Size: 1234}) {
		t.Fatalf("got %+v", l)
	}
	if path != "/repos/a/b/releases/latest" || !strings.HasPrefix(agent, "sinif/") {
		t.Fatalf("path %q agent %q", path, agent)
	}
}

func TestLatestRefuses(t *testing.T) {
	good := "https://example.org/f"
	cases := []struct {
		name string
		body []byte
		code int
		want error
	}{
		{"no asset", releaseJSON(asset{"SinifKurulum.exe", 1, good}), 200, ErrNoRelease},
		{"draft", []byte(`{"draft":true,"assets":[{"name":"Sinif-0.11.0.sinifguncelleme","size":1,"browser_download_url":"` + good + `"}]}`), 200, ErrNoRelease},
		{"path", releaseJSON(asset{"Sinif-../x.sinifguncelleme", 1, good}), 200, ErrBadRelease},
		{"short version", releaseJSON(asset{"Sinif-1.2.sinifguncelleme", 1, good}), 200, ErrBadRelease},
		{"empty", releaseJSON(asset{"Sinif-0.11.0.sinifguncelleme", 0, good}), 200, ErrBadRelease},
		{"huge", releaseJSON(asset{"Sinif-0.11.0.sinifguncelleme", release.MaxSize + 1, good}), 200, ErrBadRelease},
		{"plain", releaseJSON(asset{"Sinif-0.11.0.sinifguncelleme", 1, "http://example.org/f"}), 200, ErrBadRelease},
		{"json", []byte(`{"assets":`), 200, ErrBadRelease},
		{"long", append([]byte(`{"x":"`), bytes.Repeat([]byte("a"), 1<<20+10)...), 200, ErrBadRelease},
		{"limit", []byte(`{}`), 403, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, src := server(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.code)
				w.Write(c.body)
			})
			_, err := src.Latest(context.Background())
			if err == nil {
				t.Fatal("accepted")
			}
			if c.want != nil && !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if c.want == nil && (errors.Is(err, ErrNoRelease) || errors.Is(err, ErrBadRelease)) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestDownloadExactSize(t *testing.T) {
	data := bytes.Repeat([]byte{7}, 1000)
	srv, src := server(t, func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
	for _, size := range []int64{1000, 999, 1001} {
		var out bytes.Buffer
		var last int64
		err := src.Download(context.Background(), Latest{Version: "0.11.0", URL: srv.URL + "/file", Size: size}, &out, func(n int64) { last = n })
		if size == 1000 {
			if err != nil || !bytes.Equal(out.Bytes(), data) || last != 1000 {
				t.Fatalf("err %v len %d last %d", err, out.Len(), last)
			}
		} else if err == nil {
			t.Fatalf("size %d accepted", size)
		}
	}
}

func TestDownloadRefusesPlainRedirect(t *testing.T) {
	srv, src := server(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.org/f", http.StatusFound)
	})
	err := src.Download(context.Background(), Latest{Version: "0.11.0", URL: srv.URL + "/file", Size: 1}, &bytes.Buffer{}, nil)
	if err == nil {
		t.Fatal("followed a plain redirect")
	}
}

func TestPage(t *testing.T) {
	if got := GitHub("a/b").Page(); got != fmt.Sprintf("https://github.com/%s/releases/latest", "a/b") {
		t.Fatal(got)
	}
}
