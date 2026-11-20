package server

import (
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"

	stats "github.com/livid/exe-stats"

	"exe/internal/config"
	"exe/internal/theme"
)

// Appearance (docs/platinum.md): the desk's page, an app's page and the
// shared Platinum blocks all go out with a night — a variable where
// each colour stood, and the variables defined by day and by night.
func TestThemedPages(t *testing.T) {
	s := New(&config.Config{}, nil, nil, "", t.TempDir())
	h := s.Handler()
	get := func(path string) (int, string, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://exe.test"+path, nil))
		return w.Code, w.Header().Get("Content-Type") + " " + w.Header().Get("ETag"), w.Body.String()
	}
	code, head, desk := get("/")
	if code != 200 || !strings.Contains(head, "text/html") || !strings.Contains(head, deskBuild) {
		t.Fatalf("/ = %d %q", code, head)
	}
	for _, want := range []string{
		`<meta name="color-scheme" content="light dark"><script>` + theme.Script + `</script><style id="exe-scheme">`,
		`:root:not([data-scheme="light"]) { color-scheme: dark;`, `:root[data-scheme="dark"] { color-scheme: dark;`,
		` --b-ccc: `, ` --t-262626: #e2e2e2;`,
		`id="cs-look"`, `key: "look-light"`, `key: "look-dark"`, `key: "look-auto"`, `exeScheme(k)`,
		`.grow-box [fill="#ccc"] { fill: var(--f-ccc-grow); }`,
	} {
		if !strings.Contains(desk, want) {
			t.Errorf("the desk lacks %q", want)
		}
	}
	// the desk's sheet says no colour of its own any more: var(--g400), the
	// chrome's grey by name, is a variable of the scheme now
	sheet := desk[strings.Index(desk, "</style>")+8:]
	sheet = sheet[strings.Index(sheet, "<style>"):strings.Index(sheet, "</style>")]
	if strings.Contains(sheet, "var(--g400)") || strings.Contains(sheet, "background: #fff;") {
		t.Error("the desk's sheet still says a colour of the chrome by itself")
	}
	// a system app's page, and a folder's address is its page
	for _, app := range []string{"dict", "hub", "activity"} {
		code, head, page := get("/apps/" + app + "/")
		if code != 200 || !strings.Contains(head, "text/html") || !strings.Contains(head, `"`) ||
			strings.Count(page, `id="exe-scheme"`) != 1 || !strings.Contains(page, theme.Script) {
			t.Errorf("/apps/%s/ = %d %q, themed %d times", app, code, head, strings.Count(page, `id="exe-scheme"`))
		}
	}
	// the shared blocks carry their own variables
	for _, f := range []string{"popup.css", "combo.css", "chrome.css", "scrollbar.css", "controls.css", "menu.css", "checkbox.css", "dialog.css"} {
		code, head, css := get("/platinum/" + f)
		if code != 200 || !strings.Contains(head, "text/css") || !strings.HasPrefix(css, ":root { color-scheme: light;") || !strings.Contains(css, "var(--") {
			t.Errorf("/platinum/%s = %d %q %.60q", f, code, head, css)
		}
	}
	// what is not a page or a sheet goes out as it is
	if code, head, body := get("/apps/dict/icon.svg"); code != 200 || strings.Contains(body, "exe-scheme") || !strings.Contains(head, "svg") {
		t.Errorf("an app's icon = %d %q", code, head)
	}
}

// Every colour of the blocks the desk takes from exe-stats has its
// night in the table, as the desk's own have (theme's TestDeskNight).
func TestThemedSharedBlocksNight(t *testing.T) {
	s := theme.New()
	s.CSS(stats.PopupCSS())
	s.CSS(stats.ChromeCSS())
	s.CSS(comboCSS)
	s.CSS(controlsCSS)
	s.CSS(menuCSS)
	s.CSS(checkboxCSS)
	s.CSS(dialogCSS)
	var lost []string
	for k, where := range s.Lost {
		lost = append(lost, "--"+k+", as in "+where)
	}
	sort.Strings(lost)
	for _, l := range lost {
		t.Errorf("no night in internal/theme/night.go for %s", l)
	}
}

// A sticky's frame is the desk's and its sheet is the Notes page's; the
// desk writes the frame's colours by script, where the theme does not
// read, so by night it says them itself (STICKY_NIGHT). They are the
// theme's nights of the day's papers, or the frame and the sheet part.
func TestStickyNightIsTheThemes(t *testing.T) {
	page, err := uiFS.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	table := func(name string) map[string]string {
		m := regexp.MustCompile(`(?s)const ` + name + ` = \{(.*?)\};`).FindSubmatch(page)
		if m == nil {
			t.Fatalf("the desk has no %s", name)
		}
		out := map[string]string{}
		for _, e := range regexp.MustCompile(`(\w+): \["(#[0-9a-f]{6})"`).FindAllSubmatch(m[1], -1) {
			out[string(e[1])] = string(e[2])
		}
		return out
	}
	day, night := table("STICKY_TINTS"), table("STICKY_NIGHT")
	if len(day) < 7 || len(night) != len(day) {
		t.Fatalf("%d papers by day, %d by night", len(day), len(night))
	}
	hex := func(c string) string { // #fff as #ffffff
		if len(c) == 4 {
			return "#" + strings.Repeat(c[1:2], 2) + strings.Repeat(c[2:3], 2) + strings.Repeat(c[3:4], 2)
		}
		return c
	}
	for c, paper := range day {
		if want := hex(theme.NightOf("b", paper)); night[c] != want {
			t.Errorf("the %s sticky is %s by night, and its sheet in Notes is %s", c, night[c], want)
		}
	}
}
