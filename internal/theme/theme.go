// Package theme gives the desk and its apps a night.
//
// The stylesheets stay written as Platinum says them, #ccc and #262626.
// A page on its way out of the daemon is read once: a variable is put
// where every colour stands, and the page's head defines the variables
// twice, by day with the colours as they were written and by night. A
// reader whose system is dark gets the night's unless Appearance says
// Light, and anyone gets them when it says Dark (docs/platinum.md,
// "Appearance").
//
// A variable is named for the job the colour does and for the colour:
// --t-666 is #666 as text, --b-fff white as a ground. The job is in the
// name because one Platinum grey does several, and each wants another
// value by night: #999 is a faint word (lighter by night), the shadow
// edge of a bevel (darker), and a hairline round a picture (lighter
// again). The kinds, by the property a colour is found in:
//
//	t  text: color and its kin
//	b  a ground: background
//	l  a line: border, outline
//	s  a bevel or a shadow: box-shadow
//	f  a pixel glyph's fill
//	g  a stop of a gradient: the title bar's stripes, the close box
//	i  a picture drawn inside the sheet: a tab's shape, an arrow, the
//	   desktop's tile
//
// and after the colour, where the selector says the colour stands
// somewhere particular, what it says (where): -p a button held down, and
// a few more.
//
// The night of a colour is the table's (night.go) when the table has
// it: every colour of the desk's own sheet does, and a test names one
// that does not. A colour the table has never met — an app's own —
// gets a night worked out from the colour and its job (auto), so an app
// that knows nothing of any of this is dark at night all the same.
//
// Nothing here changes the day: a variable's day value is the literal
// it replaced.
package theme

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// root is the chrome's own handful of variables (the desk's :root,
// popup.css's fallbacks, and the apps' /platinum/tokens.css, which a
// page links and so does not say itself), read here as the colours they
// are: a rule that says var(--g400) gets the night of #ccc in the job it
// does there. A page that says one of these names on its own root with
// another colour is believed (Learn).
var root = map[string]string{"black": "#262626", "g200": "#eee", "g300": "#ddd", "g400": "#ccc", "g500": "#bbb",
	"g600": "#999", "g700": "#808080", "g800": "#666", "hl": "#333399", "lav": "#ccf",
	"green": "#1f9e33", "red": "#cc3333"}

// named is the few colour words a sheet may say in place of a number.
var named = map[string]string{"white": "#fff", "black": "#000", "gray": "#808080", "grey": "#808080", "silver": "#c0c0c0",
	"lightgray": "#d3d3d3", "lightgrey": "#d3d3d3", "darkgray": "#a9a9a9", "darkgrey": "#a9a9a9", "dimgray": "#696969",
	"dimgrey": "#696969", "gainsboro": "#dcdcdc", "whitesmoke": "#f5f5f5"}

var (
	colourRE = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\([^)]*\)|\b(?:white|black|gr[ae]y|silver|lightgr[ae]y|darkgr[ae]y|dimgr[ae]y|gainsboro|whitesmoke)\b|var\(--[\w-]+(?:\s*,\s*[^()]*)?\)`)
	varRefRE = regexp.MustCompile(`^var\(--([\w-]+)`)
	// a page's own colour, kept in a variable on its root: --red: #7a1010
	ownVarRE   = regexp.MustCompile(`(?m)(?:^|[;{\s])--([\w-]+)\s*:\s*([^;}]+)`)
	rootRuleRE = regexp.MustCompile(`(?s)(?:^|\})\s*(?:/\*.*?\*/\s*)*(?::root|html)\s*\{([^}]*)\}`)
	pictureRE  = regexp.MustCompile(`url\((?:'[^']*'|"[^"]*"|[^)]*)\)|(?:repeating-)?(?:linear|radial|conic)-gradient\(`)
	nestRE     = regexp.MustCompile(`^@(media|supports|layer|container)\b`)
	numRE      = regexp.MustCompile(`[\d.]+%?`)
	heldRE     = regexp.MustCompile(`:active|\[aria-(pressed|current|expanded)=true\]|\.on\b|\.down\b`)
	etchRE     = regexp.MustCompile(`(\.sep|-sep)\b`)
	// a row that is chosen or under the pointer: it wears the highlight
	chosenRE = regexp.MustCompile(`:hover|:checked|\.(sel|selected|hot|current)\b|\.menu\b[^,]*\.open\b`)
	// the open tab of a row of tabs
	tabRE  = regexp.MustCompile(`\.tab\b[^,]*\.(active|on|open|sel|current)\b|\.tab\b[^,]*\[aria-selected=.?true.?\]`)
	faceRE = regexp.MustCompile(`(?i)fill=(["'])%23(?:fff|ffffff)(["'])`)
	// the scroll box of a scroll bar, in any sheet that copied the block
	boxRE = regexp.MustCompile(`scrollbar-thumb`)
	// one plain rule of a sheet, and the ground it sets
	plainRuleRE = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	groundRE    = regexp.MustCompile(`(?i)(?:^|;)\s*background(?:-color)?\s*:\s*([^;]+)`)
	commentRE   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	insetLineRE = regexp.MustCompile(`^(?:inset\s+)?(?:0|-?1px)\s+(?:0|-?1px)\s+0(?:\s+0)?\s+\S+(?:\s+inset)?$`)
	goldRE      = regexp.MustCompile(`\.(bell|spark|sgl)\b`)
	svgHexRE    = regexp.MustCompile(`%23([0-9a-fA-F]{3,6})\b`)
	svgInkRE    = regexp.MustCompile(`fill=(["'])black(["'])`)
	pngRE       = regexp.MustCompile(`^url\(["']?(data:image/png;base64,([A-Za-z0-9+/=]+))["']?\)$`)
	// pictures that keep the day whatever the scheme: Software Update's
	// barber pole is a colour of its own, not a grey of the chrome
	keepPictureRE = regexp.MustCompile(`#su-bar\b`)
)

// svgNight is the night of the greys a picture in a sheet is drawn in:
// a tab's shape, a note's grip, a scroll box, an arrow.
var svgNight = map[string]string{"000": "000", "aaa": "222", "ccc": "3b3b3b", "ddd": "5a5a5a", "bbb": "1a1a1a", "eee": "2b2b2b",
	"fff": "6c6c6c", "777777": "111111", "cccccc": "3b3b3b", "ffffff": "6c6c6c", "333399": "20204a", "ccccff": "5a5ab0",
	"eeeeee": "7a7ad0", "000066": "101030", "9999ff": "4a4a9a", "888888": "555555"}

// A Sheet reads stylesheets and keeps what it found in them: one Sheet
// for all the sheets of one page, so that one variable is one colour.
type Sheet struct {
	root    map[string]string // a variable of the page's own -> the colour it is, on the root
	day     map[string]string // variable -> the literal it stands for
	nights  map[string]string // variable -> its night, when the sheet itself decides it (a picture)
	Lost    map[string]string // a variable the table has no night for -> a rule that uses it
	Tokens  []string          // every colour replaced, in order, as it was written
	Strange []string          // a colour in a property no kind is known for
	// Skip names a variable the page's scripts may set: it is not read as a colour
	Skip func(name string) bool
	inks []string // the selectors whose ground is ink (#262626): what is white on them turns dark
	rule ruleCtx  // what the rule being read says besides the colour at hand
}

// ruleCtx is what a rule's other declarations say about the box a colour
// is in: one colour does another job in a groove than round a field.
type ruleCtx struct {
	groove bool // a line of shadow with a line of white beside it: engraved, not an edge
	float  bool // a white box that casts a shadow: it stands over the page, as a menu does
	tile   bool // a PNG laid over the whole box, again and again: a ground, as the desktop's pattern is
	bevel  bool // border-color says all four sides, white on two and #999 on two: a bevel drawn with borders
	note   bool // the ground is a note's yellow (a toast's #ffffc9, a notice's #ffff99)
}

// New is an empty Sheet.
func New() *Sheet {
	t := &Sheet{root: map[string]string{}, day: map[string]string{}, nights: map[string]string{}, Lost: map[string]string{}}
	for k, v := range root {
		t.root[k] = v
	}
	return t
}

// Learn reads the colours a page keeps in variables of its own on its
// root (--red: #7a1010), so that a rule that says var(--red) gets the
// night of that red in the job it does there, as var(--g400) does.
// A variable some other rule sets again, or one named by Skip (what the
// page's scripts and style attributes mention: they may set it), stays
// the page's own business and is not read as a colour.
func (t *Sheet) Learn(css string) {
	count := map[string]int{}
	for _, m := range ownVarRE.FindAllStringSubmatch(css, -1) {
		count[m[1]]++
	}
	for _, r := range rootRuleRE.FindAllStringSubmatch(css, -1) {
		for _, m := range ownVarRE.FindAllStringSubmatch(r[1], -1) {
			nm, val := m[1], strings.TrimSpace(m[2])
			if count[nm] != 1 || (t.Skip != nil && t.Skip(nm)) {
				continue
			}
			if loc := colourRE.FindStringIndex(val); loc == nil || loc[0] != 0 || loc[1] != len(val) || strings.HasPrefix(val, "var(") {
				continue
			}
			if _, _, _, _, ok := rgba(val); ok {
				t.root[nm] = val
			}
		}
	}
}

// NightOf is the night of one colour in one job (a kind: "b" a ground,
// "t" text, and so on), for code that paints by script what a sheet
// would say, and for the test that holds the two together.
func NightOf(kd, lit string) string {
	t := New()
	key := kd + "-" + name(lit)
	t.day[key] = lit
	return t.Night(key)
}

// Define makes a variable stand whether or not a rule uses it: for a
// page's script that writes a rule of its own in the variables.
func (t *Sheet) Define(key, day string) { t.day[key] = day }

// Day is a variable's day value, and whether the sheet has the variable.
func (t *Sheet) Day(key string) (string, bool) { v, ok := t.day[key]; return v, ok }

// rgba reads a colour as written: #rgb, #rrggbb, #rrggbbaa, rgb(), rgba()
// with commas or with spaces and a slash, or one of the few words.
func rgba(lit string) (r, g, b uint8, a float64, ok bool) {
	s := strings.ToLower(strings.TrimSpace(lit))
	if h, is := named[s]; is {
		s = h
	}
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		if len(h) == 3 || len(h) == 4 {
			var w strings.Builder
			for _, c := range h {
				w.WriteRune(c)
				w.WriteRune(c)
			}
			h = w.String()
		}
		if len(h) != 6 && len(h) != 8 {
			return 0, 0, 0, 0, false
		}
		n, err := strconv.ParseUint(h[:6], 16, 32)
		if err != nil {
			return 0, 0, 0, 0, false
		}
		a = 1
		if len(h) == 8 {
			x, _ := strconv.ParseUint(h[6:], 16, 32)
			a = float64(x) / 255
		}
		return uint8(n >> 16), uint8(n >> 8), uint8(n), a, true
	}
	if !strings.HasPrefix(s, "rgb") {
		return 0, 0, 0, 0, false
	}
	p := numRE.FindAllString(s[strings.Index(s, "(")+1:], -1)
	if len(p) < 3 {
		return 0, 0, 0, 0, false
	}
	ch := func(x string) uint8 {
		if strings.HasSuffix(x, "%") {
			f, _ := strconv.ParseFloat(strings.TrimSuffix(x, "%"), 64)
			return uint8(math.Round(f * 2.55))
		}
		f, _ := strconv.ParseFloat(x, 64)
		return uint8(math.Min(255, math.Round(f)))
	}
	a = 1
	if len(p) > 3 {
		if strings.HasSuffix(p[3], "%") {
			f, _ := strconv.ParseFloat(strings.TrimSuffix(p[3], "%"), 64)
			a = f / 100
		} else {
			a, _ = strconv.ParseFloat(p[3], 64)
		}
	}
	return ch(p[0]), ch(p[1]), ch(p[2]), a, true
}

// name is a colour as a variable's name says it: fff for white and
// #ffffff alike, 339 for #333399, rgba-0-0-0-12 for 12% black.
func name(lit string) string {
	r, g, b, a, ok := rgba(lit)
	if !ok {
		return "x" + strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
				return c
			}
			return -1
		}, strings.ToLower(lit))
	}
	if a >= 0.999 {
		h := fmt.Sprintf("%02x%02x%02x", r, g, b)
		if h[0] == h[1] && h[2] == h[3] && h[4] == h[5] {
			return string([]byte{h[0], h[2], h[4]})
		}
		return h
	}
	return fmt.Sprintf("rgba-%d-%d-%d-%02d", r, g, b, int(a*100+0.5))
}

func kind(prop string) string {
	switch {
	case prop == "color", prop == "-webkit-text-fill-color", prop == "text-decoration-color", prop == "caret-color", prop == "accent-color":
		return "t"
	case prop == "fill", prop == "stroke":
		return "f"
	case strings.HasPrefix(prop, "background"):
		return "b"
	case strings.HasPrefix(prop, "border"), strings.HasPrefix(prop, "outline"), strings.HasPrefix(prop, "column-rule"):
		return "l"
	case prop == "box-shadow", prop == "text-shadow":
		return "s"
	}
	return ""
}

// where is what a rule says about where its colour stands, as the end
// of the variable's name; "" for nowhere particular. Most of it is the
// selector's word; a groove and a box that floats are known by the
// rule's other declarations (ruleCtx).
func (t *Sheet) where(sel, kd, nm, value string) string {
	s := strings.TrimSpace(sel)
	// the glint on gold stays white
	if kd == "f" && nm == "fff" && goldRE.MatchString(s) && !strings.Contains(s, "aria-pressed") {
		return "glint"
	}
	// a window's grow box is a bevel drawn as a glyph, and the Control
	// Strip's scroll arrows are ink on its dark plate
	if kd == "f" && strings.Contains(s, ".grow-box") {
		return "grow"
	}
	if kd == "f" && strings.Contains(s, ".cs-well") {
		return "well"
	}
	// the disclosure triangle, the Finder list's and the Claude Code
	// window's days: Platinum's lavender with a drop shadow, on the white
	// frame. Its outline is a line that must be seen, its lavender the
	// scroll box's ramp and its shadow a shadow, at rest and pressed: one
	// night of its own, whatever each colour does elsewhere
	if kd == "f" && (strings.Contains(s, ".fl-tri") || strings.Contains(s, ".sess-tri")) {
		return "tri"
	}
	// a scroll box is drawn from Platinum's lavender ramp, edge, body and
	// shade, at rest and one step down when dragged: the whole ramp has
	// one night of its own (boxNight), whatever each grey of it does
	// elsewhere
	if _, ok := boxNight[nm]; ok && (kd == "g" || kd == "s" || kd == "l") && boxRE.MatchString(s) {
		return "box"
	}
	// white on a ground of ink (the chosen tool of a palette): the ink
	// turns light by night, so what is written on it turns dark
	if (kd == "t" || kd == "f") && nm == "fff" && t.onInk(s) {
		return "ink"
	}
	// a white glyph on a chosen row stays white: the highlight is under it
	if kd == "f" && nm == "fff" && chosenRE.MatchString(s) {
		return "p"
	}
	// an etched line, a menu's or a groove's: shadow over light
	if kd == "l" && (nm == "999" || nm == "fff") && (etchRE.MatchString(s) || t.rule.groove) {
		return "etch"
	}
	if kd == "l" && (nm == "888" || nm == "808080") && t.rule.groove {
		return "etch"
	}
	// a bevel drawn with borders: its #999 is the shadow edge, as dark by
	// night as a bevel's drawn with box-shadow, not a line that must be seen
	if kd == "l" && nm == "999" && t.rule.bevel {
		return "bevel"
	}
	// a note, a toast's or a notice's: by night the yellow is its ink and
	// the paper is dark, for the night of a yellow ground is olive. A
	// notice's two boxes are bevels drawn as glyphs, in one ramp of greys
	if t.rule.note && ((kd == "b" && (nm == "ffffc9" || nm == "ff9")) || (kd == "t" && nm == "000")) {
		return "note"
	}
	if kd == "f" && strings.Contains(s, ".nt-box") {
		return "note"
	}
	// a white box over the page, a menu of the page's own: a step lighter
	// than the page by night, where its black edge and its shadow are lost
	if kd == "b" && nm == "fff" && t.rule.float {
		return "float"
	}
	// a button held down, a segment chosen: its bevel is lit from below
	held := heldRE.MatchString(s) && !strings.Contains(s, ":disabled:active")
	if held && (kd == "s" || kd == "f" || (kd == "b" && (nm == "666" || nm == "888" || nm == "262626"))) {
		return "p"
	}
	return ""
}

// onInk reports a selector that is, or stands inside, one whose ground
// is ink.
func (t *Sheet) onInk(sel string) bool {
	for _, part := range strings.Split(sel, ",") {
		p := strings.Join(strings.Fields(part), " ")
		for _, k := range t.inks {
			if p == k || (strings.HasPrefix(p, k) && !isNameByte(p[len(k)])) {
				return true
			}
		}
	}
	return false
}

// grounds reads which selectors of a sheet lay a ground of ink.
func (t *Sheet) grounds(css string) {
	for _, m := range plainRuleRE.FindAllStringSubmatch(commentRE.ReplaceAllString(css, ""), -1) {
		g := groundRE.FindStringSubmatch(m[2])
		if g == nil {
			continue
		}
		ink := false
		for _, tok := range colourRE.FindAllString(g[1], -1) {
			lit := tok
			if v := varRefRE.FindStringSubmatch(tok); v != nil {
				lit = t.root[v[1]]
			}
			if _, _, _, _, ok := rgba(lit); ok && name(lit) == "262626" {
				ink = true
			}
		}
		if !ink {
			continue
		}
		for _, part := range strings.Split(m[1], ",") {
			if p := strings.Join(strings.Fields(part), " "); p != "" && !strings.HasPrefix(p, "@") {
				t.inks = append(t.inks, p)
			}
		}
	}
}

// context reads a rule's declarations for what they say together.
func (t *Sheet) context(body []string) ruleCtx {
	var c ruleCtx
	sides, dark, light, full, insetWhite, white, drop := 0, "", "", false, false, false, false
	png, once := false, false
	is := func(v string, names ...string) bool {
		for _, tok := range colourRE.FindAllString(v, -1) {
			lit := tok
			if m := varRefRE.FindStringSubmatch(tok); m != nil {
				lit = t.root[m[1]]
			}
			if _, _, _, _, ok := rgba(lit); !ok {
				continue
			}
			for _, n := range names {
				if name(lit) == n {
					return true
				}
			}
		}
		return false
	}
	for _, d := range body {
		d = commentRE.ReplaceAllString(d, "")
		k := strings.IndexByte(d, ':')
		if k < 0 {
			continue
		}
		prop, v := strings.ToLower(strings.TrimSpace(d[:k])), strings.TrimSpace(d[k+1:])
		if strings.HasPrefix(prop, "background") {
			png = png || strings.Contains(v, "data:image/png")
			once = once || strings.Contains(v, "no-repeat")
		}
		switch prop {
		case "border-top", "border-bottom", "border-left", "border-right":
			sides++
			if is(v, "999", "888", "808080") {
				dark = prop
			} else if is(v, "fff") {
				light = prop
			}
		case "border":
			full = full || t.hasColour(v)
		case "border-color":
			c.bevel = c.bevel || (is(v, "fff") && is(v, "999"))
		case "background", "background-color":
			white = white || (!strings.Contains(v, "gradient(") && !strings.Contains(v, "url(") && is(v, "fff"))
			c.note = c.note || (!strings.Contains(v, "gradient(") && !strings.Contains(v, "url(") && is(v, "ffffc9", "ff9"))
		case "box-shadow":
			for _, part := range splitTop(v) {
				part = strings.TrimSpace(part)
				if strings.Contains(part, "inset") {
					insetWhite = insetWhite || (insetLineRE.MatchString(part) && is(part, "fff"))
					continue
				}
				// a shadow cast on the page: dark, and off to one side
				tok := colourRE.FindString(part)
				lit := tok
				if m := varRefRE.FindStringSubmatch(tok); m != nil {
					lit = t.root[m[1]]
				}
				r, g, b, _, ok := rgba(lit)
				n := numRE.FindAllString(colourRE.ReplaceAllString(part, ""), -1)
				if ok && int(r)+int(g)+int(b) < 300 && len(n) >= 2 && (n[0] != "0" || n[1] != "0") {
					drop = true
				}
			}
		}
	}
	opposite := map[string]string{"border-top": "border-bottom", "border-bottom": "border-top", "border-left": "border-right", "border-right": "border-left"}
	c.groove = !full && dark != "" && sides <= 2 && (insetWhite || (light != "" && opposite[dark] == light))
	c.float = white && drop
	c.tile = png && !once
	return c
}

// splitTop splits a value at its commas, outside brackets.
func splitTop(v string) []string {
	var out []string
	depth, last := 0, 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, v[last:i])
				last = i + 1
			}
		}
	}
	return append(out, v[last:])
}

// CSS is one stylesheet with a variable where each colour stood.
func (t *Sheet) CSS(src string) string {
	var out strings.Builder
	t.Learn(src)
	t.grounds(src)
	i, n := 0, len(src)
	// scan reads to one of stop, outside strings, comments and brackets
	scan := func(stop string) string {
		j, depth := i, 0
		for ; j < n; j++ {
			c := src[j]
			if c == '/' && j+1 < n && src[j+1] == '*' {
				e := strings.Index(src[j+2:], "*/")
				if e < 0 {
					j = n
					break
				}
				j += e + 3
				continue
			}
			if c == '"' || c == '\'' {
				e := strings.IndexByte(src[j+1:], c)
				if e < 0 {
					j = n
					break
				}
				j += e + 1
				continue
			}
			if c == '(' {
				depth++
			} else if c == ')' {
				depth--
			} else if depth == 0 && strings.IndexByte(stop, c) >= 0 {
				break
			}
		}
		if j > n {
			j = n
		}
		text := src[i:j]
		i = j
		return text
	}
	rules(t, src, &i, n, scan, &out, true)
	return out.String()
}

// colour is one colour of a declaration, as its variable.
func (t *Sheet) colour(tok, kd, sel, prop, value string) string {
	lit := tok
	if m := varRefRE.FindStringSubmatch(tok); m != nil {
		v, known := t.root[m[1]]
		if !known {
			return tok
		}
		lit = v
	}
	if _, _, _, _, ok := rgba(lit); !ok {
		return tok
	}
	nm := name(lit)
	key := kd + "-" + nm
	if w := t.where(sel, kd, nm, value); w != "" {
		key += "-" + w
	}
	if _, ok := night[key]; !ok {
		if _, seen := t.Lost[key]; !seen {
			t.Lost[key] = strings.Join(strings.Fields(sel), " ") + " { " + prop + " }"
		}
	}
	if _, ok := t.day[key]; !ok {
		t.day[key] = lit
	}
	t.Tokens = append(t.Tokens, tok)
	return "var(--" + key + ")"
}

// picture is a picture drawn inside the sheet, as a variable of its own
// when it has a night: an SVG in greys or in black, or a pattern that
// tiles a ground (the desktop's, a corkboard's); "" when the picture is
// the same by day and by night.
func (t *Sheet) picture(u, sel string) string {
	nightOf := ""
	switch {
	case keepPictureRE.MatchString(sel):
	case strings.Contains(u, "data:image/svg+xml") && (svgInkRE.MatchString(u) || svgHexRE.MatchString(u)):
		nightOf = svgInkRE.ReplaceAllString(u, "fill=${1}%23"+strings.TrimPrefix(night["t-262626"], "#")+"${2}")
		// the open tab's white face is the page it opens onto, not a
		// bevel's lit line: it takes the white ground's night
		if tabRE.MatchString(sel) {
			nightOf = faceRE.ReplaceAllString(nightOf, "fill=${1}%23"+strings.TrimPrefix(night["b-fff"], "#")+"${2}")
		}
		box := boxRE.MatchString(sel)
		nightOf = svgHexRE.ReplaceAllStringFunc(nightOf, func(m string) string {
			h := strings.ToLower(m[3:])
			// a scroll box's ridges are of its ramp
			if box {
				if v, ok := boxNight[name("#"+h)]; ok {
					return "%23" + v
				}
			}
			if v, ok := svgNight[h]; ok {
				return "%23" + v
			}
			// #bbbbbb is #bbb
			if len(h) == 6 && h[0] == h[1] && h[2] == h[3] && h[4] == h[5] {
				if v, ok := svgNight[string([]byte{h[0], h[2], h[4]})]; ok {
					return "%23" + v
				}
			}
			return m
		})
	case (strings.HasPrefix(strings.TrimSpace(sel), "body") || t.rule.tile) && pngRE.MatchString(u):
		if d := dim(pngRE.FindStringSubmatch(u)[2]); d != "" {
			nightOf = "url(data:image/png;base64," + d + ")"
		}
	}
	if nightOf == "" || nightOf == u {
		return ""
	}
	// named for the picture itself: a page's sheet and a sheet it links
	// each define their variables on the root, and a number counted up
	// in each would make one sheet's tab another's arrow
	sum := sha256.Sum256([]byte(u))
	key := "i-" + hex.EncodeToString(sum[:4])
	t.day[key], t.nights[key] = u, nightOf
	return key
}

// dim is a ground's pattern by night: the same picture at a third of
// its light, a little bluer.
func dim(b64 string) string {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return ""
	}
	if d := Dim(raw); d != nil {
		return base64.StdEncoding.EncodeToString(d)
	}
	return ""
}

// Dim is a PNG that tiles a ground, as the night draws it: the desk's
// pattern the reader chose in Appearance gets the night its own pattern
// has. Nil if raw is not a PNG.
func Dim(raw []byte) []byte {
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	r := src.Bounds()
	dst := image.NewNRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			dst.SetNRGBA(x, y, color.NRGBA{uint8(float64(c.R) * 0.36), uint8(float64(c.G) * 0.36), uint8(math.Min(255, float64(c.B)*0.36*1.12)), c.A})
		}
	}
	var buf bytes.Buffer
	if png.Encode(&buf, dst) != nil {
		return nil
	}
	return buf.Bytes()
}

// Decl is one "property: value" with a variable where each colour
// stood; sel is the rule's selector, or "" for a style attribute.
func (t *Sheet) Decl(text, sel string) string {
	// a comment before the property is not its name, and a colon in the
	// comment is not the declaration's
	at := 0
	for {
		rest := strings.TrimLeft(text[at:], " \t\r\n")
		if !strings.HasPrefix(rest, "/*") {
			break
		}
		e := strings.Index(rest, "*/")
		if e < 0 {
			return text
		}
		at = len(text) - len(rest) + e + 2
	}
	c := strings.IndexByte(text[at:], ':')
	if c < 0 {
		return text
	}
	c += at
	prop := strings.ToLower(strings.TrimSpace(text[at:c]))
	if strings.HasPrefix(prop, "--") {
		return text
	}
	kd, value := kind(prop), text[c+1:]
	if kd == "" {
		if !strings.Contains(prop, "transition") && !strings.Contains(prop, "animation") && !strings.Contains(prop, "filter") && t.hasColour(pictureRE.ReplaceAllString(value, "")) {
			t.Strange = append(t.Strange, strings.Join(strings.Fields(sel), " ")+" { "+prop+" }")
		}
		return text
	}
	piece := func(s, k string) string {
		var b strings.Builder
		last := 0
		for _, m := range colourRE.FindAllStringIndex(s, -1) {
			tok := s[m[0]:m[1]]
			b.WriteString(s[last:m[0]])
			last = m[1]
			// a colour word is a word of its own: --gray is a name, and
			// so is gray-box
			if c := tok[0]; c != '#' && !strings.HasPrefix(tok, "rgb") && !strings.HasPrefix(tok, "var(") &&
				((m[0] > 0 && isNameByte(s[m[0]-1])) || (m[1] < len(s) && isNameByte(s[m[1]]))) {
				b.WriteString(tok)
				continue
			}
			b.WriteString(t.colour(tok, k, sel, prop, value))
		}
		b.WriteString(s[last:])
		return b.String()
	}
	var res strings.Builder
	k := 0
	for k < len(value) {
		m := pictureRE.FindStringIndex(value[k:])
		if m == nil {
			break
		}
		a, b := k+m[0], k+m[1]
		res.WriteString(piece(value[k:a], kd))
		if strings.HasPrefix(value[a:b], "url(") {
			u := value[a:b]
			if key := t.picture(u, sel); key != "" {
				t.Tokens = append(t.Tokens, u)
				res.WriteString("var(--" + key + ")")
			} else {
				res.WriteString(u)
			}
			k = b
			continue
		}
		d, j := 1, b
		for ; j < len(value) && d > 0; j++ {
			if value[j] == '(' {
				d++
			} else if value[j] == ')' {
				d--
			}
		}
		res.WriteString(value[a:b])
		res.WriteString(piece(value[b:j], "g"))
		k = j
	}
	res.WriteString(piece(value[k:], kd))
	return text[:c+1] + res.String()
}

// hasColour reports a colour written as a number, or a variable the
// sheet knows as a colour: not a colour word, which a font's name may
// hold, and not a variable that is a length or a face.
func (t *Sheet) hasColour(value string) bool {
	for _, tok := range colourRE.FindAllString(value, -1) {
		if tok[0] == '#' || strings.HasPrefix(tok, "rgb") {
			return true
		}
		if m := varRefRE.FindStringSubmatch(tok); m != nil {
			if _, known := t.root[m[1]]; known {
				return true
			}
		}
	}
	return false
}

func isNameByte(c byte) bool {
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func rules(t *Sheet, src string, i *int, n int, scan func(string) string, out *strings.Builder, top bool) {
	for {
		pre := scan("{};")
		if *i >= n {
			out.WriteString(pre)
			return
		}
		c := src[*i]
		*i++
		if c == '}' {
			out.WriteString(pre + "}")
			if !top {
				return
			}
			continue
		}
		if c == ';' {
			out.WriteString(pre + ";")
			continue
		}
		head := strings.TrimSpace(pre)
		if k := strings.LastIndex(head, "*/"); k >= 0 {
			head = strings.TrimSpace(head[k+2:])
		}
		if nestRE.MatchString(head) {
			out.WriteString(pre + "{")
			rules(t, src, i, n, scan, out, false)
			continue
		}
		if strings.HasPrefix(head, "@") { // @keyframes, @font-face: as they are
			d, j := 1, *i
			for ; j < n && d > 0; j++ {
				if src[j] == '{' {
					d++
				} else if src[j] == '}' {
					d--
				}
			}
			out.WriteString(pre + "{" + src[*i:j])
			*i = j
			continue
		}
		out.WriteString(pre + "{")
		// :root holds the page's own variables, which rules read by name
		skip := head == ":root"
		// the rule's declarations are read first, all of them: what one
		// colour is for may be said by the declaration beside it
		var body []string
		var ends []byte
		eof := false
		for {
			body = append(body, scan(";}"))
			if *i >= n {
				eof = true
				break
			}
			e := src[*i]
			*i++
			ends = append(ends, e)
			if e == '}' {
				break
			}
		}
		t.rule = t.context(body)
		for k, d := range body {
			if skip {
				out.WriteString(d)
			} else {
				out.WriteString(t.Decl(d, head))
			}
			if k < len(ends) {
				out.WriteByte(ends[k])
			}
		}
		t.rule = ruleCtx{}
		if eof {
			return
		}
	}
}

// Night is a variable's value on a dark page: the picture's own, the
// table's, or, for a colour the table has never met, one worked out
// from the colour and its job.
func (t *Sheet) Night(key string) string {
	if v, ok := t.nights[key]; ok {
		return v
	}
	if v, ok := night[key]; ok {
		return v
	}
	// the colour in its job, with nothing said of where it stands
	parts := strings.SplitN(key, "-", 2)
	if v, ok := night[parts[0]+"-"+name(t.day[key])]; ok {
		return v
	}
	return auto(parts[0], t.day[key])
}

// growCSS gives the grow box its night wherever the block was copied:
// the box is an inline SVG with fills of its own, in the markup of the
// desk and of every app that took the block, known by the path of its
// two black lines. A page gets the rule and the four greys it names
// (Page); a stylesheet by itself has no markup to dress.
var growDay = map[string]string{"f-ccc-grow": "#ccc", "f-fff-grow": "#fff", "f-777-grow": "#777", "f-aaa-grow": "#aaa"}

const growCSS = `svg:has(> path[d^="M0 0h15v1H0zM0 1h1v14H0z"]) > [fill="#ccc"] { fill: var(--f-ccc-grow); } ` +
	`svg:has(> path[d^="M0 0h15v1H0zM0 1h1v14H0z"]) > [fill="#fff"] { fill: var(--f-fff-grow); } ` +
	`svg:has(> path[d^="M0 0h15v1H0zM0 1h1v14H0z"]) > [fill="#777"] { fill: var(--f-777-grow); } ` +
	`svg:has(> path[d^="M0 0h15v1H0zM0 1h1v14H0z"]) > [fill="#aaa"] { fill: var(--f-aaa-grow); }` + "\n"

// inkCSS gives a glyph drawn in ink its night wherever it is written
// in the markup or built by a script: an inline SVG whose every fill and
// stroke is ink (#262626 or black) is a glyph, not a picture, and
// follows the text. A picture has a second colour and keeps the day. The
// rules weigh nothing (:where), so any rule of the page's own wins, and
// they only say again the colour the attribute said: the day is the
// same.
var inkDay = map[string]string{"f-262626": "#262626", "f-000": "#000"}

var inkCSS = func() string {
	inks := []string{"#262626", "#000", "#000000", "black"}
	not := func(attr string) string {
		var b strings.Builder
		b.WriteString("[" + attr + "]:not(")
		for _, c := range append(inks, "none", "currentColor") {
			b.WriteString("[" + attr + `="` + c + `"],`)
		}
		return strings.TrimSuffix(b.String(), ",") + ")"
	}
	glyph := "svg:not(:has(" + not("fill") + "," + not("stroke") + "))"
	var b strings.Builder
	for _, attr := range []string{"fill", "stroke"} {
		for i, key := range []string{"f-262626", "f-000"} {
			set := inks[:1]
			if i == 1 {
				set = inks[1:]
			}
			var in, self []string
			for _, c := range set {
				in = append(in, "["+attr+`="`+c+`"]`)
				self = append(self, glyph+"["+attr+`="`+c+`"]`)
			}
			b.WriteString(":where(" + glyph + ") :where(" + strings.Join(in, ",") + "), :where(" + strings.Join(self, ",") + ") { " + attr + ": var(--" + key + "); } ")
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}()

// Keys is the sheet's variables, sorted.
func (t *Sheet) Keys() []string {
	keys := make([]string, 0, len(t.day))
	for k := range t.day {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Vars is the head of a page's sheets: every variable by day, and by
// night twice — for a dark system unless the reader chose Light, and
// for a reader who chose Dark.
func (t *Sheet) Vars() string {
	var day, dark strings.Builder
	for _, k := range t.Keys() {
		day.WriteString(" --" + k + ": " + t.day[k] + ";")
		dark.WriteString(" --" + k + ": " + t.Night(k) + ";")
	}
	return ":root { color-scheme: light;" + day.String() + " }\n" +
		"@media (prefers-color-scheme: dark) { :root:not([data-scheme=\"light\"]) { color-scheme: dark;" + dark.String() + " } }\n" +
		":root[data-scheme=\"dark\"] { color-scheme: dark;" + dark.String() + " }\n"
}
