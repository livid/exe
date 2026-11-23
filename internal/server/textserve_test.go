package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"exe/internal/config"
)

// TestTextServed: the desk's page, a shared block, a vendored script, an
// app's page and script and the app list go out tagged and, to a browser
// that takes it, gzipped; a copy that is current is answered 304, plain
// or gzipped, and the gzipped one is the plain one packed.
func TestTextServed(t *testing.T) {
	s := New(&config.Config{}, nil, nil, "", t.TempDir())
	get := func(path, enc, match string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if enc != "" {
			r.Header.Set("Accept-Encoding", enc)
		}
		if match != "" {
			r.Header.Set("If-None-Match", match)
		}
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, r)
		return rec
	}
	for _, c := range []struct{ path, ctype string }{
		{"/", "text/html"},
		{"/platinum/tokens.css", "text/css"},
		{"/platinum/scrollbar.css", "text/css"},
		{"/platinum/menu.js", "text/javascript"},
		{"/ui/vendor/xterm.js", "text/javascript"},
		{"/ui/cde.js", "text/javascript"},
		{"/apps/activity/", "text/html"},
		{"/apps/macos9/app.js", "text/javascript"},
		{"/v1/apps", "application/json"},
	} {
		plain := get(c.path, "", "")
		if plain.Code != 200 || plain.Header().Get("Content-Encoding") != "" || plain.Header().Get("ETag") == "" {
			t.Errorf("%s plain: %d %q tag %q", c.path, plain.Code, plain.Header().Get("Content-Encoding"), plain.Header().Get("ETag"))
			continue
		}
		if !strings.HasPrefix(plain.Header().Get("Content-Type"), c.ctype) {
			t.Errorf("%s: Content-Type %q", c.path, plain.Header().Get("Content-Type"))
		}
		z := get(c.path, "gzip, deflate, br", "")
		if z.Code != 200 || z.Header().Get("Content-Encoding") != "gzip" {
			t.Errorf("%s gzip: %d %q", c.path, z.Code, z.Header().Get("Content-Encoding"))
			continue
		}
		zr, err := gzip.NewReader(bytes.NewReader(z.Body.Bytes()))
		if err != nil {
			t.Errorf("%s: %v", c.path, err)
			continue
		}
		if b, _ := io.ReadAll(zr); !bytes.Equal(b, plain.Body.Bytes()) {
			t.Errorf("%s: the gzipped copy is not the plain one (%d bytes against %d)", c.path, len(b), plain.Body.Len())
		}
		if z.Header().Get("ETag") == plain.Header().Get("ETag") {
			t.Errorf("%s: the plain and the gzipped copy share the tag %s", c.path, z.Header().Get("ETag"))
		}
		if !strings.Contains(z.Header().Get("Vary"), "Accept-Encoding") || z.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: Vary %q, Cache-Control %q", c.path, z.Header().Get("Vary"), z.Header().Get("Cache-Control"))
		}
		for _, k := range []struct{ enc, tag string }{{"gzip", z.Header().Get("ETag")}, {"", plain.Header().Get("ETag")}} {
			if again := get(c.path, k.enc, k.tag); again.Code != 304 || again.Body.Len() != 0 {
				t.Errorf("%s %q with its tag: %d, %d bytes", c.path, k.enc, again.Code, again.Body.Len())
			}
		}
		t.Logf("%s: %d bytes, %d gzipped", c.path, plain.Body.Len(), z.Body.Len())
	}
	// the Tailscale status is gzipped, untagged: its checked_at moves
	if z := get("/v1/tailscale", "gzip", ""); z.Code == 200 && z.Body.Len() >= gzipLeast && z.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("/v1/tailscale: %q", z.Header().Get("Content-Encoding"))
	}
}
