package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestControlsAreShared: the push button and the text field are one block,
// /platinum/controls.css, and so is the pop-up menu button. Each system app
// carried a copy once, and the copies drifted: four disabled buttons, two
// sunken frames, a field with no focus ring, a pop-up whose highlight ran a
// pixel over its arrow well (2026-11-19). A page with a push button or a
// field links the block, and no sheet of a system app says the block again.
func TestControlsAreShared(t *testing.T) {
	for _, want := range []string{
		"button.ghost {", "button.ghost:active", "button.ghost:disabled", "button.ghost.default {",
		"button:focus-visible", "input[type=text] {", "input[type=text]:focus", "input[type=text]:disabled",
	} {
		if !strings.Contains(controlsCSS, want) {
			t.Errorf("/platinum/controls.css has no %s", want)
		}
	}
	// a rule whose whole selector is the block's own: a copy. A rule that
	// adds a place (#bar button.ghost) or one thing (input[type=text] {
	// width }) is the app's, and the frame's shadows in it are a copy too.
	copyRE := regexp.MustCompile(`(?m)^(button\.ghost(:active|:disabled|\.default|\.on)?|input\[type=text\]:focus|\.popup( \.well( [ib])?|::before| select)?)\s*(,[^{]*)?\{`)
	frameRE := regexp.MustCompile(`(?m)^input\[type=text\][^{]*\{[^}]*box-shadow`)
	usesRE := regexp.MustCompile(`class="[^"]*\bghost\b|"ghost[ "]|<input type="text"|type: "text"`)
	entries, err := fs.ReadDir(sysAppsFS, "sysapps")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		dir := "sysapps/" + e.Name()
		files, _ := fs.ReadDir(sysAppsFS, dir)
		uses, links := false, false
		for _, f := range files {
			name := f.Name()
			if !strings.HasSuffix(name, ".html") && !strings.HasSuffix(name, ".css") && !strings.HasSuffix(name, ".js") {
				continue
			}
			b, err := fs.ReadFile(sysAppsFS, dir+"/"+name)
			if err != nil {
				continue
			}
			src := string(b)
			uses = uses || usesRE.MatchString(src)
			links = links || strings.Contains(src, `href="/platinum/controls.css"`)
			if strings.HasSuffix(name, ".js") {
				continue
			}
			if m := copyRE.FindString(src); m != "" {
				t.Errorf("%s/%s carries a copy of a shared block (%s): link /platinum/controls.css or /platinum/popup.css", e.Name(), name, strings.TrimSpace(m))
			}
			if frameRE.MatchString(src) {
				t.Errorf("%s/%s draws the text field's frame itself: link /platinum/controls.css", e.Name(), name)
			}
		}
		if uses && !links {
			t.Errorf("%s has a push button or a text field and does not link /platinum/controls.css", e.Name())
		}
	}
}
