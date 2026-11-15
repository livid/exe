package server

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"exe/internal/peer"
)

// The Trash: the Workspace's hidden .Trash folder, as the desk's Trash icon
// and window show it. Move To Trash parks an item there under
// "<unix ms>-<name>" (the id), so two items of one name never meet and the
// id says when it went; .Trash/.from.json records each id's Workspace path,
// so Put Back can take it back to where it was. Nothing in .Trash syncs —
// the engine skips hidden paths — so each node keeps a Trash of its own,
// and an item trashed on one node is a delete to its peers. Items trashed
// before the record was kept have no path in it: Put Back takes them to the
// top of the Workspace under their own names.

const trashDir = ".Trash"

// trashFromFile is the record of where each item came from, inside .Trash
// and dot-named so no listing shows it.
const trashFromFile = ".from.json"

// trashMu orders the record's read-modify-writes. Moves in and out also take
// the sync engine's file lock (withFileLock), inside this one.
var trashMu sync.Mutex

// trashIDName is an id's two parts: the moment in ms, and the item's name.
var trashIDName = regexp.MustCompile(`^(\d{10,16})-(.+)$`)

type trashItem struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Dir     bool      `json:"dir,omitempty"`
	Size    int64     `json:"size,omitempty"` // a folder's is the sum of its files
	Trashed time.Time `json:"trashed"`
	From    string    `json:"from,omitempty"` // the Workspace path it left; "" if not recorded
}

func (s *Server) trashPath() string { return filepath.Join(s.workspaceDir(), trashDir) }

func (s *Server) trashFrom() map[string]string {
	m := map[string]string{}
	b, err := os.ReadFile(filepath.Join(s.trashPath(), trashFromFile))
	if err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func (s *Server) saveTrashFrom(m map[string]string) error {
	p := filepath.Join(s.trashPath(), trashFromFile)
	if len(m) == 0 {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, _ := json.Marshal(m)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// trashItems lists the Trash, oldest first, the way it filled.
func (s *Server) trashItems() []trashItem {
	from := s.trashFrom()
	ents, _ := os.ReadDir(s.trashPath())
	items := []trashItem{}
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		it := trashItem{ID: e.Name(), Name: e.Name(), Dir: e.IsDir(), Size: info.Size(), Trashed: info.ModTime(), From: from[e.Name()]}
		if m := trashIDName.FindStringSubmatch(e.Name()); m != nil {
			it.Name = m[2]
			if ms, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				it.Trashed = time.UnixMilli(ms)
			}
		}
		if it.Dir {
			it.Size = treeSize(filepath.Join(s.trashPath(), e.Name()))
		}
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Trashed.Before(items[j].Trashed) })
	return items
}

// treeSize is the sum of the regular files' sizes under p.
func treeSize(p string) int64 {
	var n int64
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// GET /v1/trash: what is in the Trash, its total size, and the disk's free
// space for the window's "N items, X available".
func (s *Server) handleTrashList(w http.ResponseWriter, r *http.Request) {
	items := s.trashItems()
	var total int64
	for _, it := range items {
		total += it.Size
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "size": total, "free": diskFree(s.workspaceDir())})
}

// workspaceRename moves src to dst, both Workspace paths, under the file
// lock, and tells the sync engine as handleWorkspaceMove does: a file is a
// delete at src and a write at dst (the engine drops a hidden half), a
// folder is left to the scanner. With noReplace an item already at dst
// stops the move with errTaken.
func (s *Server) workspaceRename(src, dst string, noReplace bool) error {
	root := s.workspaceDir()
	sp, err := scopedPath(root, src)
	if err != nil {
		return err
	}
	dp, err := scopedPath(root, dst)
	if err != nil {
		return err
	}
	s.withFileLock(func() {
		if _, err = os.Lstat(sp); err != nil {
			err = errNoItem
			return
		}
		if noReplace {
			if _, lerr := os.Lstat(dp); lerr == nil {
				err = errTaken
				return
			}
		}
		if err = os.MkdirAll(filepath.Dir(dp), 0o755); err != nil {
			return
		}
		if err = os.Rename(sp, dp); err != nil {
			return
		}
		if s.Peers != nil {
			if fi, serr := os.Stat(dp); serr == nil && !fi.IsDir() {
				s.Peers.LocalDelete(peer.WorkspaceNS, src)
				s.Peers.LocalWrite(peer.WorkspaceNS, dst)
			} else {
				s.Peers.ReconcileNow()
			}
		}
	})
	return err
}

var (
	errNoItem = errors.New("no such item")
	errTaken  = errors.New("name already taken")
)

func renameErrCode(err error) int {
	switch {
	case errors.Is(err, errNoItem):
		return http.StatusNotFound
	case errors.Is(err, errTaken):
		return http.StatusConflict
	case err.Error() == "invalid path":
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

// POST /v1/trash {"path": "<Workspace path>"}: Move To Trash.
func (s *Server) handleTrashAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad request body"))
		return
	}
	src := strings.Trim(filepath.ToSlash(filepath.Clean(filepath.FromSlash(body.Path))), "/")
	if src == "" || src == "." || src == trashDir || strings.HasPrefix(src, trashDir+"/") {
		writeErr(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	base := src[strings.LastIndex(src, "/")+1:]
	trashMu.Lock()
	defer trashMu.Unlock()
	if err := os.MkdirAll(s.trashPath(), 0o750); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// a fresh id: the moment, nudged on should one of that moment be there
	ms := time.Now().UnixMilli()
	id := strconv.FormatInt(ms, 10) + "-" + base
	for {
		if _, err := os.Lstat(filepath.Join(s.trashPath(), id)); err != nil {
			break
		}
		ms++
		id = strconv.FormatInt(ms, 10) + "-" + base
	}
	dst := trashDir + "/" + id
	if err := s.workspaceRename(src, dst, true); err != nil {
		writeErr(w, renameErrCode(err), err)
		return
	}
	from := s.trashFrom()
	from[id] = src
	if err := s.saveTrashFrom(from); err != nil {
		// the item is in the Trash; only its way back is lost
		log.Printf("trash: record %s: %v", id, err)
	}
	client := r.Header.Get("X-Exe-Client")
	s.BroadcastAppData(peer.WorkspaceNS, src, true, client)
	s.BroadcastAppData(peer.WorkspaceNS, dst, false, client)
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

// POST /v1/trash/{id}/put-back: back to where it came from, its folders
// made again if they are gone. An item there of the same name stops it.
func (s *Server) handleTrashPutBack(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" || strings.ContainsAny(id, `/\`) || strings.HasPrefix(id, ".") {
		writeErr(w, http.StatusBadRequest, errors.New("invalid path"))
		return
	}
	trashMu.Lock()
	defer trashMu.Unlock()
	from := s.trashFrom()
	dst := from[id]
	if dst == "" {
		dst = id
		if m := trashIDName.FindStringSubmatch(id); m != nil {
			dst = m[2]
		}
	}
	src := trashDir + "/" + id
	if err := s.workspaceRename(src, dst, true); err != nil {
		writeErr(w, renameErrCode(err), err)
		return
	}
	if _, ok := from[id]; ok {
		delete(from, id)
		if err := s.saveTrashFrom(from); err != nil {
			log.Printf("trash: record %s: %v", id, err)
		}
	}
	client := r.Header.Get("X-Exe-Client")
	s.BroadcastAppData(peer.WorkspaceNS, src, true, client)
	s.BroadcastAppData(peer.WorkspaceNS, dst, false, client)
	writeJSON(w, http.StatusOK, map[string]any{"path": dst})
}

// DELETE /v1/trash: Empty Trash. Everything in it goes for good, and so
// does the record of where it came from.
func (s *Server) handleTrashEmpty(w http.ResponseWriter, r *http.Request) {
	trashMu.Lock()
	defer trashMu.Unlock()
	items := s.trashItems()
	var n int
	var bytes int64
	var firstErr error
	for _, it := range items {
		if err := os.RemoveAll(filepath.Join(s.trashPath(), it.ID)); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		n++
		bytes += it.Size
	}
	// the record keeps only what is still there (an item that would not go)
	from := s.trashFrom()
	for id := range from {
		if _, err := os.Lstat(filepath.Join(s.trashPath(), id)); err != nil {
			delete(from, id)
		}
	}
	if err := s.saveTrashFrom(from); err != nil && firstErr == nil {
		firstErr = err
	}
	if n > 0 {
		s.BroadcastAppData(peer.WorkspaceNS, trashDir, true, r.Header.Get("X-Exe-Client"))
	}
	if firstErr != nil {
		writeErr(w, http.StatusInternalServerError, firstErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": n, "size": bytes})
}
