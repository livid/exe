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
