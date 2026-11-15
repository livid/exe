package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"exe/internal/config"
)

type trashList struct {
	Items []trashItem `json:"items"`
	Size  int64       `json:"size"`
}

func trashTestServer(t *testing.T) (*Server, func(method, path, body string) (int, string)) {
	t.Helper()
	s := New(&config.Config{APIToken: "test-secret"}, nil, nil, "", t.TempDir())
	h := s.Handler()
	return s, func(method, path, body string) (int, string) {
		w := appRequest(h, method, path, body, 0)
		return w.Code, w.Body.String()
	}
}

func writeWS(t *testing.T, s *Server, rel, body string) {
	t.Helper()
	p := filepath.Join(s.workspaceDir(), filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func listTrash(t *testing.T, do func(string, string, string) (int, string)) trashList {
	t.Helper()
	code, body := do("GET", "/v1/trash", "")
	if code != 200 {
		t.Fatalf("GET /v1/trash: %d %s", code, body)
	}
	var l trashList
	if err := json.Unmarshal([]byte(body), &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestTrashMoveInAndPutBack(t *testing.T) {
	s, do := trashTestServer(t)
	writeWS(t, s, "Docs/notes.txt", "hello")
	writeWS(t, s, "notes.txt", "top")

	code, body := do("POST", "/v1/trash", `{"path":"Docs/notes.txt"}`)
	if code != 200 {
		t.Fatalf("Move To Trash: %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(s.workspaceDir(), "Docs", "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("the file is still in Docs: %v", err)
	}
	// a second item of the same name gets an id of its own
	if code, body := do("POST", "/v1/trash", `{"path":"notes.txt"}`); code != 200 {
		t.Fatalf("Move To Trash, same name: %d %s", code, body)
	}
	l := listTrash(t, do)
	if len(l.Items) != 2 || l.Items[0].ID == l.Items[1].ID {
		t.Fatalf("two items with two ids: %+v", l.Items)
	}
	first := l.Items[0]
	if first.Name != "notes.txt" || first.From != "Docs/notes.txt" || first.Size != 5 || first.Trashed.IsZero() {
		t.Fatalf("the first item: %+v", first)
	}
	if l.Items[1].From != "notes.txt" || l.Size != 8 {
		t.Fatalf("the second item and the total: %+v, %d", l.Items[1], l.Size)
	}

	// the folder it came from is gone: Put Back makes it again
	if err := os.Remove(filepath.Join(s.workspaceDir(), "Docs")); err != nil {
		t.Fatal(err)
	}
	if code, body := do("POST", "/v1/trash/"+first.ID+"/put-back", ""); code != 200 || !strings.Contains(body, `"path":"Docs/notes.txt"`) {
		t.Fatalf("Put Back: %d %s", code, body)
	}
	if b, err := os.ReadFile(filepath.Join(s.workspaceDir(), "Docs", "notes.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("the file is back as %q, %v", b, err)
	}
	if _, ok := s.trashFrom()[first.ID]; ok {
		t.Fatalf("the record still holds %s", first.ID)
	}

	// an item of the same name where it goes stops Put Back, and nothing moves
	second := listTrash(t, do).Items[0]
	writeWS(t, s, "notes.txt", "newer")
	if code, body := do("POST", "/v1/trash/"+second.ID+"/put-back", ""); code != 409 {
		t.Fatalf("Put Back onto a taken name: %d %s", code, body)
	}
	if b, _ := os.ReadFile(filepath.Join(s.workspaceDir(), "notes.txt")); string(b) != "newer" {
		t.Fatalf("Put Back replaced the newer file: %q", b)
	}
	if l := listTrash(t, do); len(l.Items) != 1 || l.Items[0].From != "notes.txt" {
		t.Fatalf("the item left the Trash or its record: %+v", l.Items)
	}
}

func TestTrashFolderAndEmpty(t *testing.T) {
	s, do := trashTestServer(t)
	writeWS(t, s, "Album/a.png", "12345")
	writeWS(t, s, "Album/Sub/b.png", "123")
	if code, body := do("POST", "/v1/trash", `{"path":"Album"}`); code != 200 {
		t.Fatalf("Move To Trash, a folder: %d %s", code, body)
	}
	l := listTrash(t, do)
	if len(l.Items) != 1 || !l.Items[0].Dir || l.Items[0].Size != 8 || l.Items[0].Name != "Album" {
		t.Fatalf("the folder in the Trash: %+v", l.Items)
	}
	// the Workspace's own listing never shows the Trash
	code, body := do("GET", "/v1/workspace?dir=", "")
	if code != 200 || strings.Contains(body, ".Trash") || strings.Contains(body, "Album") {
		t.Fatalf("the Workspace listing: %d %s", code, body)
	}
	if code, body := do("DELETE", "/v1/trash", ""); code != 200 || !strings.Contains(body, `"removed":1`) || !strings.Contains(body, `"size":8`) {
		t.Fatalf("Empty Trash: %d %s", code, body)
	}
	if l := listTrash(t, do); len(l.Items) != 0 || l.Size != 0 {
		t.Fatalf("the Trash after Empty Trash: %+v", l)
	}
	if _, err := os.Stat(filepath.Join(s.trashPath(), trashFromFile)); !os.IsNotExist(err) {
		t.Fatalf("the record outlived the items: %v", err)
	}
	// an empty Trash empties again without a fault
	if code, body := do("DELETE", "/v1/trash", ""); code != 200 || !strings.Contains(body, `"removed":0`) {
		t.Fatalf("Empty Trash, empty: %d %s", code, body)
	}
}

// Move To Trash before this release parked items with no record: they keep
// their place in the list, and Put Back takes them to the top level.
func TestTrashItemWithNoRecord(t *testing.T) {
	s, do := trashTestServer(t)
	writeWS(t, s, ".Trash/1792998424464-Dict shot.png", "png")
	writeWS(t, s, ".Trash/stray.txt", "x") // put there by hand: no id at all
	l := listTrash(t, do)
	if len(l.Items) != 2 {
		t.Fatalf("items: %+v", l.Items)
	}
	var old trashItem
	for _, it := range l.Items {
		if it.ID == "1792998424464-Dict shot.png" {
			old = it
		}
	}
	if old.Name != "Dict shot.png" || old.From != "" || old.Trashed.UnixMilli() != 1792998424464 {
		t.Fatalf("the item with no record: %+v", old)
	}
	if code, body := do("POST", "/v1/trash/1792998424464-Dict%20shot.png/put-back", ""); code != 200 {
		t.Fatalf("Put Back: %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(s.workspaceDir(), "Dict shot.png")); err != nil {
		t.Fatalf("not at the top level: %v", err)
	}
	if code, body := do("POST", "/v1/trash/stray.txt/put-back", ""); code != 200 {
		t.Fatalf("Put Back, a name with no id: %d %s", code, body)
	}
	if _, err := os.Stat(filepath.Join(s.workspaceDir(), "stray.txt")); err != nil {
		t.Fatalf("stray.txt not at the top level: %v", err)
	}
}

func TestTrashRefusesBadPaths(t *testing.T) {
	s, do := trashTestServer(t)
	writeWS(t, s, ".Trash/1792998424464-a.txt", "a")
	for _, p := range []string{"", ".", ".Trash", ".Trash/1792998424464-a.txt", "../outside", "/etc/passwd"} {
		b, _ := json.Marshal(map[string]string{"path": p})
		if code, body := do("POST", "/v1/trash", string(b)); code != 400 && code != 404 {
			t.Errorf("Move To Trash %q: %d %s", p, code, body)
		}
	}
	if code, body := do("POST", "/v1/trash", `{"path":"missing.txt"}`); code != 404 {
		t.Errorf("Move To Trash, no such file: %d %s", code, body)
	}
	for _, id := range []string{".from.json", "..", "missing"} {
		// ".." the router itself turns away (a redirect to the cleaned path)
		if code, body := do("POST", "/v1/trash/"+id+"/put-back", ""); code/100 == 2 {
			t.Errorf("Put Back %q: %d %s", id, code, body)
		}
	}
	if _, err := os.Stat(filepath.Join(s.trashPath(), "1792998424464-a.txt")); err != nil {
		t.Fatalf("a refused call moved the item: %v", err)
	}
}
