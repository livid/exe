package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"exe/internal/config"
)

func darkroomServer(t *testing.T) *Server {
	t.Helper()
	return New(&config.Config{}, nil, nil, "", t.TempDir())
}

func call(t *testing.T, s *Server, method, path, body string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// TestDarkroomMedia: the pictures and videos of the Workspace, the Trash
// and other files left out, with the folders that hold them.
func TestDarkroomMedia(t *testing.T) {
	s := darkroomServer(t)
	ws := s.workspaceDir()
	for _, f := range []string{"a.JPG", "Videos/b.mov", "Videos/c.heic", ".Trash/d.png", "notes.txt", "Pictures/.hidden.png"} {
		os.MkdirAll(filepath.Dir(filepath.Join(ws, f)), 0o755)
		os.WriteFile(filepath.Join(ws, f), []byte("x"), 0o644)
	}
	code, m := call(t, s, "GET", "/v1/darkroom/media", "")
	if code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	got := map[string]map[string]any{}
	for _, it := range m["items"].([]any) {
		it := it.(map[string]any)
		got[it["path"].(string)] = it
	}
	if len(got) != 3 || got["a.JPG"]["kind"] != "picture" || got["Videos/b.mov"]["kind"] != "video" {
		t.Fatalf("items: %v", got)
	}
	if got["a.JPG"]["shows"] != true || got["Videos/c.heic"]["shows"] != nil {
		t.Errorf("shows: a.JPG %v, c.heic %v", got["a.JPG"]["shows"], got["Videos/c.heic"]["shows"])
	}
	if f := m["folders"].([]any); len(f) != 2 {
		t.Errorf("folders: %v", f)
	}
}

// TestDarkroomRefusesWhatIsNotMedia: a thumbnail is made of a picture or
// a video in the Workspace, nothing else and nothing outside it.
func TestDarkroomRefusesWhatIsNotMedia(t *testing.T) {
	s := darkroomServer(t)
	os.MkdirAll(s.workspaceDir(), 0o755)
	os.WriteFile(filepath.Join(s.workspaceDir(), "list.m3u8"), []byte("#EXTM3U"), 0o644)
	for path, want := range map[string]int{
		"/v1/darkroom/thumb/list.m3u8":            400,
		"/v1/darkroom/thumb/missing.jpg":          404,
		"/v1/darkroom/info/..%2F..%2Fetc%2Fx.jpg": 400,
	} {
		if code, m := call(t, s, "GET", path, ""); code != want {
			t.Errorf("%s: %d %v, want %d", path, code, m, want)
		}
	}
	if code, m := call(t, s, "POST", "/v1/darkroom/jobs", `{"path":"../x.mp4","preset":"web"}`); code != 400 {
		t.Errorf("a path out of the Workspace: %d %v", code, m)
	}
	if code, m := call(t, s, "POST", "/v1/darkroom/jobs", `{"path":"a.jpg","preset":"web"}`); code != 400 {
		t.Errorf("a picture to compress: %d %v", code, m)
	}
	if code, _ := call(t, s, "DELETE", "/v1/darkroom/jobs/nope", ""); code != 404 {
		t.Errorf("discarding no trial: %d", code)
	}
}

// TestDarkroomKeep runs a trial with a real ffmpeg (DARKROOM_FFMPEG names a
// build's folder) and keeps it twice: the second copy takes the next name.
func TestDarkroomKeep(t *testing.T) {
	build := os.Getenv("DARKROOM_FFMPEG")
	if build == "" {
		t.Skip("DARKROOM_FFMPEG names an ffmpeg build to test with")
	}
	s := darkroomServer(t)
	os.MkdirAll(filepath.Join(s.StateDir, "ffmpeg"), 0o700)
	if err := os.Symlink(build, filepath.Join(s.StateDir, "ffmpeg", "9.0.2-exe.1")); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(s.workspaceDir(), "Videos"), 0o755)
	src := filepath.Join(s.workspaceDir(), "Videos", "kite.mp4")
	if out, err := exec.Command(filepath.Join(build, "bin", "ffmpeg"), "-loglevel", "error", "-f", "lavfi", "-i",
		"testsrc2=size=640x360:rate=30:duration=2", "-c:v", "libx264", src).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	s.RunDarkroom()
	ids := []string{}
	for range 2 {
		code, j := call(t, s, "POST", "/v1/darkroom/jobs", `{"path":"Videos/kite.mp4","preset":"web","options":{"software":true}}`)
		if code != 200 {
			t.Fatalf("%d %v", code, j)
		}
		ids = append(ids, j["id"].(string))
	}
	deadline := time.Now().Add(2 * time.Minute)
	for _, id := range ids {
		for {
			j, _ := s.darkroom().Job(id)
			if j.State == "done" {
				break
			}
			if j.State == "failed" || time.Now().After(deadline) {
				t.Fatalf("%s: %+v", id, j)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	for i, want := range []string{"Videos/kite (Web).mp4", "Videos/kite (Web 2).mp4"} {
		code, m := call(t, s, "POST", "/v1/darkroom/jobs/"+ids[i]+"/keep", "")
		if code != 200 || m["path"] != want {
			t.Fatalf("keep %d: %d %v, want %s", i, code, m, want)
		}
		if _, err := os.Stat(filepath.Join(s.workspaceDir(), filepath.FromSlash(want))); err != nil {
			t.Fatal(err)
		}
	}
	// a kept trial says so, and keeping it again names the same file
	if code, m := call(t, s, "POST", "/v1/darkroom/jobs/"+ids[0]+"/keep", ""); code != 200 || m["path"] != "Videos/kite (Web).mp4" {
		t.Errorf("keep again: %d %v", code, m)
	}
	r := httptest.NewRequest("GET", "/v1/darkroom/jobs/"+ids[0]+"/file", nil)
	r.Header.Set("Range", "bytes=0-99")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusPartialContent || w.Header().Get("Content-Type") != "video/mp4" {
		t.Errorf("the trial's file by range: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if code, _ := call(t, s, "DELETE", "/v1/darkroom/jobs/"+ids[1], ""); code != 200 {
		t.Errorf("discard: %d", code)
	}
	if _, ok := s.darkroom().Job(ids[1]); ok {
		t.Error("a discarded trial stayed")
	}
}
