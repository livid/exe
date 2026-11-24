package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestScrollBarsDrawBothStates: a bar that stays on (overflow: scroll) sits
// with nothing to scroll whenever its content fits, and a copy of the block
// made for a bar that comes and goes draws that state wrong — raised arrows
// where OS 9 ghosts them, and two lines where one should be (Darkroom's
// Videos, 2026-11-16). Such a system app links /platinum/scrollbar.css, which
// draws both states, or draws the second itself; a page that links the
// block carries no copy of it that would win over it.
func TestScrollBarsDrawBothStates(t *testing.T) {
	disabled := []string{
		"::-webkit-scrollbar-track:disabled",
		"::-webkit-scrollbar-button:disabled",
		":end:increment:disabled",
		":end:decrement:disabled",
	}
	for _, want := range append(disabled, ":end:increment:enabled", "::-webkit-scrollbar-thumb:horizontal") {
		if !strings.Contains(scrollbarCSS, want) {
			t.Errorf("/platinum/scrollbar.css has no %s", want)
		}
	}
	alwaysOn := regexp.MustCompile(`overflow(-[xy])?:\s*scroll\b`)
	entries, err := fs.ReadDir(sysAppsFS, "sysapps")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := fs.ReadFile(sysAppsFS, "sysapps/"+e.Name()+"/index.html")
		if err != nil {
			continue
		}
		page := string(b)
		if strings.Contains(page, `href="/platinum/scrollbar.css"`) {
			if strings.Contains(page, "\n::-webkit-scrollbar-button {") {
				t.Errorf("%s links the shared scroll bar and still carries a copy", e.Name())
			}
			continue
		}
		if !alwaysOn.MatchString(page) || !strings.Contains(page, "::-webkit-scrollbar-button") {
			continue
		}
		for _, want := range disabled {
			if !strings.Contains(page, want) {
				t.Errorf("%s keeps a scroll bar on but does not draw it with nothing to scroll (no %s): link /platinum/scrollbar.css", e.Name(), want)
			}
		}
	}
}

// TestScrollBarRulesCanMatch: a rule for a scroll bar's part in a state
// (:vertical, :end, :disabled, :active…) never matches, in Chromium or
// WebKit, when :root stands in an ancestor of the scroller —
// ":root[data-skin=\"cde\"] ::-webkit-scrollbar-button:vertical" or
// ":where(:root…) .x::-webkit-scrollbar-track:vertical". The CDE sheet's
// arrows went unused that way from its first day (2026-11-21 to
// 2026-11-24). A guard on the look goes on the scroller itself:
// ".x:where(:root:not([data-skin=\"cde\"]) *)::-webkit-scrollbar…".
func TestScrollBarRulesCanMatch(t *testing.T) {
	style := string(uiHTML)
	if a := strings.Index(style, "<style"); a >= 0 {
		style = style[a:]
		if b := strings.Index(style, "</style>"); b >= 0 {
			style = style[:b]
		}
	}
	commentRE := regexp.MustCompile(`(?s)/\*.*?\*/`)
	ruleRE := regexp.MustCompile(`([^{}]*)\{`)
	stateRE := regexp.MustCompile(`::-webkit-scrollbar[\w-]*:`)
	sheets := map[string]string{"the desk's page": style, "/platinum/scrollbar.css": scrollbarCSS, "/platinum/cde.css": cdeCSS}
	checked := 0
	for name, css := range sheets {
		for _, m := range ruleRE.FindAllStringSubmatch(commentRE.ReplaceAllString(css, ""), -1) {
			for _, sel := range splitTop(m[1]) {
				sel = strings.TrimSpace(sel)
				if !stateRE.MatchString(sel) {
					continue
				}
				checked++
				// the compounds before the scroller's own, split at the
				// selector's own combinators
				var ancestors []string
				depth, last := 0, 0
				for i, r := range sel {
					switch r {
					case '(', '[':
						depth++
					case ')', ']':
						depth--
					case ' ', '>', '+', '~':
						if depth == 0 {
							ancestors = append(ancestors, sel[last:i])
							last = i + 1
						}
					}
				}
				for _, a := range ancestors {
					if strings.Contains(a, ":root") {
						t.Errorf("%s: %q never matches: :root stands before the scroller; put the guard on the scroller (X:where(:root… *)::…)", name, sel)
						break
					}
				}
			}
		}
	}
	if checked < 50 {
		t.Fatalf("checked %d scroll bar selectors with a state; the sheets name them otherwise now?", checked)
	}
}
