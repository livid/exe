package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"exe/internal/config"
	"exe/internal/darkroom"
)

func tagsServer(t *testing.T, ollama string) *Server {
	t.Helper()
	cfg := &config.Config{}
	cfg.Ollama.BaseURL = ollama
	s := New(cfg, nil, nil, "", t.TempDir())
	os.MkdirAll(filepath.Join(s.workspaceDir(), "Pictures"), 0o755)
	return s
}

func getTags(t *testing.T, s *Server) (map[string]pictureTags, tagStatus) {
	t.Helper()
	r := httptest.NewRequest("GET", "/v1/darkroom/tags", nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	var out struct {
		Pictures map[string]pictureTags `json:"pictures"`
		Tagging  tagStatus              `json:"tagging"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return out.Pictures, out.Tagging
}

// TestDarkroomTagsFollowAPicture: a person's tags stay with the picture's
// bytes, moved by any means; a picture takes three at most; a video none.
func TestDarkroomTagsFollowAPicture(t *testing.T) {
	s := tagsServer(t, "")
	ws := s.workspaceDir()
	os.WriteFile(filepath.Join(ws, "Pictures", "kite.png"), []byte("pretend png"), 0o644)
	os.WriteFile(filepath.Join(ws, "clip.mp4"), []byte("pretend mp4"), 0o644)
	if code, m := call(t, s, "PUT", "/v1/darkroom/tags/Pictures/kite.png", `{"tags":[" Kite ","Sky","kite"]}`); code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	pics, st := getTags(t, s)
	if got := pics["Pictures/kite.png"]; strings.Join(got.Tags, ",") != "kite,sky" || got.By != "you" {
		t.Fatalf("%+v", pics)
	}
	if st.State != "off" || st.On {
		t.Errorf("tagging is off until turned on: %+v", st)
	}
	os.Rename(filepath.Join(ws, "Pictures", "kite.png"), filepath.Join(ws, "moved.png"))
	if pics, _ = getTags(t, s); strings.Join(pics["moved.png"].Tags, ",") != "kite,sky" {
		t.Errorf("after a move: %+v", pics)
	}
	if code, _ := call(t, s, "PUT", "/v1/darkroom/tags/moved.png", `{"tags":["a","b","c","d"]}`); code != 400 {
		t.Errorf("four tags: %d", code)
	}
	if code, _ := call(t, s, "PUT", "/v1/darkroom/tags/clip.mp4", `{"tags":["a"]}`); code != 400 {
		t.Errorf("a video: %d", code)
	}
	b, _ := os.ReadFile(filepath.Join(s.appDataDir("darkroom"), "tags.json"))
	if !strings.Contains(string(b), `"by": "you"`) || strings.Count(string(b), `"id"`) != 1 {
		t.Errorf("tags.json: %s", b)
	}
}

// TestDarkroomTagger runs the tagger against a stand-in Ollama: it tags
// what has no record, offers the tags it has seen, leaves a person's alone,
// and waits after an error.
func TestDarkroomTagger(t *testing.T) {
	var mu sync.Mutex
	var prompts []string
	fail := false
	answers := []string{`{"tags":["Bird","photo"]}`, `{"tags":["chart"]}`}
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string   `json:"content"`
				Images  []string `json:"images"`
			} `json:"messages"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &body)
		mu.Lock()
		defer mu.Unlock()
		if fail {
			http.Error(w, `{"error":"model is busy"}`, http.StatusServiceUnavailable)
			return
		}
		if body.Model != "kimi-k3.1-pro:cloud" || len(body.Messages) != 1 || len(body.Messages[0].Images) != 1 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		prompts = append(prompts, body.Messages[0].Content)
		a := answers[0]
		answers = answers[1:]
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": a}})
	}))
	defer ollama.Close()
	s := tagsServer(t, ollama.URL)
	ws := s.workspaceDir()
	s.tagging().tagImage = func(ctx context.Context, abs string) ([]byte, error) { return os.ReadFile(abs) }
	os.WriteFile(filepath.Join(ws, "Pictures", "a.png"), []byte("picture a"), 0o644)
	os.WriteFile(filepath.Join(ws, "Pictures", "b.png"), []byte("picture b"), 0o644)
	os.WriteFile(filepath.Join(ws, "Pictures", "mine.png"), []byte("picture mine"), 0o644)
	call(t, s, "PUT", "/v1/darkroom/tags/Pictures/mine.png", `{"tags":[]}`)

	s.tagPass() // off: nothing asked
	if len(prompts) != 0 {
		t.Fatal("asked while off")
	}
	if code, m := call(t, s, "POST", "/v1/darkroom/tagging", `{"on":true}`); code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	s.tagPass()
	pics, st := getTags(t, s)
	if len(prompts) != 2 {
		t.Fatalf("asked %d times, want 2 (mine.png is a person's)", len(prompts))
	}
	if !strings.Contains(prompts[1], "already uses") || !strings.Contains(prompts[1], "bird") {
		t.Errorf("the second ask did not offer the first's tags: %q", prompts[1])
	}
	got := map[string]string{}
	for p, v := range pics {
		got[p] = v.By + ":" + strings.Join(v.Tags, ",")
	}
	if len(got) != 3 || got["Pictures/mine.png"] != "you:" || !strings.HasPrefix(got["Pictures/a.png"]+got["Pictures/b.png"], "model:") {
		t.Errorf("%v", got)
	}
	if st.State != "idle" || st.Label != "Kimi K3.1 Pro" {
		t.Errorf("%+v", st)
	}
	// an error stops the pass and waits
	os.WriteFile(filepath.Join(ws, "c.png"), []byte("picture c"), 0o644)
	mu.Lock()
	fail = true
	mu.Unlock()
	s.tagPass()
	if _, st = getTags(t, s); st.State != "waiting" || !strings.Contains(st.Error, "busy") || st.Retry.IsZero() || st.Left != 1 {
		t.Errorf("after an error: %+v", st)
	}
	n := len(prompts)
	s.tagPass()
	if len(prompts) != n {
		t.Error("asked again before the wait was over")
	}
	// turning it off and on again tries at once
	call(t, s, "POST", "/v1/darkroom/tagging", `{"on":false}`)
	if _, st = getTags(t, s); st.State != "off" {
		t.Errorf("off: %+v", st)
	}
}

func TestNormalizeTags(t *testing.T) {
	got := darkroom.NormalizeTags([]string{" Bird ", "bird", "", "Grammar   Checker", `"photo".`, "x,y", "extra"})
	if strings.Join(got, "|") != "bird|grammar checker|photo" {
		t.Errorf("%q", got)
	}
}
