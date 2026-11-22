package server

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"exe/internal/theme"
)

// TestCDEAnswersEveryColour: the CDE skin (platinum/cde.css, docs/skins.md)
// gives each colour of the desk a CDE colour by redefining the variable
// internal/theme put where the colour stands (--b-ddd, a ground of #ddd;
// --l-262626, a black line). A colour that the desk's page or a shared
// block gains, with no answer in the sheet, stays Platinum's grey in the
// middle of a CDE window, and nothing else would say so: the night has
// TestThemeNight for the same reason. Each variable is answered in the
// sheet's map or kept, by name, in its cde-keep list (a status colour, a
// glyph's pixels, a picture); a kept name that nothing uses any more goes.
// It catches a new colour, not a new shape: a new control drawn with
// colours the map knows looks Platinum in shape under CDE all the same.
func TestCDEAnswersEveryColour(t *testing.T) {
	useRE := regexp.MustCompile(`var\(--([tblsfgi]-[0-9a-f]{3,8}(?:-[a-z0-9]+)*)\)`)
	used := map[string]string{}
	add := func(where, src string) {
		for _, m := range useRE.FindAllStringSubmatch(src, -1) {
			if _, ok := used[m[1]]; !ok {
				used[m[1]] = where
			}
		}
	}
	add("the desk's page", string(theme.Page(uiHTML)))
	for name, css := range map[string]string{"controls.css": controlsCSS, "menu.css": menuCSS, "checkbox.css": checkboxCSS,
		"combo.css": comboCSS, "scrollbar.css": scrollbarCSS, "dialog.css": dialogCSS, "tokens.css": tokensCSS} {
		add("/platinum/"+name, string(theme.Stylesheet([]byte(css))))
	}
	if len(used) < 100 {
		t.Fatalf("found %d colour variables in the desk and the shared blocks; the theme names them otherwise now?", len(used))
	}

	answered := map[string]bool{}
	for _, m := range regexp.MustCompile(`--([tblsfgi]-[0-9a-f]{3,8}(?:-[a-z0-9]+)*)\s*:`).FindAllStringSubmatch(cdeCSS, -1) {
		answered[m[1]] = true
	}
	a, b := strings.Index(cdeCSS, "cde-keep:"), strings.Index(cdeCSS, "end-cde-keep")
	if a < 0 || b < a {
		t.Fatal("platinum/cde.css has no cde-keep: … end-cde-keep list")
	}
	kept := map[string]bool{}
	for _, f := range strings.Fields(cdeCSS[a+len("cde-keep:") : b]) {
		kept[strings.TrimPrefix(f, "--")] = true
	}

	var missing []string
	for n, where := range used {
		if !answered[n] && !kept[n] {
			missing = append(missing, "--"+n+" ("+where+")")
		}
		if answered[n] && kept[n] {
			t.Errorf("--%s is both answered and kept in platinum/cde.css", n)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("CDE has no answer for %s: map it in platinum/cde.css, or keep it by name in its cde-keep list", m)
	}
	var stale []string
	for n := range kept {
		if _, ok := used[n]; !ok {
			stale = append(stale, "--"+n)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("platinum/cde.css keeps %s, which nothing uses now: take it out of cde-keep", strings.Join(stale, " "))
	}
}

// TestCDESheetIsServedAsWritten: the CDE sheet has no night of its own (its
// palette is its appearance) and holds no rule outside data-skin="cde", so
// with the skin off it changes nothing.
func TestCDESheetIsServedAsWritten(t *testing.T) {
	ruleRE := regexp.MustCompile(`(?m)^([^\s/@*}][^{]*)\{`)
	for _, m := range ruleRE.FindAllStringSubmatch(cdeCSS, -1) {
		for _, sel := range splitTop(m[1]) {
			sel = strings.TrimSpace(sel)
			if sel != "" && !strings.HasPrefix(sel, `:root[data-skin="cde"]`) {
				t.Errorf("platinum/cde.css has a rule outside the skin: %q", sel)
			}
		}
	}
}

// splitTop splits a selector list at its own commas, not at those inside
// :is(), :not() or an attribute's brackets.
func splitTop(list string) []string {
	var out []string
	depth, last := 0, 0
	for i, r := range list {
		switch r {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, list[last:i])
				last = i + 1
			}
		}
	}
	return append(out, list[last:])
}
