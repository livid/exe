package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"exe/internal/config"
)

// TestStickies: /v1/stickies is the notes on the desk, each with its id,
// colour, place and first line, and nothing of the others; no document is
// no notes, and a document that will not read is an error.
func TestStickies(t *testing.T) {
	apps, state := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(apps, "Notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(apps, "Notes", "app.json"), []byte(`{"title": "Notes"}`), 0o644)
	os.WriteFile(filepath.Join(apps, "Notes", "index.html"), []byte("<!doctype html>"), 0o644)
	s := New(&config.Config{AppsDirs: []string{apps}}, nil, nil, "", state)
	get := func() (int, string) {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/v1/stickies", nil))
		return rec.Code, rec.Body.String()
	}
	if code, body := get(); code != 200 || strings.TrimSpace(body) != `{"notes":[]}` {
		t.Fatalf("no document: %d %s", code, body)
	}
	doc := filepath.Join(s.appDataDir("Notes"), "notes.json")
	os.MkdirAll(filepath.Dir(doc), 0o755)
	long := strings.Repeat("word ", 100)
	os.WriteFile(doc, []byte(`{"notes": [
		{"id": "a", "text": "\n  \nShopping\nmilk", "color": "yellow", "place": {"x": 10, "y": 20, "w": 200, "h": 150, "shaded": true}},
		{"id": "b", "text": "not placed", "color": "blue"},
		{"id": "c", "text": "gone", "place": {"x": 1, "y": 1, "w": 1, "h": 1}, "deleted": true},
		{"id": 7, "text": "`+long+`", "place": {"x": 0, "y": 0, "w": 160, "h": 90}},
		{"id": "e", "text": "placed nowhere", "place": null},
		{"text": "no id", "place": {"x": 0, "y": 0, "w": 160, "h": 90}}
	], "seq": 4}`), 0o644)
	code, body := get()
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	var got struct {
		Notes []map[string]any `json:"notes"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Notes) != 2 {
		t.Fatalf("want a and 7 on the desk, got %s", body)
	}
	a, seven := got.Notes[0], got.Notes[1]
	if a["id"] != "a" || a["color"] != "yellow" || a["text"] != "Shopping" {
		t.Errorf("a: %v", a)
	}
	if p, _ := a["place"].(map[string]any); p == nil || p["x"] != 10.0 || p["shaded"] != true {
		t.Errorf("a's place: %v", a["place"])
	}
	if seven["id"] != 7.0 || len([]rune(seven["text"].(string))) != 200 {
		t.Errorf("7: id %v, %d runes of text", seven["id"], len([]rune(seven["text"].(string))))
	}
	if _, ok := seven["color"]; ok {
		t.Errorf("7 has no colour, but says %v", seven["color"])
	}
	os.WriteFile(doc, []byte(`{"notes": [`), 0o644)
	if code, body := get(); code != 500 {
		t.Errorf("a document that will not read: %d %s", code, body)
	}
}
