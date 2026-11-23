package server

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"

	"exe/internal/theme"
)

// Appearance (docs/platinum.md): every page the desk draws goes out with
// a night. internal/theme reads a page's sheets and puts a variable
// where each colour stands; the desk page gets that once, as the daemon
// starts (uiIndex), and an app's page or stylesheet as it is asked for:
// a system app out of the binary, and an app out of a folder on disk,
// which may be saved again while the daemon runs. What theme made of a
// page is kept by the page's own bytes, so a file is read through once
// and a saved one again.
var themedPages sync.Map // sha256 of the source and its kind -> the themed bytes

func themed(src []byte, css bool) []byte {
	sum := sha256.Sum256(src)
	key := hex.EncodeToString(sum[:]) + map[bool]string{true: ".css", false: ".html"}[css]
	if b, ok := themedPages.Load(key); ok {
		return b.([]byte)
	}
	var out []byte
	if css {
		out = theme.Stylesheet(src)
	} else {
		out = theme.Page(src)
	}
	themedPages.Store(key, out)
	return out
}

// serveThemedApp answers a request for an app's page or stylesheet with
// the themed one, and says whether it did. p is the path inside the
// apps' root, the folder's own name already in it. A folder's address
// is its index.html; index.html by name is left to the file server,
// which sends the browser to the folder.
func serveThemedApp(w http.ResponseWriter, r *http.Request, files fs.FS, p string) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if strings.HasSuffix(p, "/") {
		p += "index.html"
	} else if path.Base(p) == "index.html" {
		return false
	}
	ext := strings.ToLower(path.Ext(p))
	if ext != ".html" && ext != ".css" {
		return false
	}
	src, err := fs.ReadFile(files, strings.TrimPrefix(path.Clean("/"+p), "/"))
	if err != nil {
		return false
	}
	ctype := "text/html; charset=utf-8"
	if ext == ".css" {
		ctype = "text/css; charset=utf-8"
	}
	// tagged by what goes out, the page with its night (serveText)
	serveText(w, r, ctype, "", themed(src, ext == ".css"))
	return true
}

// serveAppText answers a request for an app's script, data or picture in
// text (uiTextTypes) through serveText, and says whether it did. p is as
// for serveThemedApp. A file past appTextMost is left to the file server,
// which reads it in pieces.
func serveAppText(w http.ResponseWriter, r *http.Request, files fs.FS, p string) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	ctype, ok := uiTextTypes[strings.ToLower(path.Ext(p))]
	if !ok {
		return false
	}
	name := strings.TrimPrefix(path.Clean("/"+p), "/")
	if st, err := fs.Stat(files, name); err != nil || !st.Mode().IsRegular() || st.Size() > appTextMost {
		return false
	}
	b, err := fs.ReadFile(files, name)
	if err != nil {
		return false
	}
	serveText(w, r, ctype, "", b)
	return true
}

const appTextMost = 8 << 20
