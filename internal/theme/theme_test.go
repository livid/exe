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
	all := map[string][]string{"combo.css": {string(combo)}}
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
	s := New()
	for _, src := range append(sheetsOf(string(desk)), string(combo)) {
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
