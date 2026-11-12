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

// root is the chrome's own handful of variables (the desk's :root, and
// popup.css's fallbacks), read here as the colours they are: a rule that
// says var(--g400) gets the night of #ccc in the job it does there.
var root = map[string]string{"black": "#262626", "g200": "#eee", "g300": "#ddd", "g400": "#ccc", "g500": "#bbb",
	"g600": "#999", "g700": "#808080", "g800": "#666", "hl": "#333399", "lav": "#ccf"}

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
	goldRE     = regexp.MustCompile(`\.(bell|spark|sgl)\b`)
	svgHexRE   = regexp.MustCompile(`%23([0-9a-fA-F]{3,6})\b`)
	svgInkRE   = regexp.MustCompile(`fill=(["'])black(["'])`)
	pngRE      = regexp.MustCompile(`^url\(["']?(data:image/png;base64,([A-Za-z0-9+/=]+))["']?\)$`)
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

// where is what a rule's selector says about where its colour stands,
// as the end of the variable's name; "" for nowhere particular.
func where(sel, kd, nm, value string) string {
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
	// a menu's etched line: shadow over light
	if kd == "l" && etchRE.MatchString(s) && (nm == "999" || nm == "fff") {
		return "etch"
	}
	// a button held down, a segment chosen: its bevel is lit from below
	held := heldRE.MatchString(s) && !strings.Contains(s, ":disabled:active")
	if held && (kd == "s" || kd == "f" || (kd == "b" && (nm == "666" || nm == "888" || nm == "262626"))) {
		return "p"
	}
	return ""
}

// CSS is one stylesheet with a variable where each colour stood.
func (t *Sheet) CSS(src string) string {
	var out strings.Builder
	t.Learn(src)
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
	if w := where(sel, kd, nm, value); w != "" {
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
// when it has a night: an SVG in greys or in black, or the desktop's
// tile; "" when the picture is the same by day and by night.
func (t *Sheet) picture(u, sel string) string {
	nightOf := ""
	switch {
	case keepPictureRE.MatchString(sel):
	case strings.Contains(u, "data:image/svg+xml") && (svgInkRE.MatchString(u) || svgHexRE.MatchString(u)):
		nightOf = svgInkRE.ReplaceAllString(u, "fill=${1}%23"+strings.TrimPrefix(night["t-262626"], "#")+"${2}")
		nightOf = svgHexRE.ReplaceAllStringFunc(nightOf, func(m string) string {
			if v, ok := svgNight[strings.ToLower(m[3:])]; ok {
				return "%23" + v
			}
			return m
		})
	case strings.HasPrefix(strings.TrimSpace(sel), "body") && pngRE.MatchString(u):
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

// dim is the desktop's tile by night: the same picture at a third of
// its light, a little bluer.
func dim(b64 string) string {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return ""
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return ""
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
		return ""
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// Decl is one "property: value" with a variable where each colour
// stood; sel is the rule's selector, or "" for a style attribute.
func (t *Sheet) Decl(text, sel string) string {
	c := strings.IndexByte(text, ':')
	if c < 0 {
		return text
	}
	prop := strings.ToLower(strings.TrimSpace(text[:c]))
	// a comment before the property is not its name
	if k := strings.LastIndex(prop, "*/"); k >= 0 {
		prop = strings.TrimSpace(prop[k+2:])
	}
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
		for {
			d := scan(";}")
			if skip {
				out.WriteString(d)
			} else {
				out.WriteString(t.Decl(d, head))
			}
			if *i >= n {
				return
			}
			e := src[*i]
			*i++
			out.WriteByte(e)
			if e == '}' {
				break
			}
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
