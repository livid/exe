package darkroom

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// A picture carries up to three tags. They are kept in Darkroom's app data
// (darkroom/tags.json, merged record by record by Node Sync: see
// internal/peer/merge.go), each record keyed by the SHA-256 of the
// picture's bytes, so tags follow a picture moved or renamed by any means,
// on any node. A model writes them (by "model"); a person's change makes
// them theirs (by "you"), and the model leaves those alone.

// MaxTags is how many tags a picture carries.
const MaxTags = 3

// TagRecord is one picture's tags.
type TagRecord struct {
	ID      string   `json:"id"`
	Path    string   `json:"path,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	By      string   `json:"by,omitempty"`
	Model   string   `json:"model,omitempty"`
	Created int64    `json:"created"`
	Updated int64    `json:"updated"`
	Deleted int64    `json:"deleted,omitempty"`
}

// TagDoc is darkroom/tags.json.
type TagDoc struct {
	Version int         `json:"version"`
	Items   []TagRecord `json:"items"`
}

// ParseTags reads tags.json; an empty or broken file is an empty document.
func ParseTags(b []byte) *TagDoc {
	var d TagDoc
	if json.Unmarshal(b, &d) != nil || d.Version != 1 {
		d = TagDoc{Version: 1}
	}
	if d.Items == nil {
		d.Items = []TagRecord{}
	}
	return &d
}

// Live is the records that are not tombstones, by id.
func (d *TagDoc) Live() map[string]*TagRecord {
	m := map[string]*TagRecord{}
	for i := range d.Items {
		if d.Items[i].Deleted == 0 {
			m[d.Items[i].ID] = &d.Items[i]
		}
	}
	return m
}

// Put sets a picture's tags, as by says, and reports whether that changed
// the document. A model never writes over a person's tags.
func (d *TagDoc) Put(id, rel string, tags []string, by, model string, now time.Time) bool {
	ms := now.UnixMilli()
	for i := range d.Items {
		r := &d.Items[i]
		if r.ID != id {
			continue
		}
		if by == "model" && r.Deleted == 0 && r.By == "you" {
			return false
		}
		if r.Deleted == 0 && r.By == by && r.Path == rel && strings.Join(r.Tags, "\x00") == strings.Join(tags, "\x00") {
			return false
		}
		r.Path, r.Tags, r.By, r.Model, r.Deleted = rel, tags, by, model, 0
		r.Updated = max(ms, r.Updated+1)
		return true
	}
	d.Items = append(d.Items, TagRecord{ID: id, Path: rel, Tags: tags, By: by, Model: model, Created: ms, Updated: ms})
	return true
}

// NormalizeTags is what a tag may be: lower case, spaces collapsed, at most
// 32 letters, no commas; empty and repeated ones dropped; at most three.
func NormalizeTags(in []string) []string {
	out := []string{}
	for _, t := range in {
		t = strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(t, ",", " ")), " "))
		t = strings.Trim(t, `"'.#`)
		if utf8.RuneCountInString(t) > 32 {
			t = string([]rune(t)[:32])
		}
		if t == "" || contains(out, t) {
			continue
		}
		out = append(out, t)
		if len(out) == MaxTags {
			break
		}
	}
	return out
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// ---- the pictures' hashes ------------------------------------------------------

type hashEntry struct {
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"`
	Sum  string `json:"sum"`
}

type hashes struct {
	mu    sync.Mutex
	file  string
	m     map[string]hashEntry
	dirty bool
}

// Hash is the SHA-256 of the file's bytes, worked out once a size and time
// and kept in ~/.exe/darkroom/hashes.json (this node's; not synced).
func (m *Manager) Hash(abs string) (string, error) {
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	h := m.hashes
	h.mu.Lock()
	if h.m == nil {
		h.m = map[string]hashEntry{}
		if b, err := os.ReadFile(h.file); err == nil {
			json.Unmarshal(b, &h.m)
		}
	}
	e, ok := h.m[abs]
	h.mu.Unlock()
	if ok && e.Size == st.Size() && e.Mod == st.ModTime().UnixNano() {
		return e.Sum, nil
	}
	f, err := os.Open(abs)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	s := hex.EncodeToString(sum.Sum(nil))
	h.mu.Lock()
	h.m[abs] = hashEntry{st.Size(), st.ModTime().UnixNano(), s}
	h.dirty = true
	h.mu.Unlock()
	return s, nil
}

// SaveHashes writes the hashes worked out since the last save, keeping only
// the files keep says are still there.
func (m *Manager) SaveHashes(keep map[string]bool) {
	h := m.hashes
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.m == nil {
		return
	}
	for p := range h.m {
		if keep != nil && !keep[p] {
			delete(h.m, p)
			h.dirty = true
		}
	}
	if !h.dirty {
		return
	}
	b, err := json.Marshal(h.m)
	if err != nil || os.MkdirAll(filepath.Dir(h.file), 0o700) != nil {
		return
	}
	tmp := h.file + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, h.file) == nil {
		h.dirty = false
	}
}

// ---- asking a model ------------------------------------------------------------

// TagPrompt asks for the tags; known is the library's tags, the commonest
// first, for the model to reuse where one fits.
func TagPrompt(known []string) string {
	p := `You tag the pictures in a personal library so they can be grouped and found later.
Give this picture 1 to 3 tags. Each tag is one or two lowercase English words naming what the
picture is or what it shows, the way a person would file it: for example screenshot, map, game,
chart, illustration, painting, photo, bird, city, diagram, logo. Prefer tags that many pictures
would share over one-off details, and put the most useful tag first.`
	if len(known) > 0 {
		p += "\nTags this library already uses (use one of these when it fits): " + strings.Join(known, ", ") + "."
	}
	return p + "\nAnswer with JSON only: {\"tags\": [\"...\"]}"
}

// Tagger is a model behind an Ollama API: the local Ollama (its cloud models
// go through its ollama.com sign-in) or ollama.com itself with a key.
type Tagger struct {
	BaseURL, APIKey, Model string
	Client                 *http.Client
}

// DefaultTagModel is the model that tagged a sample of the Workspace's
// pictures best (2026-11-16: eight vision models on sixteen pictures, hub
// thread 12b786b6): its cloud name on a local Ollama, its own on ollama.com.
func DefaultTagModel(baseURL string) string {
	if strings.Contains(baseURL, "ollama.com") {
		return "kimi-k3.1-pro"
	}
	return "kimi-k3.1-pro:cloud"
}

// ModelLabel is what the window calls a model.
func ModelLabel(model string) string {
	if strings.HasPrefix(model, "kimi-k3.1-pro") {
		return "Kimi K3.1 Pro"
	}
	return strings.TrimSuffix(model, ":cloud")
}

// Tags asks the model for a picture's tags (jpeg is the picture), with the
// highest thinking it takes; a model that refuses that level is asked
// again with thinking on, and one that refuses a JSON shape without it.
func (t *Tagger) Tags(ctx context.Context, jpeg []byte, known []string) ([]string, error) {
	if t.BaseURL == "" {
		return nil, errors.New("no Ollama is set up (Configuration → Chat)")
	}
	schema := map[string]any{"type": "object", "required": []string{"tags"},
		"properties": map[string]any{"tags": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": MaxTags}}}
	msg := map[string]any{"role": "user", "content": TagPrompt(known), "images": []string{base64.StdEncoding.EncodeToString(jpeg)}}
	body := map[string]any{"model": t.Model, "stream": false, "messages": []any{msg}, "format": schema,
		"think": "max", "options": map[string]any{"temperature": 0}}
	var last error
	for try := 0; try < 3; try++ {
		switch try {
		case 1:
			body["think"] = true
		case 2:
			delete(body, "think")
			delete(body, "format")
		}
		content, code, err := t.chat(ctx, body)
		if err == nil {
			tags := parseTagAnswer(content)
			if len(tags) == 0 {
				return nil, fmt.Errorf("%s gave no tags", ModelLabel(t.Model))
			}
			return tags, nil
		}
		last = err
		// only a refusal of the request's shape is worth asking again
		if code != http.StatusBadRequest || ctx.Err() != nil {
			break
		}
	}
	return nil, last
}

func (t *Tagger) chat(ctx context.Context, body map[string]any) (string, int, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(t.BaseURL, "/")+"/api/chat", bytes.NewReader(b))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if t.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+t.APIKey)
	}
	c := t.Client
	if c == nil {
		c = &http.Client{Timeout: 5 * time.Minute}
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(raw, &e)
		return "", resp.StatusCode, fmt.Errorf("%s: %s", ModelLabel(t.Model), or(e.Error, resp.Status))
	}
	var r struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return "", resp.StatusCode, err
	}
	return r.Message.Content, resp.StatusCode, nil
}

// parseTagAnswer reads {"tags": [...]} out of what the model said
func parseTagAnswer(s string) []string {
	if i, j := strings.Index(s, "{"), strings.LastIndex(s, "}"); i >= 0 && j > i {
		s = s[i : j+1]
	}
	var a struct {
		Tags []string `json:"tags"`
	}
	if json.Unmarshal([]byte(s), &a) != nil {
		return nil
	}
	return NormalizeTags(a.Tags)
}

// TagImage is the picture as the model sees it: a JPEG at most 1024 pixels
// on its longer side.
func (m *Manager) TagImage(ctx context.Context, abs string) ([]byte, error) {
	p, err := m.still(ctx, abs, "tag")
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}
