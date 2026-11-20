package theme

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var themedVar = regexp.MustCompile(`var\(--[tblsfgi]-[0-9a-z-]+\)`)

// sheetsOf is every <style> of a page, outside its scripts.
func sheetsOf(page string) []string {
	var out []string
	for _, m := range styleRE.FindAllStringSubmatch(scriptRE.ReplaceAllString(page, ""), -1) {
		out = append(out, m[2])
	}
	return out
}

// pages is the desk's page and every system app's, as written.
func pages(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	desk, err := os.ReadFile("../server/ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	out["the desk"] = string(desk)
	apps, _ := filepath.Glob("../server/sysapps/*/index.html")
	if len(apps) < 10 {
		t.Fatalf("%d system apps found", len(apps))
	}
	for _, p := range apps {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(filepath.Dir(p))] = string(b)
	}
	return out
}

// The day is untouched: with each variable's own colour put back where
// the variable stands, a themed sheet is the sheet as it was written,
// to the byte, and a variable's day value is the colour it replaced.
func TestDay(t *testing.T) {
	combo, err := os.ReadFile("../server/platinum/combo.css")
	if err != nil {
		t.Fatal(err)
	}
	scrollbar, err := os.ReadFile("../server/platinum/scrollbar.css")
	if err != nil {
		t.Fatal(err)
	}
	all := map[string][]string{"combo.css": {string(combo)}, "scrollbar.css": {string(scrollbar)}}
	for name, page := range pages(t) {
		all[name] = sheetsOf(page)
	}
	for name, sheets := range all {
		for _, src := range sheets {
			s := New()
			out := s.CSS(src)
			i := 0
			back := themedVar.ReplaceAllStringFunc(out, func(v string) string {
				if i >= len(s.Tokens) {
					return v
				}
				tok := s.Tokens[i]
				i++
				key := strings.TrimSuffix(strings.TrimPrefix(v, "var(--"), ")")
				lit := tok
				if m := varRefRE.FindStringSubmatch(tok); m != nil {
					lit = s.root[m[1]] // the chrome's greys, and the page's own colours on its root
				}
				if day, _ := s.Day(key); !strings.HasPrefix(key, "i-") && name0(day) != name0(lit) {
					t.Errorf("%s: --%s is %s by day, and stands where %s stood", name, key, day, tok)
				}
				return tok
			})
			if i != len(s.Tokens) || back != src {
				t.Errorf("%s: a sheet with its colours put back is not the sheet (%d of %d colours)", name, i, len(s.Tokens))
			}
		}
	}
}

func name0(lit string) string { return name(lit) }

// Every colour of the desk's own sheet and of the combo button has its
// night in the table, by name: a rule written with a new colour, or
// with an old colour in a new place, fails here until night.go says
// what it is at night. (An app's colours need none: auto works one out.)
func TestDeskNight(t *testing.T) {
	desk, err := os.ReadFile("../server/ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	combo, _ := os.ReadFile("../server/platinum/combo.css")
	scrollbar, _ := os.ReadFile("../server/platinum/scrollbar.css")
	s := New()
	for _, src := range append(sheetsOf(string(desk)), string(combo), string(scrollbar)) {
		s.CSS(src)
	}
	var lost []string
	for k, where := range s.Lost {
		day, _ := s.Day(k)
		lost = append(lost, "--"+k+" ("+day+"), as in "+where)
	}
	sort.Strings(lost)
	for _, l := range lost {
		t.Errorf("no night in night.go for %s", l)
	}
	for _, x := range s.Strange {
		t.Errorf("a colour in a property theme has no kind for: %s", x)
	}
	if len(s.Keys()) < 150 {
		t.Errorf("%d variables: the desk's sheet was not read", len(s.Keys()))
	}
	// the desktop's tile has a night of its own, and so has a tab's shape
	pictures := 0
	for _, k := range s.Keys() {
		if strings.HasPrefix(k, "i-") {
			pictures++
			day, _ := s.Day(k)
			if s.Night(k) == day {
				t.Errorf("--%s is the same picture by night", k)
			}
		}
	}
	if pictures < 10 {
		t.Errorf("%d pictures with a night; the tile, the tabs, the scroll boxes and the arrows are more", pictures)
	}
}

// A colour the table has never met gets a night from its job: text
// turns light, a light ground dark, a bevel's white a mid grey, and a
// hue is kept.
func TestAuto(t *testing.T) {
	light := func(c string) float64 { r, g, b, _, _ := rgba(c); _, _, l := hsl(r, g, b); return l }
	hue := func(c string) float64 { r, g, b, _, _ := rgba(c); h, _, _ := hsl(r, g, b); return h }
	for _, c := range []string{"#101010", "#2a2a2a", "#4d4d4d", "#123456"} {
		if l := light(auto("t", c)); l < 0.6 {
			t.Errorf("text %s is %s by night: too dark to read", c, auto("t", c))
		}
	}
	for _, c := range []string{"#fefefe", "#f3f3f3", "#e1e1e1", "#fff4dd", "#e8f0ff"} {
		if l := light(auto("b", c)); l > 0.3 {
			t.Errorf("ground %s is %s by night: too light", c, auto("b", c))
		}
	}
	if l := light(auto("s", "#fdfdfd")); l < 0.3 || l > 0.55 {
		t.Errorf("a bevel's white edge is %s by night", auto("s", "#fdfdfd"))
	}
	if l := light(auto("s", "#8a8a8a")); l > 0.2 {
		t.Errorf("a bevel's shadow is %s by night", auto("s", "#8a8a8a"))
	}
	for _, c := range []string{"#0055aa", "#aa2200", "#117733"} {
		for _, kd := range []string{"t", "b", "l"} {
			if d := hue(auto(kd, c)) - hue(c); d > 0.02 || d < -0.02 {
				t.Errorf("%s as %s loses its hue by night: %s", c, kd, auto(kd, c))
			}
		}
	}
	// a button's own colour and a dark ground stay as they are
	for _, c := range []string{"#2244aa", "#1a1a1a", "#cc3333"} {
		if auto("b", c) != strings.ToLower(c) {
			t.Errorf("ground %s is %s by night", c, auto("b", c))
		}
	}
	if got := auto("b", "rgba(0,0,0,.2)"); !strings.HasPrefix(got, "rgba(0,0,0,0.6") {
		t.Errorf("a veil of black is %s by night", got)
	}
	if auto("t", "not-a-colour") != "not-a-colour" {
		t.Error("what is not a colour is changed")
	}
}

// A page goes out with its sheets and its style attributes themed, the
// variables and the script in its head, and its scripts as they were.
func TestPage(t *testing.T) {
	src := `<!doctype html><html lang="en"><head><title>x</title>
<style>
body { color: #262626; background: white; }
.chip::before { background: radial-gradient(circle, rgba(255,255,255,.85), rgba(255,255,255,0)), var(--c, var(--gray)); }
.gray-box { border: 1px solid gray; color: var(--black); }
/* a note */ .a { /* why */ color: #123456; box-shadow: inset 1px 1px 0 #fff, 2px 2px 0 rgb(0 0 0 / 25%); }
@media (max-width: 480px) { .b { background: #ddd url(x.png); } }
@keyframes k { from { color: #111; } }
</style></head><body>
<p style="color:#666; margin: 0">text</p><div style="background:url(data:image/png;base64,AAAA) #fff">pic</div>
<script>const s = '<style>p { color: #999 }</style>'; el.style.color = "#333";</script>
</body></html>`
	out := string(Page([]byte(src)))
	for _, want := range []string{
		`<head><meta name="color-scheme" content="light dark"><script>` + Script + `</script><style id="exe-scheme">`,
		`:root { color-scheme: light;`, `:root:not([data-scheme="light"]) { color-scheme: dark;`, `:root[data-scheme="dark"] { color-scheme: dark;`,
		`body { color: var(--t-262626); background: var(--b-fff); }`,
		`var(--c, var(--gray))`, // a name, not the colour word
		`.gray-box { border: 1px solid var(--l-808080); color: var(--t-262626); }`,
		`/* a note */ .a { /* why */ color: var(--t-123456); box-shadow: inset 1px 1px 0 var(--s-fff), 2px 2px 0 var(--s-rgba-0-0-0-25); }`,
		`@media (max-width: 480px) { .b { background: var(--b-ddd) url(x.png); } }`,
		`@keyframes k { from { color: #111; } }`,
		`<p style="color:var(--t-666); margin: 0">text</p>`,
		`<div style="background:url(data:image/png;base64,AAAA) #fff">pic</div>`,
		`<script>const s = '<style>p { color: #999 }</style>'; el.style.color = "#333";</script>`,
		` --t-262626: #262626;`, ` --t-262626: #e2e2e2;`, ` --b-fff: white;`, ` --b-fff: #1c1c1c;`, // the day is the word as written
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if n := strings.Count(out, `id="exe-scheme"`); n != 1 {
		t.Errorf("%d variable blocks", n)
	}
	// a page with a night of its own, or that wants none, is left alone
	for _, own := range []string{
		`<html><head><style>@media (prefers-color-scheme: dark) { body { color: #eee } } body { color: #111 }</style></head></html>`,
		`<html><head><meta name="color-scheme" content="light"><style>body { color: #111 }</style></head></html>`,
		`<html data-exe-scheme="own"><head><style>body { color: #111 }</style></head></html>`,
	} {
		if got := string(Page([]byte(own))); got != own {
			t.Errorf("a page with a night of its own was changed: %q", got)
		}
	}
	// a colour the page keeps in a variable of its own on its root is read
	// in the job it does; one a script may set, or one set twice, is not
	own := string(Page([]byte(`<html><head><style>
:root { --red: #7a1010; --paper: #fff; --live: #00f; --twice: #111; --font: Geneva; }
.err { color: var(--red); background: var(--paper); border: 1px solid var(--live); outline: 1px solid var(--twice); font-family: var(--font); }
.x { --twice: #222; }
</style></head><body><script>document.documentElement.style.setProperty("--live", c)</script></body></html>`)))
	for _, want := range []string{
		`.err { color: var(--t-7a1010); background: var(--b-fff); border: 1px solid var(--live); outline: 1px solid var(--twice); font-family: var(--font); }`,
		`:root { --red: #7a1010; --paper: #fff; --live: #00f; --twice: #111; --font: Geneva; }`,
		` --t-7a1010: #ff9c94;`,
		`svg:has(> path[d^="M0 0h15v1H0zM0 1h1v14H0z"]) > [fill="#ccc"] { fill: var(--f-ccc-grow); }`, ` --f-ccc-grow: #3b3b3b;`,
	} {
		if !strings.Contains(own, want) {
			t.Errorf("a page with colours of its own lacks %q", want)
		}
	}
	// a scrap with no head and no colour goes out as it is
	if got := string(Page([]byte("disk app"))); got != "disk app" {
		t.Errorf("a scrap was dressed: %q", got)
	}
	// a stylesheet carries its own variables
	css := string(Stylesheet([]byte(".x { color: #262626; background: url('data:image/svg+xml,<svg xmlns=\"http://www.w3.org/2000/svg\"><path fill=\"black\" d=\"M0 0h1v1z\"/></svg>'); }")))
	if !strings.HasPrefix(css, ":root { color-scheme: light;") || !strings.Contains(css, ".x { color: var(--t-262626); background: var(--i-") || !strings.Contains(css, `fill="%23e2e2e2"`) {
		t.Errorf("a stylesheet: %q", css)
	}
}

// A picture's variable is named for the picture: the same picture in
// two sheets is one name, and two pictures never share one.
func TestPictureNames(t *testing.T) {
	a := `.a { background: url('data:image/svg+xml,<svg><path fill="black" d="M0 0"/></svg>'); }`
	b := `.b { background: url('data:image/svg+xml,<svg><path fill="black" d="M1 1"/></svg>'); }`
	key := func(css string) string { s := New(); return themedVar.FindString(s.CSS(css)) }
	if key(a) == "" || key(a) != key(a) || key(a) == key(b) {
		t.Errorf("picture names: %q %q", key(a), key(b))
	}
}

// What a colour is for is not always in its own declaration: the rule's
// other lines, the sheet's other rules and the selector say it.
func TestContext(t *testing.T) {
	sheet := `
.g1 { border-top: 1px solid #999; box-shadow: inset 0 1px 0 #fff; }
.g2 { border-top: 1px solid #808080; border-bottom: 1px solid #fff; }
.box { border-top: 1px solid #808080; border-left: 1px solid #808080; border-bottom: 1px solid #fff; border-right: 1px solid #fff; }
.field { background: #fff; border: 1px solid #262626; box-shadow: inset 1px 1px 0 #999, 1px 1px 0 #fff; }
.drop { background: #fff; border: 1px solid #262626; box-shadow: 2px 2px 0 rgba(0,0,0,.35); }
.tool.on { background: #262626; }
.tool.on svg { fill: #fff; }
.tool svg { fill: #fff; }
.cell.on { background: #262626; color: #fff; }
.only { color: #fff; }
.row.sel .dot { fill: #fff; }
.go .open .w { fill: #fff; }
.cork { background: #cc9966 url('data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=='); }
.ico { background: url('data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==') no-repeat; }
.tab.active { border-image: url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg'><path d='M0 9L3 0h6l3 9Z' fill='%23fff'/><path d='M1 9L3 1' fill='none' stroke='%23fff'/><path d='M9 1l2 8' fill='none' stroke='%23bbbbbb'/></svg>") 8 fill; }
.dim { color: #bbb; }
.line { stroke: #562c05; }
.tail { stroke: #f4a4a4; }
.lamp { fill: #1f9e33; }
.veil { background: rgba(255,255,255,.9); }
.bevel { border: 1px solid; border-color: #fff #999 #999 #fff; }
.edge { border: 1px solid #999; }
.note { background: #ffffc9; color: #000; border: 1px solid #262626; }
.slip { background: #ffff99; color: #000; }
.page { background: #fff; color: #000; }
.nt-box [fill="#999"] { fill: #999; }
.said { margin: 0;
  /* a comment may say more: a colon, even */
  background: #fff; }
`
	s := New()
	out := s.CSS(sheet)
	rule := func(sel string) string {
		i := strings.Index(out, "\n"+sel+" {")
		if i < 0 {
			t.Fatalf("no rule %s", sel)
		}
		return out[i+1 : i+strings.Index(out[i:], "}")]
	}
	for _, c := range []struct{ sel, has, why string }{
		{".g1", "var(--l-999-etch)", "a line of shadow over an inset line of white is a groove"},
		{".g2", "var(--l-808080-etch)", "and so is one over a white border"},
		{".g2", "var(--l-fff-etch)", "whose white is the groove's"},
		{".box", "var(--l-808080);", "a box sunk on all four sides is no groove"},
		{".field", "var(--b-fff);", "a field's lit edge is not a shadow cast: the field does not float"},
		{".drop", "var(--b-fff-float)", "a white box with a shadow cast floats"},
		{".tool.on svg", "var(--f-fff-ink)", "a white glyph on a ground of ink turns with it"},
		{".tool svg", "var(--f-fff)", "and one on no such ground does not"},
		{".cell.on", "var(--t-fff-ink)", "white words in the rule that lays the ink turn too"},
		{".only", "var(--t-fff)", ".only is not .on"},
		{".row.sel .dot", "var(--f-fff-p)", "a white glyph on a chosen row stays white"},
		{".go .open .w", "var(--f-fff);", "a button called open is not a chosen row"},
		{".bevel", "var(--l-fff) var(--l-999-bevel) var(--l-999-bevel) var(--l-fff)", "four borders, white on two and #999 on two, are a bevel: its #999 is the shadow edge"},
		{".edge", "var(--l-999);", "a line of #999 round a box is no bevel"},
		{".note", "background: var(--b-ffffc9-note); color: var(--t-000-note); border: 1px solid var(--l-262626);", "a toast is a note: paper and ink, and its outline is an outline"},
		{".slip", "background: var(--b-ff9-note); color: var(--t-000-note);", "and so is a notice's yellow"},
		{".page", "color: var(--t-000);", "ink on white is no note"},
		{`.nt-box [fill="#999"]`, "fill: var(--f-999-note)", "a notice's box is drawn in a ramp of its own"},
		{".said", "background: var(--b-fff);", "a colon in a comment is not the declaration's"},
	} {
		if !strings.Contains(rule(c.sel), c.has) {
			t.Errorf("%s: want %s (%s) in %q", c.sel, c.has, c.why, rule(c.sel))
		}
	}
	night := func(key string) string {
		if _, ok := s.Day(key); !ok {
			t.Fatalf("no variable --%s", key)
		}
		return s.Night(key)
	}
	for key, want := range map[string]string{"l-999-etch": "#262626", "l-808080-etch": "#262626", "b-fff-float": "#2b2b2b",
		"f-fff-ink": "#1c1c1c", "t-fff-ink": "#1c1c1c", "f-fff-p": "#fff", "t-bbb": "#707070", "f-1f9e33": "#1f9e33",
		"b-rgba-255-255-255-90": "rgba(28,28,28,0.9)", "l-999-bevel": "#191919", "b-ffffc9-note": "#1f1e0f", "b-ff9-note": "#1f1e0f", "t-000-note": "#f4ef98", "f-999-note": "#303030"} {
		if got := night(key); got != want {
			t.Errorf("--%s is %s by night, want %s", key, got, want)
		}
	}
	// a dark hue drawn as a line is lifted, and its pale tint is the fainter of the two by night as by day
	lr, lg, lb, _, _ := rgba(night("f-562c05"))
	tr, tg, tb, _, _ := rgba(night("f-f4a4a4"))
	if lum(lr, lg, lb) < 0.3 || lum(tr, tg, tb) > 0.2 {
		t.Errorf("a brown line is %s by night and a pale tail %s: the line must be the lighter", night("f-562c05"), night("f-f4a4a4"))
	}
	// pictures: a tiled PNG dims and one shown once does not; the open tab's face is the page's ground
	var tile, face string
	for _, k := range s.Keys() {
		if !strings.HasPrefix(k, "i-") {
			continue
		}
		d, _ := s.Day(k)
		switch {
		case strings.Contains(d, "image/png"):
			tile = s.Night(k)
		case strings.Contains(d, "svg"):
			face = s.Night(k)
		}
	}
	if tile == "" || strings.Contains(rule(".ico"), "var(--i-") {
		t.Errorf("the cork's tile has a night (%v) and the icon shown once has none: %q", tile != "", rule(".ico"))
	}
	if !strings.Contains(face, "fill='%231c1c1c'") || !strings.Contains(face, "stroke='%236c6c6c'") || !strings.Contains(face, "stroke='%231a1a1a'") {
		t.Errorf("the open tab: its face is the page's night, its lit line the bevel's, #bbbbbb as #bbb: %s", face)
	}
	// the rule every page gets for a glyph in ink
	page := string(Page([]byte(`<html><head><style>p { color: #000; }</style></head><body><svg><path fill="#262626"/></svg></body></html>`)))
	for _, want := range []string{`:where([fill="#262626"])`, `fill: var(--f-262626)`, `--f-262626: #262626;`, `--f-262626: #e2e2e2;`, `--f-000: #e2e2e2;`, `stroke: var(--f-000)`} {
		if !strings.Contains(page, want) {
			t.Errorf("a page's head lacks %s", want)
		}
	}
}

// A page with a night of its own is left alone; a page whose script
// only writes the word somewhere else is not such a page.
func TestOwn(t *testing.T) {
	for src, own := range map[string]bool{
		`<html><head><meta name="color-scheme" content="light dark"><style>p{color:#000}</style></head></html>`:                                   true,
		`<html><head><style>@media (prefers-color-scheme: dark) { p { color: #fff } }</style></head></html>`:                                      true,
		`<html data-exe-scheme="own"><head><style>p{color:#000}</style></head></html>`:                                                            true,
		`<html><head><style>p{color:#000}</style></head><script>const q = matchMedia("(prefers-color-scheme: dark)");</script></html>`:            true,
		`<html><head><style>p{color:#000}</style></head><script>const BLANK = '<meta name="color-scheme" content="light dark">';</script></html>`: false,
		`<html><head><style>p{color:#000}</style></head></html>`:                                                                                  false,
	} {
		if Own([]byte(src)) != own {
			t.Errorf("Own is %v, want %v, for %s", !own, own, src)
		}
		if themed := strings.Contains(string(Page([]byte(src))), `id="exe-scheme"`); themed == own {
			t.Errorf("themed %v for a page whose night is its own: %v: %s", themed, own, src)
		}
	}
}

// A scroll box is one thing with one night: its body, its edges, its
// caps, its end lines and its ridges are all of one ramp, at rest and
// dragged. The same greys elsewhere keep the nights they had.
func TestScrollBox(t *testing.T) {
	sheet := `
::-webkit-scrollbar-thumb:vertical { border: 1px solid #262626;
  background: url('data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" width="14" height="8"><rect fill="%23eeeeee"/><rect fill="%23ccccff"/><rect fill="%23333399"/></svg>') center no-repeat,
    linear-gradient(to right, #ccccff 0 1px, #9999ff 1px 13px, #6666cc 13px 14px);
  box-shadow: inset 0 1px 0 #ccccff, inset 0 -1px 0 #6666cc; }
::-webkit-scrollbar-thumb:vertical:active {
  background: url('data:image/svg+xml,<svg xmlns="http://www.w3.org/2000/svg" width="14" height="8"><rect fill="%23ccccff"/><rect fill="%239999ff"/><rect fill="%23000066"/></svg>') center no-repeat,
    linear-gradient(to right, #9999ff 0 1px, #6666cc 1px 13px, #333399 13px 14px);
  box-shadow: inset 0 1px 0 #9999ff, inset 0 -1px 0 #333399; }
.at-y-end::-webkit-scrollbar-thumb:vertical:active { border-bottom-color: #333399; }
#cork::-webkit-scrollbar-thumb { background: #9999ff; }
.bar { background: linear-gradient(#ccccff, #9999ff); border-bottom-color: #333399; }
`
	s := New()
	out := s.CSS(sheet)
	for _, want := range []string{
		"border: 1px solid var(--l-262626);", // the box's black line is the bar's
		"linear-gradient(to right, var(--g-ccf-box) 0 1px, var(--g-99f-box) 1px 13px, var(--g-66c-box) 13px 14px)",
		"inset 0 1px 0 var(--s-ccf-box), inset 0 -1px 0 var(--s-66c-box)",
		"linear-gradient(to right, var(--g-99f-box) 0 1px, var(--g-66c-box) 1px 13px, var(--g-339-box) 13px 14px)",
		"inset 0 1px 0 var(--s-99f-box), inset 0 -1px 0 var(--s-339-box)", // dragged: no -p, the ramp says it
		"border-bottom-color: var(--l-339-box)",
		".bar { background: linear-gradient(var(--g-ccf), var(--g-99f)); border-bottom-color: var(--l-339); }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("want %s in:\n%s", want, out)
		}
	}
	// #cork's bare ground is not of the ramp's kinds: a plain ground keeps its own night
	if !strings.Contains(out, "#cork::-webkit-scrollbar-thumb { background: var(--b-99f); }") {
		t.Errorf("a ground written plain on a scroll box: %s", out)
	}
	for key, want := range map[string]string{"g-ccf-box": "#7a7a7a", "g-99f-box": "#5c5c5c", "g-66c-box": "#3c3c3c", "g-339-box": "#1c1c1c",
		"s-99f-box": "#5c5c5c", "l-339-box": "#1c1c1c", "g-99f": "#9999ff", "l-339": "#a9a9ff"} {
		if got := s.Night(key); got != want {
			t.Errorf("--%s is %s by night, want %s", key, got, want)
		}
		if d, _ := s.Day(key); name(d) != strings.Split(key, "-")[1] {
			t.Errorf("--%s is %s by day", key, d)
		}
	}
	// the ridges: the same steps, in both pictures
	var rest, drag string
	for _, k := range s.Keys() {
		if d, _ := s.Day(k); strings.HasPrefix(k, "i-") {
			if strings.Contains(d, "%23eeeeee") {
				rest = s.Night(k)
			} else {
				drag = s.Night(k)
			}
		}
	}
	for pic, steps := range map[string][]string{rest: {"9a9a9a", "7a7a7a", "1c1c1c"}, drag: {"7a7a7a", "5c5c5c", "0c0c0c"}} {
		for _, c := range steps {
			if !strings.Contains(pic, `fill="%23`+c+`"`) {
				t.Errorf("a ridge of the box wants #%s by night: %s", c, pic)
			}
		}
	}
	// the table and the ramp say one thing
	for nm, v := range boxNight {
		for _, kd := range []string{"g", "s", "l"} {
			if got, ok := night[kd+"-"+nm+"-box"]; ok && got != "#"+v {
				t.Errorf("--%s-%s-box is %s in the table and #%s in the ramp", kd, nm, got, v)
			}
		}
	}
}

// The colours of /platinum/tokens.css are the ones the theme knows by
// name: a page links that sheet and says none of them itself, so a rule
// that says var(--red) gets a night only if root has red, and the same
// red.
func TestRootIsTheTokens(t *testing.T) {
	b, err := os.ReadFile("../server/platinum/tokens.css")
	if err != nil {
		t.Fatal(err)
	}
	said := map[string]string{}
	for _, m := range regexp.MustCompile(`--([\w-]+):\s*(#[0-9a-fA-F]{3,8})\s*;`).FindAllStringSubmatch(string(b), -1) {
		said[m[1]] = m[2]
	}
	if len(said) < 12 {
		t.Fatalf("tokens.css says %d colours", len(said))
	}
	for k, v := range said {
		if root[k] != v {
			t.Errorf("tokens.css says --%s: %s, the theme's root %q", k, v, root[k])
		}
	}
	for k, v := range root {
		if said[k] != v {
			t.Errorf("the theme's root has %s: %s, tokens.css %q", k, v, said[k])
		}
	}
}
