package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"exe/internal/config"
)

// The set opens with exe's own computer and then the 64 to pick from,
// each with its lines in every desk language (the picker shows its name).
func TestNodeIconSet(t *testing.T) {
	if len(nodeIcons) != 65 || nodeIcons[0].ID != defaultNodeIcon {
		t.Fatalf("%d icons, first %q: want exe and 64 more", len(nodeIcons), nodeIcons[0].ID)
	}
	for _, lang := range config.Languages[1:] {
		cat := uiCatalog(t, lang)
		for _, ic := range nodeIcons[1:] {
			if cat[ic.Name] == "" {
				t.Errorf("%s: no line for the icon name %q", lang, ic.Name)
			}
		}
	}
	// a broken set is refused whole, not drawn wrong
	for _, bad := range []string{
		`{"icons":[]}`,
		`{"icons":[{"id":"floppy","name":"F","tile":"#ffffff","palette":{},"rows":[]}]}`,
		`{"icons":[{"id":"exe","name":"exe","tile":"#fff","palette":{},"rows":[]}]}`,
	} {
		if _, err := parseNodeIcons([]byte(bad)); err == nil {
			t.Errorf("parsed %s", bad)
		}
	}
}

// What a node serves for its icon files: the embedded ones, byte for byte,
// while it picks none; the picked art once it does — the touch icon and
// the maskable one opaque on the art's tile, the manifest's icons at
// addresses that name it — and the default again for an icon it lacks.
func TestNodeIconFiles(t *testing.T) {
	cfg := &config.Config{}
	s := New(cfg, nil, nil, "", t.TempDir())
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		return rec
	}
	for _, f := range []string{"icon.svg", "icon-192.png", "icon-512.png", "icon-maskable-512.png", "manifest.json"} {
		want, _ := uiFS.ReadFile("ui/" + f)
		if got := get("/ui/" + f).Body.Bytes(); !bytes.Equal(got, want) {
			t.Errorf("default %s is not the embedded file", f)
		}
	}
	defTag := get("/ui/icon-192.png").Header().Get("ETag")

	pick := nodeIcons[1]
	cfg.Icon = pick.ID
	sizes := map[string]int{"icon-192.png": 192, "icon-512.png": 512, "icon-maskable-512.png": 512, "apple-touch-icon.png": 180}
	for f, size := range sizes {
		rec := get("/ui/" + f)
		img, err := png.Decode(rec.Body)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if b := img.Bounds(); b != image.Rect(0, 0, size, size) {
			t.Errorf("%s is %v, want %d square", f, b, size)
		}
		corner := img.At(0, 0).(color4)
		_, _, _, a := corner.RGBA()
		onTile := f == "apple-touch-icon.png" || f == "icon-maskable-512.png"
		if onTile && (a != 0xffff || !sameRGB(corner, pick.tile)) {
			t.Errorf("%s: corner %v, want the tile %v", f, corner, pick.tile)
		}
		if !onTile && a != 0 {
			t.Errorf("%s: corner %v, want clear", f, corner)
		}
	}
	if tag := get("/ui/icon-192.png").Header().Get("ETag"); tag == defTag {
		t.Error("the picked icon has the default's tag")
	}
	svg := get("/ui/icon.svg")
	if ct := svg.Header().Get("Content-Type"); ct != "image/svg+xml" || !strings.HasPrefix(svg.Body.String(), "<svg ") {
		t.Errorf("icon.svg: %s %.40s", ct, svg.Body.String())
	}
	var m struct {
		Name  string `json:"name"`
		Icons []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(get("/ui/manifest.json").Body.Bytes(), &m); err != nil || m.Name != "exe" || len(m.Icons) != 4 {
		t.Fatalf("manifest: %v %+v", err, m)
	}
	for _, ic := range m.Icons {
		if !strings.HasSuffix(ic.Src, "?icon="+pick.ID) {
			t.Errorf("manifest icon %s does not name %s", ic.Src, pick.ID)
		}
	}
	// the other /ui/ files are still the embedded ones
	if rec := get("/ui/offline.html"); !strings.Contains(rec.Body.String(), "<html") {
		t.Error("offline.html is not served")
	}

	cfg.Icon = "no-such-icon"
	if got, want := get("/ui/icon-192.png").Body.Bytes(), mustUI(t, "ui/icon-192.png"); !bytes.Equal(got, want) {
		t.Error("an icon this node lacks did not draw the default")
	}
}

type color4 = interface{ RGBA() (r, g, b, a uint32) }

func sameRGB(c color4, want interface{ RGBA() (r, g, b, a uint32) }) bool {
	r1, g1, b1, _ := c.RGBA()
	r2, g2, b2, _ := want.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2
}

func mustUI(t *testing.T, name string) []byte {
	b, err := uiFS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Configuration saves the icon: the default as none, an icon of the set by
// its id, one the set lacks refused — unless the configuration already
// names it (a newer exe wrote it), so a Save of other fields still goes
// through.
func TestConfigIcon(t *testing.T) {
	home := t.TempDir()
	t.Setenv("EXE_HOME", home)
	if filepath.Dir(config.Path()) != home {
		t.Fatalf("config path %s is not the test's", config.Path())
	}
	s := New(config.Default(), nil, nil, "", home)
	put := func(body string) int {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("PUT", "/v1/config", bytes.NewBufferString(body)))
		return rec.Code
	}
	id := nodeIcons[len(nodeIcons)-1].ID
	if code := put(`{"icon":" ` + strings.ToUpper(id) + `"}`); code != http.StatusOK || s.Config().Icon != id {
		t.Fatalf("pick %s: %d, saved %q", id, code, s.Config().Icon)
	}
	if code := put(`{"icon":"exe"}`); code != http.StatusOK || s.Config().Icon != "" {
		t.Fatalf("the default: %d, saved %q", code, s.Config().Icon)
	}
	if code := put(`{"icon":"no-such-icon"}`); code != http.StatusBadRequest {
		t.Errorf("an unknown icon: %d, want 400", code)
	}
	nc := *s.Config()
	nc.Icon = "from-a-newer-exe"
	if err := s.storeConfig(&nc); err != nil {
		t.Fatal(err)
	}
	if code := put(`{"icon":"from-a-newer-exe","default_cpus":3}`); code != http.StatusOK || s.Config().DefaultCPUs != 3 {
		t.Errorf("a save beside a newer exe's icon: %d", code)
	}
}

// The menu bar wears the node's icon at its left, drawn into the desk's
// page so it is there from the first frame, in the place of exe's
// computer, which stays in the markup behind it for the Icon Editor. The
// default, and an icon this node lacks, serve the page as it always was;
// the page's tag names the icon, and so does the layout stream.
func TestNodeIconMenuBar(t *testing.T) {
	cfg := &config.Config{}
	s := New(cfg, nil, nil, "", t.TempDir())
	get := func(etag string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		s.Handler().ServeHTTP(rec, req)
		return rec
	}
	event := func() string {
		s.ui.mu.Lock()
		defer s.ui.mu.Unlock()
		return string(s.ui.eventLocked("", s.Config()))
	}
	if n := bytes.Count(uiIndex, appleMenuTitle); n != 1 {
		t.Fatalf("the page names the Apple menu %d times, want once", n)
	}
	def := get("")
	if def.Code != http.StatusOK || !bytes.Equal(def.Body.Bytes(), uiPages["en"]) {
		t.Fatalf("the default icon's page is not the page: %d", def.Code)
	}
	if !strings.Contains(event(), `"icon":"exe"`) {
		t.Errorf("the layout stream does not name the default icon: %.200s", event())
	}
	defTag := def.Header().Get("ETag")

	pick := nodeIcons[2]
	cfg.Icon = pick.ID
	rec := get("")
	page := rec.Body.String()
	at := strings.Index(page, string(appleMenuTitle))
	open := at + strings.Index(page[at:], ">") + 1
	want := `<svg class="node-icon" data-icon="` + pick.ID + `" width="16" height="16" viewBox="0 0 32 32" shape-rendering="crispEdges"><path fill="#`
	if !strings.HasPrefix(page[open:], want) {
		t.Fatalf("the Apple menu opens with %.160s, want the node's icon", page[open:])
	}
	if rest := page[open+len(pick.menuSVG()):]; !strings.HasPrefix(rest, `<svg width="15" height="15" viewBox="0 0 32 32"`) {
		t.Errorf("exe's computer is not behind the node's icon: %.80s", rest)
	}
	if len(page) != len(uiPages["en"])+len(pick.menuSVG()) {
		t.Errorf("the page grew by %d, want the icon's %d", len(page)-len(uiPages["en"]), len(pick.menuSVG()))
	}
	tag := rec.Header().Get("ETag")
	if tag == defTag || !strings.Contains(tag, pick.ID) {
		t.Errorf("the picked icon's page has the tag %s (the default's is %s)", tag, defTag)
	}
	if again := get(tag); again.Code != http.StatusNotModified {
		t.Errorf("the picked icon's page asked again: %d, want 304", again.Code)
	}
	if again := get(defTag); again.Code != http.StatusOK {
		t.Errorf("the default's tag kept the old page: %d, want 200", again.Code)
	}
	if !strings.Contains(event(), `"icon":"`+pick.ID+`"`) {
		t.Errorf("the layout stream does not name %s: %.200s", pick.ID, event())
	}

	// a page in another language wears it too, and another icon replaces it
	cfg.Language, cfg.Icon = "ja", nodeIcons[3].ID
	page = get("").Body.String()
	if !strings.Contains(page, `<html lang="ja" data-desk>`) || !strings.Contains(page, nodeIcons[3].menuSVG()) || strings.Contains(page, `data-icon="`+pick.ID+`"`) {
		t.Errorf("the ja page does not wear %s alone", nodeIcons[3].ID)
	}

	cfg.Language, cfg.Icon = "", "no-such-icon"
	if rec := get(""); !bytes.Equal(rec.Body.Bytes(), uiPages["en"]) || rec.Header().Get("ETag") != defTag {
		t.Error("an icon this node lacks did not serve the page as it was")
	}
	if !strings.Contains(event(), `"icon":"exe"`) {
		t.Errorf("an icon this node lacks is not named as the default: %.200s", event())
	}
}

// A Save that picks another icon tells every desk, which swaps it into its
// menu bar; one that keeps it, or names the default either way, tells none.
func TestConfigIconAnnounced(t *testing.T) {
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
	put := func(body, heard string) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("PUT", "/v1/config", bytes.NewBufferString(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", body, rec.Code)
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
	id := nodeIcons[5].ID
	put(`{"icon":"exe"}`, "")
	put(`{"icon":"`+id+`"}`, `{"icon":"`+id+`"}`)
	put(`{"icon":"`+id+`","default_cpus":3}`, "")
	put(`{"icon":""}`, `{"icon":"exe"}`)
}
