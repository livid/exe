package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"exe/internal/config"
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
// with the skin off it changes nothing. A scroll bar's part carries the
// skin on its scroller instead (cde.css, "scroll bars"): as an ancestor,
// :root[data-skin="cde"] never matches a part with a state.
func TestCDESheetIsServedAsWritten(t *testing.T) {
	const onScroller = `:where(:root[data-skin="cde"], :root[data-skin="cde"] *)::-webkit-scrollbar`
	ruleRE := regexp.MustCompile(`(?m)^([^\s/@*}][^{]*)\{`)
	for _, m := range ruleRE.FindAllStringSubmatch(cdeCSS, -1) {
		for _, sel := range splitTop(m[1]) {
			sel = strings.TrimSpace(sel)
			if sel != "" && !strings.HasPrefix(sel, `:root[data-skin="cde"]`) && !strings.HasPrefix(sel, onScroller) {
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

// TestCDEIcons: the CDE look's icon set (ui/cde-icons) goes into the page
// through innerHTML, so each drawing may hold only what the set is drawn
// with: <svg> and <rect>, whole-pixel rects inside the box, the symbolic
// classes and the named colours (docs/cde-icons/STYLE.md). Every icon of
// the catalog has each of its sizes, and the bundle serves them all.
func TestCDEIcons(t *testing.T) {
	var cat []struct {
		Name  string `json:"name"`
		Sizes []int  `json:"sizes"`
	}
	b, err := os.ReadFile("../../docs/cde-icons/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &cat); err != nil {
		t.Fatal(err)
	}
	attrs := map[string]map[string]bool{
		"svg":  {"xmlns": true, "width": true, "height": true, "viewBox": true, "shape-rendering": true},
		"rect": {"x": true, "y": true, "width": true, "height": true, "class": true, "fill": true},
	}
	classes := map[string]bool{"ik": true, "iw": true, "ig": true, "it": true, "ib": true, "is": true, "lamp": true}
	fill := regexp.MustCompile(`^(#[0-9a-fA-F]{3}|#[0-9a-fA-F]{6}|var\(--(lamp|yellow|red|blue|c[1-8][tbsf]?)\))$`)
	var bundle map[string]map[string]string
	if err := json.Unmarshal(cdeIconsJSON, &bundle); err != nil {
		t.Fatal(err)
	}
	files, elems := 0, [2]int{}
	for _, c := range cat {
		for _, size := range c.Sizes {
			name := fmt.Sprintf("%s.%d.svg", c.Name, size)
			src, err := uiFS.ReadFile("ui/cde-icons/" + name)
			if err != nil {
				t.Errorf("%s: missing", name)
				continue
			}
			files++
			// the bundle carries it merged (cdeMerged): the same paint on
			// every pixel, in fewer elements
			got, n := cdePaint(t, name+" in the bundle", bundle[c.Name][strconv.Itoa(size)], size)
			want, m := cdePaint(t, name, string(src), size)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: the bundle paints it otherwise", name)
			}
			if n > m || n == 0 {
				t.Errorf("%s: %d elements in the bundle, %d in the file", name, n, m)
			}
			elems[0] += m
			elems[1] += n
			d := xml.NewDecoder(bytes.NewReader(src))
			depth := 0
			for {
				tok, err := d.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Errorf("%s: %v", name, err)
					break
				}
				switch e := tok.(type) {
				case xml.StartElement:
					depth++
					ok := attrs[e.Name.Local]
					if ok == nil || (e.Name.Local == "svg") != (depth == 1) {
						t.Errorf("%s: <%s> is not allowed here", name, e.Name.Local)
						continue
					}
					var x, y, w, h int
					for _, a := range e.Attr {
						k := a.Name.Local
						if a.Name.Space == "xmlns" || (k == "xmlns" && a.Name.Space == "") {
							k = "xmlns"
						}
						if !ok[k] {
							t.Errorf("%s: %s=%q on <%s> is not allowed", name, k, a.Value, e.Name.Local)
						}
						switch k {
						case "class":
							for _, c := range strings.Fields(a.Value) {
								if !classes[c] {
									t.Errorf("%s: class %q", name, c)
								}
							}
						case "fill":
							if !fill.MatchString(a.Value) {
								t.Errorf("%s: fill %q", name, a.Value)
							}
						case "viewBox":
							if a.Value != fmt.Sprintf("0 0 %d %d", size, size) {
								t.Errorf("%s: viewBox %q", name, a.Value)
							}
						case "x", "y", "width", "height":
							n, err := strconv.Atoi(a.Value)
							if err != nil || n < 0 {
								t.Errorf("%s: %s=%q is not a whole pixel", name, k, a.Value)
							}
							*map[string]*int{"x": &x, "y": &y, "width": &w, "height": &h}[k] = n
						}
					}
					if e.Name.Local == "rect" && (x+w > size || y+h > size) {
						t.Errorf("%s: a rect leaves the %d box", name, size)
					}
				case xml.EndElement:
					depth--
				case xml.ProcInst, xml.Directive:
					t.Errorf("%s: %T is not allowed", name, tok)
				}
			}
		}
	}
	ents, _ := uiFS.ReadDir("ui/cde-icons")
	if len(ents) != files || files == 0 {
		t.Errorf("ui/cde-icons holds %d files, the catalog names %d", len(ents), files)
	}
	t.Logf("%d drawings: %d rects in the files, %d paths in the bundle", files, elems[0], elems[1])
}

// cdePaint is what a drawing paints on its grid, pixel by pixel: the
// class and fill of the last rect, or path subpath, to cover it. A path
// is read as cdeMerged writes one; anything else fails.
func cdePaint(t *testing.T, name, svg string, size int) (map[[2]int]string, int) {
	t.Helper()
	sub := regexp.MustCompile(`^M(\d+) (\d+)h(\d+)v(\d+)h-(\d+)z`)
	grid, n := map[[2]int]string{}, 0
	fill := func(x, y, w, h int, paint string) {
		for j := y; j < y+h; j++ {
			for i := x; i < x+w; i++ {
				if i < 0 || j < 0 || i >= size || j >= size {
					t.Errorf("%s: paints outside its %d box", name, size)
					return
				}
				grid[[2]int{i, j}] = paint
			}
		}
	}
	d := xml.NewDecoder(strings.NewReader(svg))
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			break
		}
		e, ok := tok.(xml.StartElement)
		if !ok || e.Name.Local == "svg" {
			continue
		}
		n++
		a := map[string]string{}
		for _, at := range e.Attr {
			a[at.Name.Local] = at.Value
		}
		paint := a["class"] + "|" + a["fill"]
		num := func(s string) int { v, _ := strconv.Atoi(s); return v }
		switch e.Name.Local {
		case "rect":
			fill(num(a["x"]), num(a["y"]), num(a["width"]), num(a["height"]), paint)
		case "path":
			p := a["d"]
			for p != "" {
				m := sub.FindStringSubmatch(p)
				if m == nil || m[3] != m[5] {
					t.Errorf("%s: a path it cannot read: %.40s", name, p)
					break
				}
				fill(num(m[1]), num(m[2]), num(m[3]), num(m[4]), paint)
				p = p[len(m[0]):]
			}
		default:
			t.Errorf("%s: <%s>", name, e.Name.Local)
		}
	}
	return grid, n
}

// TestCDESheetServed: cde.css, which every themed page links, goes out
// gzipped to a browser that takes it and plain to one that does not, each
// with a tag of its own, and a page whose copy is current is answered 304.
func TestCDESheetServed(t *testing.T) {
	s := New(&config.Config{}, nil, nil, "", t.TempDir())
	get := func(enc, match string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/platinum/cde.css", nil)
		if enc != "" {
			r.Header.Set("Accept-Encoding", enc)
		}
		if match != "" {
			r.Header.Set("If-None-Match", match)
		}
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, r)
		return rec
	}
	z := get("gzip, deflate, br", "")
	if z.Code != 200 || z.Header().Get("Content-Encoding") != "gzip" || z.Header().Get("ETag") == "" {
		t.Fatalf("gzip: %d %q %q", z.Code, z.Header().Get("Content-Encoding"), z.Header().Get("ETag"))
	}
	zr, err := gzip.NewReader(z.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(zr); string(b) != cdeCSS {
		t.Errorf("the gzipped sheet is not cde.css (%d bytes against %d)", len(b), len(cdeCSS))
	}
	plain := get("", "")
	if plain.Code != 200 || plain.Header().Get("Content-Encoding") != "" || plain.Body.String() != cdeCSS {
		t.Errorf("plain: %d %q, %d bytes", plain.Code, plain.Header().Get("Content-Encoding"), plain.Body.Len())
	}
	if plain.Header().Get("ETag") == z.Header().Get("ETag") {
		t.Errorf("the plain and the gzipped sheet share the tag %s", z.Header().Get("ETag"))
	}
	if !strings.Contains(z.Header().Get("Vary"), "Accept-Encoding") || z.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("Vary %q, Cache-Control %q", z.Header().Get("Vary"), z.Header().Get("Cache-Control"))
	}
	for _, c := range []struct{ enc, tag string }{{"gzip", z.Header().Get("ETag")}, {"", plain.Header().Get("ETag")}} {
		if again := get(c.enc, c.tag); again.Code != 304 || again.Body.Len() != 0 {
			t.Errorf("%q with its tag: %d, %d bytes", c.enc, again.Code, again.Body.Len())
		}
	}
}
