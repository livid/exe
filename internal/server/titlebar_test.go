package server

import (
	"regexp"
	"strings"
	"testing"
)

// TestTitleBarsAreBuilt: a window's title bar is made in one place, tbFill
// and titleBar at the head of the desk page's script (docs/skins.md). It
// was written out 40 times, 28 in the page's markup and 12 in the script,
// the same stripes and boxes each time (2026-11-21): a change to the bar,
// or another look for it, had 40 places to go and would miss one. A bar
// written in the page says its boxes in data-tb and holds only its .title;
// nothing outside the builder writes a stripe or a title-bar box. The one
// exception is the Stickies' bar, a note's, whose boxes are glyphs of its
// own (stickyShow).
func TestTitleBarsAreBuilt(t *testing.T) {
	lines := strings.Split(string(uiHTML), "\n")
	begin, end := -1, -1
	for i, l := range lines {
		switch strings.TrimSpace(l) {
		case "// titlebar-builder:begin":
			begin = i
		case "// titlebar-builder:end":
			end = i
		}
	}
	if begin < 0 || end < begin {
		t.Fatal("the desk page has no title-bar builder (// titlebar-builder:begin … // titlebar-builder:end)")
	}
	for _, want := range []string{"function tbFill(", "function titleBar(", `querySelectorAll(".titlebar[data-tb]")`} {
		if !strings.Contains(strings.Join(lines[begin:end], "\n"), want) {
			t.Errorf("the title-bar builder has no %s", want)
		}
	}
	part := regexp.MustCompile(`class="stripe"|class: "stripe"|class="tbox|class: "tbox|class: "titlebar"`)
	bar := regexp.MustCompile(`<div class="titlebar[^"]*"[^>]*>`)
	built := 0
	for i, l := range lines {
		if i >= begin && i <= end {
			continue
		}
		if strings.Contains(l, "stickyGlyph(STICKY_CLOSE") { // the Stickies' own bar
			continue
		}
		if m := part.FindString(l); m != "" {
			t.Errorf("index.html:%d writes a title bar's part (%s): make the bar with titleBar(spec) or data-tb", i+1, m)
		}
		for _, m := range bar.FindAllString(l, -1) {
			if !strings.Contains(m, "data-tb=") {
				t.Errorf("index.html:%d writes a title bar by hand (%s): say its boxes in data-tb", i+1, m)
				continue
			}
			built++
		}
	}
	if built < 28 {
		t.Errorf("%d title bars in the page say data-tb, want the 28 written there", built)
	}
}
