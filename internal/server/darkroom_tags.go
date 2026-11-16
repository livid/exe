package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"exe/internal/darkroom"
)

// Darkroom's tags (darkroom/tags.go): up to three a picture, in Darkroom's
// app data, written by a model on the node where tagging is turned on and
// changed by people anywhere; Node Sync merges the file record by record.

const (
	tagsApp  = "darkroom"
	tagsFile = "tags.json"
)

// taggingSettings is this node's: whether its daemon tags the Workspace's
// pictures, and with which model ("" is darkroom.DefaultTagModel). One
// node tags; the others get its tags by Node Sync.
type taggingSettings struct {
	On    bool   `json:"on"`
	Model string `json:"model,omitempty"`
}

type tagStatus struct {
	On     bool      `json:"on"`
	Model  string    `json:"model"`
	Label  string    `json:"label"`
	State  string    `json:"state"` // off, idle, tagging, waiting (after an error)
	Left   int       `json:"left"`
	Error  string    `json:"error,omitempty"`
	Retry  time.Time `json:"retry,omitzero"`
	Ollama bool      `json:"ollama"` // an Ollama is set up to ask
}

type darkroomTagging struct {
	mu       sync.Mutex
	status   tagStatus
	fails    int
	retryAt  time.Time
	bad      map[string]bool // pictures this daemon could not make a JPEG of
	kick     chan struct{}
	started  bool
	tagImage func(ctx context.Context, abs string) ([]byte, error) // tests stand in for ffmpeg
}

func (s *Server) tagging() *darkroomTagging {
	s.darkroom()
	return s.darkroomTag
}

func (s *Server) taggingFile() string {
	return filepath.Join(s.StateDir, "darkroom", "tagging.json")
}

func (s *Server) taggingSettings() taggingSettings {
	var t taggingSettings
	if b, err := os.ReadFile(s.taggingFile()); err == nil {
		json.Unmarshal(b, &t)
	}
	return t
}

func (s *Server) tagModel(set taggingSettings) string {
	if set.Model != "" {
		return set.Model
	}
	return darkroom.DefaultTagModel(s.Config().Ollama.BaseURL)
}

func (s *Server) tagsPath() string { return filepath.Join(s.appDataDir(tagsApp), tagsFile) }

func (s *Server) readTags() *darkroom.TagDoc {
	b, _ := os.ReadFile(s.tagsPath())
	return darkroom.ParseTags(b)
}

// writeTags changes tags.json under the sync engine's lock, as an app's
// own save is: versioned for Node Sync and announced to open windows.
func (s *Server) writeTags(change func(*darkroom.TagDoc) bool, client string) error {
	var werr error
	changed := false
	s.withFileLock(func() {
		b, _ := os.ReadFile(s.tagsPath())
		d := darkroom.ParseTags(b)
		if !change(d) {
			return
		}
		out, err := json.MarshalIndent(d, "", "  ")
		if err != nil {
			werr = err
			return
		}
		if werr = writeFileAtomic(s.tagsPath(), out); werr != nil {
			return
		}
		changed = true
		if s.Peers != nil {
			s.Peers.LocalWrite(tagsApp, tagsFile)
		}
	})
	if changed {
		s.BroadcastAppData(tagsApp, tagsFile, false, client)
	}
	return werr
}

// vocabulary is the library's tags, the commonest first
func vocabulary(d *darkroom.TagDoc) [][2]any {
	n := map[string]int{}
	for _, r := range d.Live() {
		for _, t := range r.Tags {
			n[t]++
		}
	}
	out := make([][2]any, 0, len(n))
	for t, c := range n {
		out = append(out, [2]any{t, c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][1].(int) != out[j][1].(int) {
			return out[i][1].(int) > out[j][1].(int)
		}
		return out[i][0].(string) < out[j][0].(string)
	})
	return out
}

type pictureTags struct {
	Tags  []string `json:"tags"`
	By    string   `json:"by,omitempty"`
	Model string   `json:"model,omitempty"`
}

// GET /v1/darkroom/tags: each picture's tags by its path now, the
// library's tags with their counts, and how tagging stands.
func (s *Server) handleDarkroomTags(w http.ResponseWriter, r *http.Request) {
	m := s.darkroom()
	live := s.readTags().Live()
	pics := map[string]pictureTags{}
	keep := map[string]bool{}
	n := map[string]int{}
	for _, it := range s.darkroomMedia() {
		if it.Kind != darkroom.Picture {
			continue
		}
		abs, err := scopedPath(s.workspaceDir(), it.Path)
		if err != nil {
			continue
		}
		keep[abs] = true
		id, err := m.Hash(abs)
		if err != nil {
			continue
		}
		if rec := live[id]; rec != nil {
			pics[it.Path] = pictureTags{Tags: rec.Tags, By: rec.By, Model: darkroom.ModelLabel(rec.Model)}
			for _, t := range rec.Tags {
				n[t]++
			}
		}
	}
	m.SaveHashes(keep)
	// the counts are of the pictures here; a tag of pictures no longer in
	// the Workspace is gone from the list
	vocab := make([][2]any, 0, len(n))
	for t, c := range n {
		vocab = append(vocab, [2]any{t, c})
	}
	sort.Slice(vocab, func(i, j int) bool { return vocab[i][0].(string) < vocab[j][0].(string) })
	writeJSON(w, http.StatusOK, map[string]any{"pictures": pics, "vocab": vocab, "tagging": s.tagStatus()})
}

// PUT /v1/darkroom/tags/{path...} {tags}: a person's tags for a picture,
// three at most; the model leaves them alone from then on.
func (s *Server) handleDarkroomTagsPut(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	abs, ok := s.darkroomFile(w, rel)
	if !ok {
		return
	}
	if darkroom.KindOf(rel) != darkroom.Picture {
		writeErr(w, http.StatusBadRequest, errors.New("only a picture carries tags"))
		return
	}
	var body struct {
		Tags []string `json:"tags"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad request body"))
		return
	}
	if len(body.Tags) > darkroom.MaxTags {
		writeErr(w, http.StatusBadRequest, errors.New("a picture carries three tags at most"))
		return
	}
	id, err := s.darkroom().Hash(abs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	tags := darkroom.NormalizeTags(body.Tags)
	if err := s.writeTags(func(d *darkroom.TagDoc) bool { return d.Put(id, rel, tags, "you", "", time.Now()) },
		r.Header.Get("X-Exe-Client")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, pictureTags{Tags: tags, By: "you"})
}

// POST /v1/darkroom/tagging {on}: whether this node's daemon tags the
// Workspace's pictures. Each picture goes to the model (on ollama.com for
// a cloud model), so it is off until a person turns it on.
func (s *Server) handleDarkroomTagging(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On *bool `json:"on"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&body); err != nil || body.On == nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad request body"))
		return
	}
	set := s.taggingSettings()
	set.On = *body.On
	b, _ := json.Marshal(set)
	if err := writeFileAtomic(s.taggingFile(), b); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	t := s.tagging()
	// what the window shows at once: the work ahead, before the pass starts
	left := 0
	if set.On {
		left = len(s.tagWork())
	}
	t.mu.Lock()
	t.fails, t.retryAt = 0, time.Time{}
	t.status.State, t.status.Left, t.status.Error, t.status.Retry = "idle", left, "", time.Time{}
	if left > 0 {
		t.status.State = "tagging"
	}
	t.mu.Unlock()
	s.kickTagger()
	writeJSON(w, http.StatusOK, map[string]any{"tagging": s.tagStatus()})
}

func (s *Server) tagStatus() tagStatus {
	set := s.taggingSettings()
	t := s.tagging()
	t.mu.Lock()
	st := t.status
	t.mu.Unlock()
	st.On = set.On
	st.Model = s.tagModel(set)
	st.Label = darkroom.ModelLabel(st.Model)
	st.Ollama = s.Config().Ollama.BaseURL != ""
	if !set.On {
		st.State, st.Error, st.Retry = "off", "", time.Time{}
	} else if st.State == "" || st.State == "off" {
		st.State = "idle"
	}
	return st
}

type tagTodo struct{ rel, abs, id string }

// tagWork is the pictures with no record yet, newest first
func (s *Server) tagWork() []tagTodo {
	t, m := s.tagging(), s.darkroom()
	var work []tagTodo
	live := s.readTags().Live()
	keep := map[string]bool{}
	for _, it := range s.darkroomMedia() {
		if it.Kind != darkroom.Picture {
			continue
		}
		abs, err := scopedPath(s.workspaceDir(), it.Path)
		if err != nil {
			continue
		}
		keep[abs] = true
		id, err := m.Hash(abs)
		if err != nil || live[id] != nil {
			continue
		}
		t.mu.Lock()
		bad := t.bad[id]
		t.mu.Unlock()
		if !bad {
			work = append(work, tagTodo{it.Path, abs, id})
		}
	}
	m.SaveHashes(keep)
	return work
}

func (s *Server) kickTagger() {
	select {
	case s.tagging().kick <- struct{}{}:
	default:
	}
}

// runTagger tags what is not tagged yet, now and then: once a minute, and
// at once when tagging is turned on.
func (s *Server) runTagger() {
	t := s.tagging()
	for {
		select {
		case <-t.kick:
		case <-time.After(time.Minute):
		}
		s.tagPass()
	}
}

// tagPass asks the model for every picture with no record yet, newest
// first, one at a time. An error stops the pass and waits a minute,
// doubling to half an hour while errors repeat.
func (s *Server) tagPass() {
	t := s.tagging()
	set := s.taggingSettings()
	setState := func(state string, left int, err error) {
		t.mu.Lock()
		t.status.State, t.status.Left = state, left
		if err != nil {
			t.status.Error = err.Error()
		} else if state != "waiting" {
			t.status.Error = ""
		}
		t.status.Retry = t.retryAt
		t.mu.Unlock()
	}
	if !set.On {
		setState("off", 0, nil)
		return
	}
	t.mu.Lock()
	wait := time.Now().Before(t.retryAt)
	t.mu.Unlock()
	if wait {
		return
	}
	m := s.darkroom()
	work := s.tagWork()
	if len(work) == 0 {
		setState("idle", 0, nil)
		return
	}
	cfg := s.Config()
	tagger := darkroom.Tagger{BaseURL: cfg.Ollama.BaseURL, APIKey: cfg.Ollama.APIKey, Model: s.tagModel(set)}
	image := t.tagImage
	if image == nil {
		image = m.TagImage
	}
	for i, x := range work {
		if !s.taggingSettings().On {
			setState("off", 0, nil)
			return
		}
		setState("tagging", len(work)-i, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		jpeg, err := image(ctx, x.abs)
		if err != nil {
			cancel()
			// a file ffmpeg cannot read is not the model's fault: skip it
			// for as long as this daemon runs
			log.Printf("darkroom: no picture to tag in %s: %v", x.rel, err)
			t.mu.Lock()
			t.bad[x.id] = true
			t.mu.Unlock()
			continue
		}
		var known []string
		for j, v := range vocabulary(s.readTags()) {
			if j == 40 {
				break
			}
			known = append(known, v[0].(string))
		}
		tags, err := tagger.Tags(ctx, jpeg, known)
		cancel()
		if err != nil {
			t.mu.Lock()
			t.fails++
			t.retryAt = time.Now().Add(min(time.Minute<<(t.fails-1), 30*time.Minute))
			t.mu.Unlock()
			log.Printf("darkroom: tagging %s: %v", x.rel, err)
			setState("waiting", len(work)-i, err)
			return
		}
		t.mu.Lock()
		t.fails, t.retryAt = 0, time.Time{}
		t.mu.Unlock()
		if err := s.writeTags(func(d *darkroom.TagDoc) bool { return d.Put(x.id, x.rel, tags, "model", tagger.Model, time.Now()) }, ""); err != nil {
			log.Printf("darkroom: saving tags: %v", err)
		}
	}
	setState("idle", 0, nil)
}
