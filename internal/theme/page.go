package theme

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"sort"
	"strings"
)

// Script is what a themed page runs in its head, before the first
// paint. Auto is the stylesheet's own doing (a media query), so it needs
// none of this; a reader's choice of Light or Dark is kept in the
// browser (localStorage, exe-scheme), said on the root as data-scheme
// here, and heard by every other page of the desk as it is made: the
// desk and each app in its frame are one origin, so one choice is all of
// theirs. exeScheme() reads the choice and exeScheme(v) makes it;
// exeDark() says whether the page is dark now; the root hears
// "exe-scheme" whenever that may have changed, for a page that paints a
// canvas in colours of its own.
const Script = `(()=>{const r=document.documentElement,K="exe-scheme",q=matchMedia("(prefers-color-scheme: dark)"),k=s=>s==="light"||s==="dark"?s:"auto";let v="auto";try{v=k(localStorage.getItem(K))}catch(e){}const d=()=>v==="dark"||(v==="auto"&&q.matches),p=()=>{if(v==="auto")r.removeAttribute("data-scheme");else r.setAttribute("data-scheme",v);r.dispatchEvent(new CustomEvent("exe-scheme",{detail:{choice:v,dark:d()}}))};window.exeScheme=s=>{if(s===undefined)return v;v=k(s);try{if(v==="auto")localStorage.removeItem(K);else localStorage.setItem(K,v)}catch(e){}p();return v};window.exeDark=d;addEventListener("storage",e=>{if(e.key===K){v=k(e.newValue);p()}});q.addEventListener("change",p);p()})();`

var (
	scriptRE = regexp.MustCompile(`(?is)<script\b.*?</script>`)
	styleRE  = regexp.MustCompile(`(?is)(<style\b[^>]*>)(.*?)(</style>)`)
	attrRE   = regexp.MustCompile(`(?i)(\sstyle=")([^"]*)(")`)
	headRE   = regexp.MustCompile(`(?i)<head\b[^>]*>`)
	htmlRE   = regexp.MustCompile(`(?i)<html\b[^>]*>`)
	ownRE    = regexp.MustCompile(`(?i)prefers-color-scheme|data-exe-scheme=["']own["']`)
	metaRE   = regexp.MustCompile(`(?i)<meta\s+name=["']color-scheme["']`)
)

// Own reports a page that has a night of its own, or wants none: it
// says prefers-color-scheme or color-scheme itself, or carries
// data-exe-scheme="own" on its root. Such a page is left as it is
// written. The color-scheme it says is a meta in its own markup: one
// inside a script is a string the script writes somewhere else (the
// empty document Planet gives a frame with no page in it).
func Own(src []byte) bool {
	return ownRE.Match(src) || metaRE.Match(scriptRE.ReplaceAll(src, nil))
}

// Page is an HTML page with a night: its sheets and its style
// attributes read by one Sheet, and in its head the variables, the
// script that hears the reader's choice, and the word to the browser
// that both schemes are drawn. Scripts are not read: what a script
// writes, it writes in the variables or in colours of its own.
func Page(src []byte) []byte {
	if Own(src) {
		return src
	}
	t := New()
	// what the page's scripts and style attributes say of a variable is
	// theirs to set: such a variable is not read as a colour (Sheet.Learn)
	var said bytes.Buffer
	for _, m := range scriptRE.FindAll(src, -1) {
		said.Write(m)
	}
	for _, m := range attrRE.FindAllSubmatch(src, -1) {
		said.Write(m[2])
	}
	script := said.Bytes()
	t.Skip = func(name string) bool { return bytes.Contains(script, []byte("--"+name)) }
	var out bytes.Buffer
	part := func(seg []byte) {
		seg = styleRE.ReplaceAllFunc(seg, func(m []byte) []byte {
			p := styleRE.FindSubmatch(m)
			return append(append(append([]byte{}, p[1]...), t.CSS(string(p[2]))...), p[3]...)
		})
		seg = attrRE.ReplaceAllFunc(seg, func(m []byte) []byte {
			p := attrRE.FindSubmatch(m)
			// a picture in the attribute keeps its semicolons to itself
			if bytes.Contains(p[2], []byte("url(")) || !colourRE.Match(p[2]) {
				return m
			}
			decls := strings.Split(string(p[2]), ";")
			for i, d := range decls {
				decls[i] = t.Decl(d, "")
			}
			return append(append(append([]byte{}, p[1]...), strings.Join(decls, ";")...), p[3]...)
		})
		out.Write(seg)
	}
	last := 0
	for _, m := range scriptRE.FindAllIndex(src, -1) {
		part(src[last:m[0]])
		out.Write(src[m[0]:m[1]])
		last = m[1]
	}
	part(src[last:])
	page := out.Bytes()
	themed := len(t.Tokens) > 0
	for k, v := range growDay {
		t.Define(k, v)
	}
	for k, v := range inkDay {
		t.Define(k, v)
	}
	head := []byte(`<meta name="color-scheme" content="light dark"><script>` + Script + `</script><style id="exe-scheme">` + "\n" + t.Vars() + growCSS + inkCSS + `</style>`)
	at := headRE.FindIndex(page)
	if at == nil {
		at = htmlRE.FindIndex(page)
	}
	if at == nil {
		// a scrap of markup with no colour of its own is no page to dress
		if !themed {
			return src
		}
		return append(head, page...)
	}
	return append(append(append([]byte{}, page[:at[1]]...), head...), page[at[1]:]...)
}

// Stylesheet is a .css file with a night: the variables it uses,
// defined at its head, and a variable where each colour stood. A page
// that links it needs nothing else for the sheet to follow the scheme.
func Stylesheet(src []byte) []byte {
	if Own(src) {
		return src
	}
	t := New()
	css := t.CSS(string(src))
	return []byte(t.Vars() + css)
}

// Version names the night: the table, the arithmetic, the rules every
// page gets (the grow box's, a glyph's) and the script. A
// page's ETag carries it, so a browser that kept a page asks again when
// the night changes under the same source.
var Version = func() string {
	h := sha256.New()
	keys := make([]string, 0, len(night))
	for k := range night {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		h.Write([]byte(k + "=" + night[k] + "\n"))
	}
	for _, k := range []string{"#000", "#fff", "#ccc", "#ddd", "#bbb", "#999", "#666", "#339", "#c33", "#562c05", "#f4a4a4", "rgba(255,255,255,.9)"} {
		for _, kd := range []string{"t", "b", "l", "s", "f"} {
			h.Write([]byte(auto(kd, k)))
		}
	}
	h.Write([]byte(Script + growCSS + inkCSS + "learn-1 context-1 own-1 box-1"))
	return hex.EncodeToString(h.Sum(nil))[:10]
}()
