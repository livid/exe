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

// SkinScript chooses the desk's look (docs/skins.md): Platinum, or the
// CDE skin, whose rules are /platinum/cde.css under data-skin="cde" on the
// root. The choice is per browser (localStorage exe-skin), and ?skin=cde
// or ?skin=platinum on a page's address makes it. Under CDE it also holds
// the palette (exe-cde-palette, one of CDE's twelve, Crimson unless one is
// chosen) and works out each of its eight colour sets' shadows, select tone
// and text colour by the rule the mockup used (hub 61c480e0), as
// --c1…--c8 with t, b, s, f on the root. With CDE the page keeps its day
// colours, the palette being CDE's own appearance: data-scheme is held at
// light and exeDark() says false. --cta is the ground of a text area that
// is not a field (an app's list): set 4, unless set 4's words are another
// colour than the window's (Charcoal's set 4 is dark), then set 5's top
// shadow, so the words a list inherits stay readable. exeSkin() and exeCdePalette() read the
// choice and, given one, make it; exeCdePalettes() lists the palettes. The
// root hears "exe-skin" on a change, every page of the desk hears it.
const SkinScript = `(()=>{const r=document.documentElement,K="exe-skin",KP="exe-cde-palette",ok=s=>s==="cde"?"cde":"platinum",P={Crimson:"B24D7A AEB2C3 718BA5 FFF7E9 68A6A0 8DADC7 D39798 9793B5",Default:"EDA870 999999 8998AA 686F82 C6B2A8 4992A7 B7878D 93ABBF",SoftBlue:"7FA9EB 76A99C 5B85D0 6C6C6C 94D5DF B8CEBC BDBDEB 5D7CB8",Charcoal:"87B4B0 767279 696363 896D6D 828585 636F6D 919191 AF9696",Delphinium:"85C4ED C8C8C8 858CD9 FFFFE6 78B4BE 5586C3 BA9D91 90A0BE",Sand:"EABE93 C7AFAF 8EA2C1 D4D4DA AF8181 BBB5A8 BFBED6 969696",Arizona:"FFAB78 A86B79 DEB394 885770 C37D79 CD786A 646047 84545F",Neptune:"A2E5C6 3F938D 2D4E76 7889A5 637E95 3E708A 3D7D84 616D8E",Olive:"83835A C3C3B9 877987 CEC2B8 CDBDAA E1A897 B5A1B5 9A919A",Cabernet:"D88775 638A7A 456256 4B5E61 B65C71 833B47 794655 495C65",SeaFoam:"AACBDB A7A8A7 7DB7BB 97B0B2 AFBFBA C5AFA4 98AAA5 C8ADA0",GrayScale:"C3C3C3 787777 BDBDBD 949493 BCBCBC 939393 7F7F7F 939393"},tones=h=>{const c=[1,3,5].map(i=>parseInt(h.substr(i,2),16)),br=((c[0]+c[1]+c[2])/3*25+(.3*c[0]+.59*c[1]+.11*c[2])*75)/100/255,mix=(t,f)=>"#"+c.map(v=>Math.round(v+(t-v)*f).toString(16).padStart(2,"0")).join("");let s,b,t;if(br<.2){s=mix(255,.15);b=mix(255,.3);t=mix(255,.5)}else if(br>.93){s=mix(0,.15);b=mix(0,.4);t=mix(0,.2)}else{s=mix(0,.15);b=mix(0,.6-br*.2);t=mix(255,.5+br*.1)}return[h,t,b,s,br>.5?"#000000":"#ffffff"]};let v="platinum",pn="Crimson";try{const q=new URLSearchParams(location.search).get("skin");if(q==="cde"||q==="platinum")localStorage.setItem(K,q);v=ok(localStorage.getItem(K));const p=localStorage.getItem(KP);if(P[p])pn=p}catch(e){}const d0=window.exeDark||(()=>false);window.exeDark=()=>v==="cde"?false:d0();const paint=()=>{const st=r.style,hx=P[pn].split(" "),T=hx.map(h=>tones("#"+h));for(let i=1;i<=8;i++)["","t","b","s","f"].forEach((x,j)=>{if(v==="cde")st.setProperty("--c"+i+x,T[i-1][j]);else st.removeProperty("--c"+i+x)});if(v==="cde")st.setProperty("--cta",T[3][4]===T[4][4]?T[3][0]:T[4][1]);else st.removeProperty("--cta")};const tell=()=>{r.dispatchEvent(new CustomEvent("exe-skin",{detail:{skin:v,palette:pn}}));r.dispatchEvent(new CustomEvent("exe-scheme",{detail:{choice:window.exeScheme?exeScheme():"auto",dark:window.exeDark()}}))};const set=()=>{if(v==="cde"){r.setAttribute("data-skin","cde");r.setAttribute("data-scheme","light")}else{r.removeAttribute("data-skin");if(window.exeScheme){const c=exeScheme();if(c==="auto")r.removeAttribute("data-scheme");else r.setAttribute("data-scheme",c)}}paint()};set();window.exeSkin=s=>{if(s===undefined)return v;v=ok(s);try{localStorage.setItem(K,v)}catch(e){}set();tell();return v};window.exeCdePalette=n=>{if(n!==undefined&&P[n]){pn=n;try{localStorage.setItem(KP,n)}catch(e){}paint();tell()}return pn};window.exeCdePalettes=()=>Object.keys(P).map(n=>({name:n,colours:P[n].split(" ").map(h=>"#"+h)}));addEventListener("storage",e=>{if(e.key===K){v=ok(e.newValue);set();tell()}else if(e.key===KP&&P[e.newValue]){pn=e.newValue;paint();tell()}});r.addEventListener("exe-scheme",()=>{if(v==="cde"&&r.getAttribute("data-scheme")!=="light")r.setAttribute("data-scheme","light")})})();`

// skinLink is the CDE skin's sheet, put last in a page's head so that its
// rules come after the page's own.
const skinLink = `<link rel="stylesheet" href="/platinum/cde.css">`

var (
	headEndRE = regexp.MustCompile(`(?i)</head>`)
	scriptRE  = regexp.MustCompile(`(?is)<script\b.*?</script>`)
	styleRE   = regexp.MustCompile(`(?is)(<style\b[^>]*>)(.*?)(</style>)`)
	attrRE    = regexp.MustCompile(`(?i)(\sstyle=")([^"]*)(")`)
	headRE    = regexp.MustCompile(`(?i)<head\b[^>]*>`)
	htmlRE    = regexp.MustCompile(`(?i)<html\b[^>]*>`)
	ownRE     = regexp.MustCompile(`(?i)prefers-color-scheme|data-exe-scheme=["']own["']`)
	metaRE    = regexp.MustCompile(`(?i)<meta\s+name=["']color-scheme["']`)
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
	head := []byte(`<meta name="color-scheme" content="light dark"><script>` + Script + `</script><style id="exe-scheme">` + "\n" + t.Vars() + growCSS + inkCSS + `</style><script>` + SkinScript + `</script>`)
	if end := headEndRE.FindIndex(page); end != nil {
		page = append(append(append([]byte{}, page[:end[0]]...), skinLink...), page[end[0]:]...)
	} else {
		head = append(head, skinLink...)
	}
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
	h.Write([]byte(Script + SkinScript + skinLink + growCSS + inkCSS + "learn-1 context-1 own-1 box-1"))
	return hex.EncodeToString(h.Sum(nil))[:10]
}()
