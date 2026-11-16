package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"exe/internal/darkroom"
	"exe/internal/peer"
)

// Darkroom (sysapps/darkroom): the pictures and videos in the Workspace as
// a grid, and a video's trial encodes for sharing. The files stay where
// they are in the Workspace; what Darkroom makes of them — thumbnails,
// trials, previews — is in ~/.exe/darkroom, which Node Sync does not
// carry, until Keep saves a trial beside its original.

func (s *Server) darkroom() *darkroom.Manager {
	s.darkroomOnce.Do(func() {
		m := darkroom.New(s.StateDir, log.Printf)
		m.Resolve = func(rel string) (string, error) { return scopedPath(s.workspaceDir(), rel) }
		m.OnDone = s.pushDarkroom
		s.darkroomMgr = m
		s.darkroomTag = &darkroomTagging{kick: make(chan struct{}, 1), bad: map[string]bool{}}
	})
	return s.darkroomMgr
}

// RunDarkroom starts the queue of trials, so one the last daemon left
// running starts again without the app being opened, and the tagger
// (darkroom_tags.go), which works only where tagging is turned on.
func (s *Server) RunDarkroom() {
	s.darkroom().Start()
	t := s.tagging()
	t.mu.Lock()
	start := !t.started
	t.started = true
	t.mu.Unlock()
	if start {
		go s.runTagger()
		s.kickTagger()
	}
}

type darkroomEncoder struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Hardware bool   `json:"hardware"`
}

// GET /v1/darkroom: where ffmpeg stands (asking for it fetches exe's
// build when it is not here yet) and the encoders that run.
func (s *Server) handleDarkroom(w http.ResponseWriter, r *http.Request) {
	m := s.darkroom()
	m.Start()
	t := m.Tool()
	var encs map[string][]darkroomEncoder
	if t.State == "ready" {
		if found := m.EncodersKnown(); found != nil {
			encs = map[string][]darkroomEncoder{}
			for codec, list := range found {
				for _, e := range list {
					encs[codec] = append(encs[codec], darkroomEncoder{e.Name, e.Label, e.Hardware})
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tool": t, "encoders": encs, "capped": m.Capped(),
		"thumb": darkroom.ThumbSize})
}

// POST /v1/darkroom/retry: a failed download may start again.
func (s *Server) handleDarkroomRetry(w http.ResponseWriter, r *http.Request) {
	s.darkroom().Retry()
	writeJSON(w, http.StatusOK, map[string]any{"tool": s.darkroom().Tool()})
}

type mediaItem struct {
	Path     string    `json:"path"`
	Kind     string    `json:"kind"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	// Shows says the browser draws the picture itself
	Shows bool `json:"shows,omitempty"`
}

// GET /v1/darkroom/media: every picture and video in the Workspace,
// newest first, and the folders that hold them. Hidden folders (the
// Trash) are left out.
func (s *Server) handleDarkroomMedia(w http.ResponseWriter, r *http.Request) {
	items := s.darkroomMedia()
	folders := map[string]int{}
	for _, it := range items {
		folders[path.Dir(it.Path)]++
	}
	type folder struct {
		Path  string `json:"path"`
		Count int    `json:"count"`
	}
	fl := []folder{}
	for p, n := range folders {
		fl = append(fl, folder{p, n})
	}
	sort.Slice(fl, func(i, j int) bool { return strings.ToLower(fl[i].Path) < strings.ToLower(fl[j].Path) })
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "folders": fl})
}

// darkroomMedia is every picture and video in the Workspace, newest first;
// hidden folders (the Trash) are left out.
func (s *Server) darkroomMedia() []mediaItem {
	root := s.workspaceDir()
	items := []mediaItem{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") && p != root {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		kind := darkroom.KindOf(d.Name())
		if kind == "" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		items = append(items, mediaItem{Path: rel, Kind: kind, Size: info.Size(), Modified: info.ModTime().UTC(),
			Shows: kind == darkroom.Picture && darkroom.BrowserShows(rel)})
		return nil
	})
	sort.SliceStable(items, func(i, j int) bool { return items[i].Modified.After(items[j].Modified) })
	return items
}

// the Workspace file a Darkroom request names, as a file here
func (s *Server) darkroomFile(w http.ResponseWriter, rel string) (string, bool) {
	abs, err := scopedPath(s.workspaceDir(), rel)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return "", false
	}
	if darkroom.KindOf(rel) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("not a picture or a video"))
		return "", false
	}
	if st, err := os.Stat(abs); err != nil || st.IsDir() {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return "", false
	}
	return abs, true
}

// GET /v1/darkroom/thumb/{path...}?v=…: the picture's thumbnail (JPEG).
// The address carries the file's size and time, so a thumbnail never
// changes under its address and is kept as long as the browser likes.
func (s *Server) handleDarkroomThumb(w http.ResponseWriter, r *http.Request) {
	s.serveDarkroomStill(w, r, s.darkroom().Thumb)
}

// GET /v1/darkroom/full/{path...}?v=…: a HEIC's or a TIFF's picture as a
// JPEG the browser shows.
func (s *Server) handleDarkroomFull(w http.ResponseWriter, r *http.Request) {
	s.serveDarkroomStill(w, r, s.darkroom().Full)
}

func (s *Server) serveDarkroomStill(w http.ResponseWriter, r *http.Request, make func(context.Context, string) (string, error)) {
	abs, ok := s.darkroomFile(w, r.PathValue("path"))
	if !ok {
		return
	}
	p, err := make(r.Context(), abs)
	if err != nil {
		if r.Context().Err() == nil {
			writeErr(w, http.StatusUnprocessableEntity, err)
		}
		return
	}
	f, err := os.Open(p)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	if r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	st, _ := f.Stat()
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// GET /v1/darkroom/info/{path...}: what ffprobe says of the file.
func (s *Server) handleDarkroomInfo(w http.ResponseWriter, r *http.Request) {
	abs, ok := s.darkroomFile(w, r.PathValue("path"))
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	inf, err := s.darkroom().Probe(ctx, abs)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, inf)
}

// GET /v1/darkroom/jobs: the trials, newest first.
func (s *Server) handleDarkroomJobs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"jobs": s.darkroom().Jobs()})
}

// POST /v1/darkroom/jobs {path, preset, options}: a trial of a video.
func (s *Server) handleDarkroomAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string           `json:"path"`
		Preset  string           `json:"preset"`
		Options darkroom.Options `json:"options"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad request body"))
		return
	}
	if _, err := scopedPath(s.workspaceDir(), body.Path); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	m := s.darkroom()
	m.Start()
	j, err := m.Add(body.Path, body.Preset, body.Options)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, j)
}

// DELETE /v1/darkroom/jobs/{id}: Discard — stops a trial and throws it away.
func (s *Server) handleDarkroomDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.darkroom().Remove(r.PathValue("id")); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, darkroom.ErrNoJob) {
			code = http.StatusNotFound
		}
		writeErr(w, code, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": r.PathValue("id")})
}

// GET /v1/darkroom/jobs/{id}/file: the trial itself, to play beside its
// original (byte ranges, as a video element asks).
func (s *Server) handleDarkroomFile(w http.ResponseWriter, r *http.Request) {
	m := s.darkroom()
	j, ok := m.Job(r.PathValue("id"))
	if !ok || j.State != "done" {
		writeErr(w, http.StatusNotFound, errors.New("no such trial"))
		return
	}
	f, err := os.Open(m.TrialFile(j))
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("the trial's file is gone"))
		return
	}
	defer f.Close()
	ct := map[string]string{".mp4": "video/mp4", ".webp": "image/webp", ".gif": "image/gif"}[strings.ToLower(filepath.Ext(j.File))]
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-cache")
	if r.URL.Query().Has("download") {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", pathEscape(j.File)))
	}
	st, _ := f.Stat()
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func pathEscape(name string) string {
	var b strings.Builder
	for _, c := range []byte(name) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// POST /v1/darkroom/jobs/{id}/keep: Keep — the trial goes into the
// Workspace beside its original ("kite (Web).mp4", or "(Web 2)" when that
// name is taken) and from there to the other nodes.
func (s *Server) handleDarkroomKeep(w http.ResponseWriter, r *http.Request) {
	m := s.darkroom()
	j, ok := m.Job(r.PathValue("id"))
	if !ok || j.State != "done" || j.Preset == "preview" {
		writeErr(w, http.StatusNotFound, errors.New("no such trial"))
		return
	}
	if j.Kept != "" {
		writeJSON(w, http.StatusOK, map[string]any{"path": j.Kept})
		return
	}
	src := m.TrialFile(j)
	st, err := os.Stat(src)
	if err != nil {
		writeErr(w, http.StatusNotFound, errors.New("the trial's file is gone"))
		return
	}
	if st.Size() > workspaceMax {
		writeErr(w, http.StatusRequestEntityTooLarge, errors.New("the Workspace keeps files up to "+sizeName(workspaceMax)))
		return
	}
	root := s.workspaceDir()
	dirRel := path.Dir(j.Path)
	dir, err := scopedPath(root, path.Join(dirRel, "x"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	dir = filepath.Dir(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// staged beside its place with no lock held; the lock covers the name
	// and the rename
	tmp, err := os.CreateTemp(dir, ".put-*")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	in, err := os.Open(src)
	if err == nil {
		_, err = io.Copy(tmp, in)
		in.Close()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var rel string
	s.withFileLock(func() {
		name := j.File
		ext := filepath.Ext(name)
		base := strings.TrimSuffix(name, ext)
		for n := 2; ; n++ {
			if _, err := os.Lstat(filepath.Join(dir, name)); os.IsNotExist(err) {
				break
			}
			// "kite (Web).mp4" → "kite (Web 2).mp4"
			if strings.HasSuffix(base, ")") {
				name = strings.TrimSuffix(base, ")") + fmt.Sprintf(" %d)", n) + ext
			} else {
				name = fmt.Sprintf("%s %d%s", base, n, ext)
			}
		}
		if err = os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
			return
		}
		rel = name
		if dirRel != "." {
			rel = dirRel + "/" + name
		}
		if s.Peers != nil {
			s.Peers.LocalWrite(peer.WorkspaceNS, rel)
		}
	})
	if err != nil {
		os.Remove(tmp.Name())
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.BroadcastAppData(peer.WorkspaceNS, rel, false, r.Header.Get("X-Exe-Client"))
	m.MarkKept(j.ID, rel)
	writeJSON(w, http.StatusOK, map[string]any{"path": rel})
}

// pushDarkroom tells the subscribed browsers that a long trial is done.
// One that took under half a minute was watched, and a preview copy is
// the window's own business.
func (s *Server) pushDarkroom(j *darkroom.Job) {
	if j.Preset == "preview" || j.Finished.Sub(j.Started) < 30*time.Second || !s.pushWanted() {
		return
	}
	msg := pushMessage{Tag: "darkroom-" + j.ID, URL: "/#show=app:darkroom", Show: "app:darkroom"}
	if j.State == "done" {
		msg.Title = "Darkroom: " + j.File + " is ready"
		msg.Body = sizeWords(j.Size)
		if j.SrcSize > 0 && j.Size < j.SrcSize {
			msg.Body += fmt.Sprintf(", %d%% smaller", int(100-float64(j.Size)*100/float64(j.SrcSize)))
		}
	} else {
		msg.Title = "Darkroom: a trial of " + path.Base(j.Path) + " failed"
		msg.Body = j.Error
		if r := []rune(msg.Body); len(r) > 160 {
			msg.Body = string(r[:160]) + "…"
		}
	}
	go s.pushLogged("darkroom push", msg)
}

func sizeWords(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.2f GB", float64(n)/1e9)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%d KB", (n+999)/1000)
}
