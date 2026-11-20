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

// TestMenuAndCheckboxAreShared: the Platinum menu is one sheet and one
// script, /platinum/menu.css and /platinum/menu.js, and the checkbox one
// sheet, /platinum/checkbox.css. Seven apps carried the menu's block and
// six of them a script of their own to work it: three greys for an item
// that cannot be had, one menu with no arrow keys, rows lit by :hover in
// some and by the script in others. Four carried the checkbox, two with no
// keyboard ring and two with no disabled state (2026-11-19). A system app
// that shows a menu or a checkbox links the block, and none says it again.
func TestMenuAndCheckboxAreShared(t *testing.T) {
	for _, want := range []string{".dropdown {", ".dd-item {", ".dd-item.on {", ".dd-item.dis {", ".dd-sep {", ".dd-chk {", ".dropdown.icons .dd-item {"} {
		if !strings.Contains(menuCSS, want) {
			t.Errorf("/platinum/menu.css has no %s", want)
		}
	}
	if regexp.MustCompile(`(?m)^[^\n]*:hover[^{}\n]*\{`).MatchString(menuCSS) {
		t.Error("/platinum/menu.css lights a row by :hover: the script lights one row, .on")
	}
	for _, want := range []string{"window.platinumMenu = platinumMenu", `"ArrowDown"`, `"Escape"`, `"pointerup"`, `addEventListener("blur"`} {
		if !strings.Contains(menuJS, want) {
			t.Errorf("/platinum/menu.js has no %s", want)
		}
	}
	for _, want := range []string{"input[type=checkbox] {", ":checked", ":focus-visible", ":disabled", "label.check {"} {
		if !strings.Contains(checkboxCSS, want) {
			t.Errorf("/platinum/checkbox.css has no %s", want)
		}
	}
	menuCopy := regexp.MustCompile(`(?m)^\.(dropdown|dd-item(\.on|\.dis|:hover)?|dd-sep|dd-chk|dd-ico)\s*(,[^{]*)?\{`)
	boxCopy := regexp.MustCompile(`(?m)^(#\w+ )?(input\[type=checkbox\](:checked|:disabled)?|label\.check)\s*\{[^}]*(appearance|url\(|display: flex|box-shadow)`)
	entries, err := fs.ReadDir(sysAppsFS, "sysapps")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		dir := "sysapps/" + e.Name()
		files, _ := fs.ReadDir(sysAppsFS, dir)
		var all string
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
			all += src
			if strings.HasSuffix(name, ".js") {
				continue
			}
			if m := menuCopy.FindString(src); m != "" {
				t.Errorf("%s/%s carries a copy of the menu's block (%s): link /platinum/menu.css", e.Name(), name, strings.TrimSpace(m))
			}
			if m := boxCopy.FindString(src); m != "" {
				t.Errorf("%s/%s draws the checkbox itself: link /platinum/checkbox.css", e.Name(), name)
			}
		}
		has := func(s string) bool { return strings.Contains(all, s) }
		if (has(`class="dropdown`) || has(`"dropdown"`)) && !has(`href="/platinum/menu.css"`) {
			t.Errorf("%s shows a menu and does not link /platinum/menu.css", e.Name())
		}
		if has("platinumMenu(") && !has(`src="/platinum/menu.js"`) {
			t.Errorf("%s works a menu and does not link /platinum/menu.js", e.Name())
		}
		if (has(`type="checkbox"`) || has(`type: "checkbox"`)) && !has(`href="/platinum/checkbox.css"`) {
			t.Errorf("%s has a checkbox and does not link /platinum/checkbox.css", e.Name())
		}
	}
}

// TestDialogIsShared: a dialog in an app window is one block, the veil
// and the panel of /platinum/dialog.css, with /platinum/dialog.js to keep
// Tab inside it. Each app with a dialog carried the block: 14px inside
// the panel in three where the rule says 12, a Cancel 67px wide beside an
// OK of 58, a panel that touched a phone's edges, and only the Mac apps
// kept Tab from walking out under the veil, after which Escape no longer
// closed Paint's and Notes' dialogs (2026-11-19). A system app with a
// dialog links both, and none says the veil or the panel again.
func TestDialogIsShared(t *testing.T) {
	for _, want := range []string{".veil {", ".veil.on {", ".dlg {", ".dlg h2 {", ".dlg .btns {", ".dlg .btns button {", "padding: 12px", "min-width: 58px"} {
		if !strings.Contains(dialogCSS, want) {
			t.Errorf("/platinum/dialog.css has no %s", want)
		}
	}
	for _, want := range []string{`"Tab"`, `".veil.on"`, "shiftKey"} {
		if !strings.Contains(dialogJS, want) {
			t.Errorf("/platinum/dialog.js has no %s", want)
		}
	}
	// the veil's tint and the panel's bevel-and-shadow, said in a sheet of
	// the app's own: a copy
	copyRE := regexp.MustCompile(`(?m)^#?[\w#., -]*(veil|dlg|ask)[\w#., -]*\{[^}]*(background: rgba\(0,0,0,\.12\)|inset -1px -1px 0 #999, 2px 2px 0 rgba\(0,0,0,\.\d+\))`)
	entries, err := fs.ReadDir(sysAppsFS, "sysapps")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		dir := "sysapps/" + e.Name()
		files, _ := fs.ReadDir(sysAppsFS, dir)
		var all string
		for _, f := range files {
			name := f.Name()
			if !strings.HasSuffix(name, ".html") && !strings.HasSuffix(name, ".css") {
				continue
			}
			b, err := fs.ReadFile(sysAppsFS, dir+"/"+name)
			if err != nil {
				continue
			}
			src := string(b)
			all += src
			if m := copyRE.FindString(src); m != "" {
				t.Errorf("%s/%s carries a copy of the dialog's block (%.40s…): link /platinum/dialog.css", e.Name(), name, m)
			}
		}
		has := func(s string) bool { return strings.Contains(all, s) }
		if !has(`role="dialog"`) && !has(`id="veil"`) && !has(`class="veil`) {
			continue
		}
		if !has(`href="/platinum/dialog.css"`) || !has(`src="/platinum/dialog.js"`) {
			t.Errorf("%s has a dialog and does not link /platinum/dialog.css and /platinum/dialog.js", e.Name())
		}
		if regexp.MustCompile(`id="(veil2?|cd-veil)"(>| [^c])`).MatchString(all) {
			t.Errorf("%s has a veil that is not the shared one (class=\"veil\")", e.Name())
		}
	}
}

// TestTokensAreShared: the Platinum colours and faces are one block,
// /platinum/tokens.css, the desktop's own root values. Each app said them
// on its own :root, and --red and --mono had come to mean different
// things in different apps (2026-11-19). A system app links the sheet and
// says none of its names again.
func TestTokensAreShared(t *testing.T) {
	desk, err := uiFS.ReadFile("ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	// the sheet says what the desktop's root says, name for name
	val := func(src, name string) string {
		m := regexp.MustCompile(`--` + name + `:\s*([^;]+);`).FindStringSubmatch(src)
		if m == nil {
			return ""
		}
		return strings.Join(strings.Fields(m[1]), " ")
	}
	names := []string{"black", "g200", "g300", "g400", "g500", "g600", "g700", "g800", "hl", "lav", "green", "red", "font", "mono"}
	for _, n := range names {
		if got, want := val(tokensCSS, n), val(string(desk), n); got == "" || got != want {
			t.Errorf("/platinum/tokens.css says --%s: %q, the desktop %q", n, got, want)
		}
	}
	again := regexp.MustCompile(`(?m)^\s*--(` + strings.Join(names, "|") + `):`)
	entries, err := fs.ReadDir(sysAppsFS, "sysapps")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		dir := "sysapps/" + e.Name()
		files, _ := fs.ReadDir(sysAppsFS, dir)
		for _, f := range files {
			name := f.Name()
			if !strings.HasSuffix(name, ".html") && !strings.HasSuffix(name, ".css") {
				continue
			}
			b, err := fs.ReadFile(sysAppsFS, dir+"/"+name)
			if err != nil {
				continue
			}
			src := string(b)
			if name == "index.html" && !strings.Contains(src, `href="/platinum/tokens.css"`) {
				t.Errorf("%s does not link /platinum/tokens.css", e.Name())
			}
			for _, m := range again.FindAllStringSubmatch(src, -1) {
				// the Hub app's --mono waits for Livid's word on the face
				if e.Name() == "hub" && m[1] == "mono" {
					continue
				}
				t.Errorf("%s/%s says --%s again: it is /platinum/tokens.css's", e.Name(), name, m[1])
			}
		}
	}
}
