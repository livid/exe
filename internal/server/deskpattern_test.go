package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"exe/internal/config"
	"exe/internal/theme"
)

// the tile the desk's sheet gives its body
var regexpBodyTile = regexp.MustCompile(`\nbody \{[^}]*?url\(data:image/png;base64,([A-Za-z0-9+/=]+)\)`)

// The patterns are the 68 the Mac OS 9 guest's Appearance panel lists, in
// its order, each tile the size the list says, Mac OS Default the desk's
// own tile byte for byte (the one its sheet has tiled all along).
func TestDeskPatternSet(t *testing.T) {
	if len(deskPatterns) != 68 {
		t.Fatalf("%d patterns, want the panel's 68", len(deskPatterns))
	}
	if !sort.SliceIsSorted(deskPatterns, func(i, j int) bool { return deskPatterns[i].Name < deskPatterns[j].Name }) {
		t.Error("the patterns are not in the panel's order")
	}
	for _, p := range deskPatterns {
		img, err := png.Decode(bytes.NewReader(deskPatternTile(p.ID, false)))
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if b := img.Bounds(); b.Dx() != p.W || b.Dy() != p.H {
			t.Errorf("%s is %v, the list says %d × %d", p.ID, b, p.W, p.H)
		}
		if p.Bytes <= 0 {
			t.Errorf("%s: no size", p.ID)
		}
	}
	// the sheet's tile, out of its data: URL, is the guest's Mac OS Default
	m := regexpBodyTile.FindSubmatch(uiHTML)
	if m == nil {
		t.Fatal("no tile in the desk's body rule")
	}
	sheet, _ := base64.StdEncoding.DecodeString(string(m[1]))
	a, err1 := png.Decode(bytes.NewReader(sheet))
	b, err2 := png.Decode(bytes.NewReader(deskPatternTile(defaultDeskPattern, false)))
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				t.Fatalf("Mac OS Default differs from the sheet's tile at %d,%d", x, y)
			}
		}
	}
}

// Set Desktop: a pattern of the set is saved, the default is saved as
// none, one the node lacks is refused, a newer exe's stays through
// another save; and every desk hears a change, and only a change.
func TestConfigDesktopPattern(t *testing.T) {
	home := t.TempDir()
	t.Setenv("EXE_HOME", home)
	if filepath.Dir(config.Path()) != home {
		t.Fatalf("config path %s is not the test's", config.Path())
	}
	s := New(config.Default(), nil, nil, "", home)
	ch := make(chan []byte, 8)
	s.ui.mu.Lock()
	s.ui.subs = map[chan []byte]struct{}{ch: {}}
	s.ui.mu.Unlock()
	put := func(body string, code int, heard string) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("PUT", "/v1/config", bytes.NewBufferString(body)))
		if rec.Code != code {
			t.Fatalf("%s: %d, want %d", body, rec.Code, code)
		}
		select {
		case ev := <-ch:
			if string(ev) != heard {
				t.Errorf("%s: the desks heard %s, want %s", body, ev, heard)
			}
		default:
			if heard != "" {
				t.Errorf("%s: no desk was told, want %s", body, heard)
			}
		}
	}
	put(`{"desktop_pattern":"mac-os-default"}`, 200, "")
	if s.Config().DesktopPattern != "" {
		t.Errorf("the default saved as %q", s.Config().DesktopPattern)
	}
	put(`{"desktop_pattern":"bondi"}`, 200, `{"pattern":"bondi"}`)
	if s.Config().DesktopPattern != "bondi" {
		t.Errorf("saved %q", s.Config().DesktopPattern)
	}
	put(`{"desktop_pattern":"bondi","default_cpus":3}`, 200, "")
	put(`{"desktop_pattern":"no-such-pattern"}`, 400, "")
	put(`{"desktop_pattern":""}`, 200, `{"pattern":"mac-os-default"}`)
	nc := *s.Config()
	nc.DesktopPattern = "from-a-newer-exe"
	if err := s.storeConfig(&nc); err != nil {
		t.Fatal(err)
	}
	put(`{"desktop_pattern":"from-a-newer-exe","default_cpus":4}`, 200, "")
	// the layout stream names the pattern the desk is tiled with
	var ev struct{ Pattern string }
	s.ui.mu.Lock()
	json.Unmarshal(s.ui.eventLocked("", s.Config()), &ev)
	s.ui.mu.Unlock()
	if ev.Pattern != defaultDeskPattern {
		t.Errorf("the stream says %q for a pattern this exe lacks", ev.Pattern)
	}
}

// The desk's page: as it always was for the default (and for a pattern
// the node lacks); with the node's pattern, its rule in the head, the
// tile in it by day and its night as the theme draws one, and a tag of
// its own. The night tiles are served beside the day's.
func TestDeskPatternPage(t *testing.T) {
	cfg := &config.Config{}
	s := New(cfg, nil, nil, "", t.TempDir())
	get := func(path, etag string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("GET", path, nil)
		if etag != "" {
			r.Header.Set("If-None-Match", etag)
		}
		s.Handler().ServeHTTP(rec, r)
		return rec
	}
	def := get("/", "")
	if !bytes.Equal(def.Body.Bytes(), uiPages["en"]) {
		t.Fatal("the default pattern changed the page")
	}
	cfg.DesktopPattern = "from-a-newer-exe"
	if rec := get("/", ""); !bytes.Equal(rec.Body.Bytes(), uiPages["en"]) || rec.Header().Get("ETag") != def.Header().Get("ETag") {
		t.Error("a pattern this exe lacks changed the page")
	}

	cfg.DesktopPattern = "waves-bondi"
	rec := get("/", "")
	page := rec.Body.String()
	head, _, _ := strings.Cut(page, "</head>")
	day := deskPatternTile("waves-bondi", false)
	night := theme.Dim(day)
	for _, want := range []string{
		`<style id="desk-pattern" data-pattern="waves-bondi">`,
		"url(data:image/png;base64," + base64.StdEncoding.EncodeToString(day) + ")",
		"url(data:image/png;base64," + base64.StdEncoding.EncodeToString(night) + ")",
		`:root:not([data-skin="cde"]) body { background-image: var(--desk-pat); }`,
	} {
		if !strings.Contains(head, want) {
			t.Errorf("the page's head lacks %.80s", want)
		}
	}
	if strings.Index(head, `id="desk-pattern"`) < strings.LastIndex(head, "<style") {
		t.Error("the pattern's rule is not the head's last sheet")
	}
	tag := rec.Header().Get("ETag")
	if tag == def.Header().Get("ETag") {
		t.Error("the page with a pattern has the default's tag")
	}
	if rec := get("/", tag); rec.Code != http.StatusNotModified {
		t.Errorf("the same page again: %d, want 304", rec.Code)
	}

	if rec := get("/ui/patterns/waves-bondi.png", ""); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), day) {
		t.Errorf("day tile: %d", rec.Code)
	}
	rec = get("/ui/patterns/night/waves-bondi.png", "")
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), night) || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("night tile: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if r := get("/ui/patterns/night/waves-bondi.png", rec.Header().Get("ETag")); r.Code != http.StatusNotModified {
		t.Errorf("the night tile again: %d, want 304", r.Code)
	}
	for _, p := range []string{"/ui/patterns/night/nope.png", "/ui/patterns/night/waves-bondi", "/ui/patterns/night/../patterns.json"} {
		if rec := get(p, ""); rec.Code == 200 {
			t.Errorf("%s: 200", p)
		}
	}
}
