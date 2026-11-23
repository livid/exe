package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
)

// stickyApp is the app whose notes a desk shows as stickies (index.html,
// STICKY_APP), and stickyFile the file that holds them.
const (
	stickyApp  = "Notes"
	stickyFile = "notes.json"
)

// handleStickies answers GET /v1/stickies: the notes put on the desk,
// each with only what a desk shows of it, for the desk to open, place and
// close its stickies. A desk asks at every save of the Notes document, on
// every desk, and the document holds every note, whole: a 300-note one is
// 213 KB, read in full to place none. A note is on the desk when its
// place is an object; a deleted one is not. Its text is its first line
// that holds anything: a sticky's title (its window's label) is that,
// and the sticky's own page reads the note from the document itself.
// No document is no notes; one that will not read is an error, so a
// desk keeps the stickies it has.
func (s *Server) handleStickies(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store") // live state, as app data is (handleAppDataGet)
	type sticky struct {
		ID    json.RawMessage `json:"id"`
		Color json.RawMessage `json:"color,omitempty"`
		Place json.RawMessage `json:"place"`
		Text  string          `json:"text"`
	}
	out := []sticky{}
	root, err := s.appDataRoot(stickyApp)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"notes": out})
		return
	}
	p, err := scopedPath(root, stickyFile)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusOK, map[string]any{"notes": out})
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var doc struct {
		Notes []struct {
			ID      json.RawMessage `json:"id"`
			Color   json.RawMessage `json:"color"`
			Place   json.RawMessage `json:"place"`
			Deleted json.RawMessage `json:"deleted"`
			Text    json.RawMessage `json:"text"`
		} `json:"notes"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		writeErr(w, http.StatusInternalServerError, errors.New(stickyFile+": "+err.Error()))
		return
	}
	for _, n := range doc.Notes {
		if len(n.ID) == 0 || !bytes.HasPrefix(bytes.TrimSpace(n.Place), []byte("{")) || isTruthy(n.Deleted) {
			continue
		}
		var text string
		json.Unmarshal(n.Text, &text) // text that is not a string is no title
		line := ""
		for _, l := range strings.Split(text, "\n") {
			if strings.TrimSpace(l) != "" {
				line = l
				break
			}
		}
		if rs := []rune(line); len(rs) > 200 { // a title, not the note: a desk shows 40
			line = string(rs[:200])
		}
		out = append(out, sticky{ID: n.ID, Color: n.Color, Place: n.Place, Text: line})
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": out})
}

// isTruthy is JavaScript's truth for a JSON value, as the desk tests
// n.deleted: absent, null, false, 0 and "" are false.
func isTruthy(v json.RawMessage) bool {
	switch strings.TrimSpace(string(v)) {
	case "", "null", "false", "0", `""`:
		return false
	}
	return true
}
