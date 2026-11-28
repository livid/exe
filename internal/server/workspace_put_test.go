package server

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"exe/internal/peer"
)

func TestWorkspaceCapIsWhatSyncCarries(t *testing.T) {
	// a Workspace file the API takes and sync would not stays on one node
	if got := (*peer.Engine)(nil).MaxFile(); got != workspaceMax {
		t.Fatalf("sync carries %d bytes a file, the Workspace takes %d", got, workspaceMax)
	}
}

func TestWorkspaceTakesMoreThanAppData(t *testing.T) {
	n := newTestNode(t)
	n.installBundle(t, "Paint")
	put := func(path string, size int64, length int64) (int, string) {
		r := httptest.NewRequest("PUT", path, io.LimitReader(zeros{}, size))
		r.ContentLength = length
		w := httptest.NewRecorder()
		n.srv.Handler().ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	over := int64(fileMax + 1) // over what app data takes
	if code, body := put("/v1/workspace/big.bin", over, over); code != 200 {
		t.Fatalf("a Workspace file over 100 MB: %d %s", code, body)
	}
	if fi, err := os.Stat(filepath.Join(n.srv.workspaceDir(), "big.bin")); err != nil || fi.Size() != over {
		t.Fatalf("big.bin landed with %v, %v", fi, err)
	}
	if code, body := put("/v1/apps/Paint/data/big.bin", over, over); code != 413 || !strings.Contains(body, "100 MB") {
		t.Fatalf("an app-data file over 100 MB: %d %s", code, body)
	}
	if code, body := put("/v1/workspace/huge.bin", 16, workspaceMax+1); code != 413 || !strings.Contains(body, "1 GB") {
		t.Fatalf("a Workspace file said to be over 1 GB: %d %s", code, body)
	}
	if code, body := put("/v1/workspace/unsaid.bin", over, -1); code != 200 {
		t.Fatalf("a body of no stated length: %d %s", code, body)
	}
	ents, _ := os.ReadDir(n.srv.workspaceDir())
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".put-") {
			t.Fatalf("a staged body was left behind: %s", e.Name())
		}
	}
}

func TestWorkspaceUploadHoldsNoLockWhileItArrives(t *testing.T) {
	// The file lock holds every app's saves and every sync apply. An upload
	// takes it only to rename its file into place and version it.
	n := newTestNode(t)
	pr, pw := io.Pipe()
	done := make(chan *httptest.ResponseRecorder)
	go func() {
		w := httptest.NewRecorder()
		n.srv.Handler().ServeHTTP(w, httptest.NewRequest("PUT", "/v1/workspace/slow.bin", pr))
		done <- w
	}()
	pw.Write([]byte("first half, "))

	locked := make(chan struct{})
	go n.eng.LockFiles(func() { close(locked) })
	select {
	case <-locked:
	case <-time.After(2 * time.Second):
		t.Fatal("the file lock is held while an upload's body arrives")
	}
	pw.Write([]byte("second half"))
	pw.Close()
	if w := <-done; w.Code != 200 {
		t.Fatalf("the upload: %d %s", w.Code, w.Body.String())
	}
	if b, _ := os.ReadFile(filepath.Join(n.srv.workspaceDir(), "slow.bin")); string(b) != "first half, second half" {
		t.Fatalf("slow.bin holds %q", b)
	}
}

func TestWorkspacePutIsConditionalOnTheRevisionRead(t *testing.T) {
	// Two windows read one file, each merges its change and writes. Without
	// a condition the second write took the first one's change away; with
	// If-Match the second is refused (412), and it reads again and merges.
	n := newTestNode(t)
	do := func(method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		n.srv.Handler().ServeHTTP(w, r)
		return w
	}
	const f = "/v1/workspace/Tech%20Trees/World.json"
	if w := do("PUT", f, "base", map[string]string{"If-None-Match": "*"}); w.Code != 200 || w.Header().Get("ETag") == "" {
		t.Fatalf("a new file with If-None-Match *: %d %s, tag %q", w.Code, w.Body.String(), w.Header().Get("ETag"))
	}
	if w := do("PUT", f, "again", map[string]string{"If-None-Match": "*"}); w.Code != 412 {
		t.Fatalf("If-None-Match * over a file that is there: %d %s", w.Code, w.Body.String())
	}
	read := do("GET", f, "", nil)
	tag := read.Header().Get("ETag")
	if read.Code != 200 || read.Body.String() != "base" || tag == "" {
		t.Fatalf("the read: %d %q, tag %q", read.Code, read.Body.String(), tag)
	}
	// both windows read tag; the first write goes in
	first := do("PUT", f, "base + Masonry", map[string]string{"If-Match": tag})
	if first.Code != 200 {
		t.Fatalf("the first conditional write: %d %s", first.Code, first.Body.String())
	}
	newTag := first.Header().Get("ETag")
	if newTag == "" || newTag == tag {
		t.Fatalf("the write's tag %q, the read's %q", newTag, tag)
	}
	// the second, on the same read, is refused and the file keeps the first
	second := do("PUT", f, "base + Construction", map[string]string{"If-Match": tag})
	if second.Code != 412 || second.Header().Get("ETag") != newTag {
		t.Fatalf("a write on an old read: %d %s, tag %q (now %q)", second.Code, second.Body.String(), second.Header().Get("ETag"), newTag)
	}
	if b, _ := os.ReadFile(filepath.Join(n.srv.workspaceDir(), "Tech Trees", "World.json")); string(b) != "base + Masonry" {
		t.Fatalf("the refused write changed the file: %q", b)
	}
	// it reads again and writes over what it read
	if w := do("PUT", f, "base + Masonry + Construction", map[string]string{"If-Match": newTag}); w.Code != 200 {
		t.Fatalf("the write after a new read: %d %s", w.Code, w.Body.String())
	}
	// a file that is gone matches no tag
	do("DELETE", f, "", nil)
	if w := do("PUT", f, "back", map[string]string{"If-Match": newTag}); w.Code != 412 {
		t.Fatalf("If-Match on a deleted file: %d %s", w.Code, w.Body.String())
	}
	// a write with no condition writes as before
	if w := do("PUT", f, "plain", nil); w.Code != 200 {
		t.Fatalf("an unconditional write: %d %s", w.Code, w.Body.String())
	}
	ents, _ := os.ReadDir(filepath.Join(n.srv.workspaceDir(), "Tech Trees"))
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".put-") {
			t.Fatalf("a refused write left its staged body: %s", e.Name())
		}
	}
}
