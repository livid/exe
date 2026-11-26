package server

// The desk's pattern (Apple → Appearance): the ground the desktop is
// tiled with, one of Mac OS 9's own. The 68 tiles are the ones the
// Appearance control panel's Desktop tab offers in the Mac OS 9 guest,
// taken from its disk by docs/os9-patterns.py into ui/patterns/ with
// their list, patterns.json, in the panel's order.
//
// The choice is the node's, a line of config.json (desktop_pattern), as
// its icon is: every desk of the node shows it, and the person with
// several nodes can tell their desks apart by it. Empty is Mac OS
// Default, the pattern the desk's sheet has always tiled; that page goes
// out as it is. Another is drawn into the page's head as a rule over the
// sheet's, the tile in it, so the desk opens on it with nothing loaded
// after; by night it is the tile at a third of its light, as the night
// draws the sheet's own (theme.Dim). A desk open when the choice changes
// hears it on the layout stream and swaps the rule itself
// (deskPatternSeen in ui/index.html), reading the tiles from
// /ui/patterns/<id>.png and /ui/patterns/night/<id>.png.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"exe/internal/theme"
)

// defaultDeskPattern is the pattern the desk's sheet tiles.
const defaultDeskPattern = "mac-os-default"

type deskPattern struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Bytes int    `json:"bytes"` // the 'ppat' resource's size, as the panel says it
}

var deskPatterns, deskPatternIDs = func() ([]deskPattern, map[string]*deskPattern) {
	b, err := uiFS.ReadFile("ui/patterns/patterns.json")
	if err != nil {
		panic(err)
	}
	var list []deskPattern
	if err := json.Unmarshal(b, &list); err != nil {
		panic("ui/patterns/patterns.json: " + err.Error())
	}
	ids := map[string]*deskPattern{}
	for i := range list {
		ids[list[i].ID] = &list[i]
	}
	if ids[defaultDeskPattern] == nil {
		panic("ui/patterns/patterns.json: no " + defaultDeskPattern)
	}
	return list, ids
}()

// deskPatternFor is the pattern a configuration names, or the default
// when it names none or one this exe does not have.
func deskPatternFor(id string) *deskPattern {
	if p := deskPatternIDs[id]; p != nil {
		return p
	}
	return deskPatternIDs[defaultDeskPattern]
}

// deskPatternTile is a pattern's tile, by day or by night.
func deskPatternTile(id string, night bool) []byte {
	b, err := uiFS.ReadFile("ui/patterns/" + id + ".png")
	if err != nil || !night {
		return b
	}
	deskPatternNights.Lock()
	defer deskPatternNights.Unlock()
	if d, ok := deskPatternNights.m[id]; ok {
		return d
	}
	d := theme.Dim(b)
	deskPatternNights.m[id] = d
	return d
}

// deskPatternNights keeps each tile's night once drawn: a handful at
// most are asked for, each a few KB.
var deskPatternNights = struct {
	sync.Mutex
	m map[string][]byte
}{m: map[string][]byte{}}

// serveDeskPatternNight answers /ui/patterns/night/<id>.png.
func serveDeskPatternNight(w http.ResponseWriter, r *http.Request, name string) {
	id, ok := strings.CutSuffix(name, ".png")
	if !ok || deskPatternIDs[id] == nil {
		http.NotFound(w, r)
		return
	}
	b := deskPatternTile(id, true)
	if b == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache")
	// the day's tag and the night's version: a new dimming is a new tile
	w.Header().Set("ETag", strings.TrimSuffix(uiETags["patterns/"+id+".png"], `"`)+"-"+theme.Version+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}

// deskPatternCSS is the rule that tiles the desk with p, by day and by
// night under the selectors the theme's own variables are defined by
// (theme.Sheet.Vars), the CDE skin left its own backdrop. The script
// writes the same rule with the tiles' addresses (deskPatternRule).
func deskPatternCSS(day, night string) string {
	return `:root { --desk-pat: url(` + day + `); }` +
		` @media (prefers-color-scheme: dark) { :root:not([data-scheme="light"]) { --desk-pat: url(` + night + `); } }` +
		` :root[data-scheme="dark"] { --desk-pat: url(` + night + `); }` +
		` :root:not([data-skin="cde"]) body { background-image: var(--desk-pat); }`
}

// deskPatternPageLast is the page as deskPatternPage last drew it, as
// nodeIconPageLast keeps its own.
var deskPatternPageLast struct {
	sync.Mutex
	key  string
	page []byte
}

// deskPatternPage is the desk's page with the node's pattern drawn into
// its head; the default serves the page as it is.
func deskPatternPage(page []byte, key string, p *deskPattern) []byte {
	if p.ID == defaultDeskPattern {
		return page
	}
	last := &deskPatternPageLast
	last.Lock()
	defer last.Unlock()
	if key += "/" + p.ID; last.key != key {
		at := bytes.Index(page, []byte("</head>"))
		if at < 0 {
			return page
		}
		uri := func(b []byte) string { return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b) }
		style := `<style id="desk-pattern" data-pattern="` + p.ID + `">` +
			deskPatternCSS(uri(deskPatternTile(p.ID, false)), uri(deskPatternTile(p.ID, true))) + "</style>"
		b := make([]byte, 0, len(page)+len(style))
		b = append(append(append(b, page[:at]...), style...), page[at:]...)
		last.key, last.page = key, b
	}
	return last.page
}
