package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

// serveText answers a GET or HEAD of text the daemon holds whole — the
// desk's page, a shared Platinum block, a vendored script, an app's page,
// the app list — with a tag of its bytes and gzipped to a browser that
// takes it. The browser asks again at each use (no-cache, unless the
// caller said otherwise), and a copy that is current is answered 304: the
// blocks went out in full at every app window's load, about 45 KB each
// time, and the desk's page, 953 KB, packs to 284.
//
// tag is the entity tag without its quotes; empty, it is the bytes' own
// hash. The gzipped copy is another entity, so its tag says -gz.
func serveText(w http.ResponseWriter, r *http.Request, ctype, tag string, body []byte) {
	h := w.Header()
	h.Set("Content-Type", ctype)
	if h.Get("Cache-Control") == "" {
		h.Set("Cache-Control", "no-cache")
	}
	h.Add("Vary", "Accept-Encoding")
	if tag == "" {
		sum := sha256.Sum256(body)
		tag = hex.EncodeToString(sum[:8])
	}
	if len(body) >= gzipLeast && acceptsGzip(r) {
		body, tag = gzipped(tag, body), tag+"-gz"
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("ETag", `"`+tag+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

// gzipLeast: under this, gzip's own header and the work cost more than
// the bytes it saves.
const gzipLeast = 1024

func acceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

// gzipped packs body once per tag: a tag names its bytes. The copies are
// dropped all together past gzipKeep, as a bound: an app's page edited on
// disk is a new tag at each save, while the daemon runs on.
var gzipCache = struct {
	sync.Mutex
	m map[string][]byte
}{m: map[string][]byte{}}

const gzipKeep = 256

func gzipped(tag string, body []byte) []byte {
	c := &gzipCache
	c.Lock()
	z, ok := c.m[tag]
	c.Unlock()
	if ok {
		return z
	}
	var b bytes.Buffer
	gw, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	gw.Write(body)
	gw.Close()
	z = b.Bytes()
	c.Lock()
	if len(c.m) >= gzipKeep {
		c.m = map[string][]byte{}
	}
	c.m[tag] = z
	c.Unlock()
	return z
}
