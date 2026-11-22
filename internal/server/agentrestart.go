package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
)

// Sessions a host restart ended. The agents' sessions live in tmux, whose
// server outlives a restart of the daemon but not one of the host: every
// conversation in the column ends with it, though nobody archived one. The
// conversations are still on disk, and each session's status file still
// names its own (readAgentThreadID), so the column can offer them again.
// While the daemon runs, RunAgentNotes keeps a note of the agents' live
// sessions — agents/live.json, under the host's boot id — and before the
// daemon serves, NoteHostRestart compares it with the boot it starts in:
// under another boot, each noted session that tmux no longer has, and
// whose conversation is still here, becomes a stopped session
// (agents/stopped.json). One that ended while the daemon watched — its CLI
// exited, Archive took it — had left the note by then, so only what the
// restart took comes back. A stopped session keeps its row in the column
// — its name, number, title and day — with the hollow dot of a
// conversation that is not here; a click continues it (wakeAgentSession:
// the CLI resumes the conversation in a tmux session of the same name, in
// the folder it was started in), and Archive lets it go. They come back
// as they are wanted rather than all at boot: each CLI holds a few
// hundred megabytes, and a long-lived column holds many sessions nobody
// has looked at in weeks. A window opened while none of its agent's
// sessions runs lands where it was, as it would have before the restart:
// its last session is continued for it (wakeLastStopped).
//
// The tmux server can also end while the host stays up — killed by hand
// or by a script, as one that missed its own socket did on 2026-11-21,
// taking every session in every column with it — and the boot id alone
// would never tell. So the note names the server it was taken on too
// (tmuxServerIDOn) — each server, since exe runs its sessions on one of
// its own and those an earlier exe started stay on the default one
// (tmuxSockets), and each session's — and a note whose server is no
// longer the one running is taken in the same way (noteLostSessions),
// that server's sessions alone: at the daemon's start, and
// before a window opens on no session or the column numbers a new one
// (whatever else they did would land on an old row, or take a lost
// session's number); and by RunAgentNotes once another server runs. Not
// while no server runs: that is also how a host going down looks, and
// the next boot takes those in. A session whose CLI exited by itself as
// the last one on the server ends the server with it, before any pass
// can see it leave, and comes back as a stopped row too; Archive lets
// it go.
//
// Put Away, on a row's menu, makes a stopped session of a live one by
// hand (putAwayAgentSession): the CLI ends and gives its memory back, as
// Archive's does, and the row stays with its hollow dot, to be continued
// by a click. Nobody is owed the return of a session they put away, so
// Continue All Stopped Sessions leaves those where they are. The daemon
// does the same by itself for a session left alone for a week
// (agentidle.go).

// agentNote is one live session as the note keeps it: enough to show its
// row again, and the tmux server it runs on (tmuxSockets).
type agentNote struct {
	Name         string `json:"name"`
	Number       int    `json:"number"`
	Title        string `json:"title,omitempty"`
	Created      int64  `json:"created"`
	LastAttached int64  `json:"last_attached,omitempty"`
	Socket       string `json:"socket,omitempty"`
}

// agentLiveNote is agents/live.json: the boot it was written in, each
// tmux server the sessions were on, by -L name, with what it was when
// the note was taken (tmuxServerIDOn), and each agent's live sessions,
// by app. Server is the one server a note from before exe had a server
// of its own names: the user's default server (readLiveNote).
type agentLiveNote struct {
	Boot     string                 `json:"boot"`
	Server   string                 `json:"server,omitempty"`
	Servers  map[string]string      `json:"servers,omitempty"`
	Sessions map[string][]agentNote `json:"sessions"`
}

// readLiveNote reads a note. One written before exe had a tmux server of
// its own names a single server, the default one its sessions were on:
// it is read as that server's, and so is each session in it — so the
// restart that brings in exe's server finds nothing lost.
func readLiveNote(b []byte) (agentLiveNote, bool) {
	var note agentLiveNote
	if json.Unmarshal(b, &note) != nil {
		return note, false
	}
	old := tmuxOldSocket
	if old == "" {
		old = tmuxSocket
	}
	if note.Servers == nil && note.Server != "" {
		note.Servers = map[string]string{old: note.Server}
	}
	note.Server = ""
	for app, list := range note.Sessions {
		for i := range list {
			if list[i].Socket == "" {
				list[i].Socket = old
			}
		}
		note.Sessions[app] = list
	}
	return note, true
}

// carryNote keeps in note what prev had on a server that no longer runs
// at all, under the id prev had for it: no server is also how a host
// going down looks, and a pass then must not drop those sessions from
// the note. They stay until a pass takes them in as stopped ones
// (noteLostSessions) — another server under that name, or no server
// there when the daemon starts or a window opens.
func carryNote(note *agentLiveNote, prev agentLiveNote) {
	if prev.Boot != note.Boot {
		return
	}
	for socket, id := range prev.Servers {
		if id == "" || note.Servers[socket] != "" {
			continue
		}
		if note.Servers == nil {
			note.Servers = map[string]string{}
		}
		note.Servers[socket] = id
		for app, list := range prev.Sessions {
			for _, n := range list {
				if n.Socket == socket {
					note.Sessions[app] = append(note.Sessions[app], n)
				}
			}
		}
	}
}

// tmuxServerID is tmuxServerIDOn for exe's own server.
func tmuxServerID() (string, bool) { return tmuxServerIDOn(tmuxSocket) }

// tmuxServerIDOn names the tmux server socket names as it runs now — its
// pid and start time, which no later server shares — or "" when tmux
// says none runs; false when tmux could not say (no tmux, or another
// error), which must never pass for a server gone: every live session
// would be taken in as a lost one.
func tmuxServerIDOn(socket string) (string, bool) {
	cmd := tmuxOn(socket, "display-message", "-p", "#{pid}:#{start_time}")
	if cmd == nil {
		return "", false
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		id := strings.TrimSpace(string(out))
		return id, id != ""
	}
	return "", tmuxNoServer(stderr.String())
}

// tmuxNoServer tells tmux's answer for a server that is not running — a
// socket left behind, none at all, or one that ended as it was asked —
// from any other failure.
func tmuxNoServer(msg string) bool {
	return strings.Contains(msg, "no server running on") || strings.Contains(msg, "server exited unexpectedly") ||
		strings.Contains(msg, "error connecting to") &&
			(strings.Contains(msg, "No such file or directory") || strings.Contains(msg, "Connection refused"))
}

// stoppedSession is one session a host restart ended, or the end of its
// tmux server, or Put Away did: its note, the conversation it carried — a
// Claude Code session id, a Codex thread id — when the daemon found it
// gone, or ended it, and why, so its row can say which.
type stoppedSession struct {
	agentNote
	Thread  string `json:"thread"`
	Stopped int64  `json:"stopped"`
	PutAway bool   `json:"put_away,omitempty"` // by hand, not by a restart
	Why     string `json:"why,omitempty"`      // stoppedTmux, or "" for a restart of the host
}

// stoppedTmux is a stopped session's Why when its tmux server quit while
// the host stayed up.
const stoppedTmux = "tmux"

// agentNotesEvery is how often RunAgentNotes looks at the sessions; one
// started within it before the host went down is not in the note.
const agentNotesEvery = 5 * time.Second

// agentLiveFile is the note; agentStoppedFile the stopped sessions.
func (s *Server) agentLiveFile() string {
	return filepath.Join(s.StateDir, "agents", "live.json")
}

func (s *Server) agentStoppedFile() string {
	return filepath.Join(s.StateDir, "agents", "stopped.json")
}

// hostBootID names the boot the host is in: Linux's boot id, the boot
// time on macOS; "" where neither is known, and then no restart is told.
func hostBootID() string {
	if b, err := os.ReadFile("/proc/sys/kernel/random/boot_id"); err == nil {
		return strings.TrimSpace(string(b))
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("sysctl", "-n", "kern.boottime").Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

// agentList is hostAgents in a fixed order.
func agentList() []hostAgent {
	list := make([]hostAgent, 0, len(hostAgents))
	for _, a := range hostAgents {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].app < list[j].app })
	return list
}

// agentNoteNow is the note of the agents' live sessions under boot, from
// one listing of each server (tmuxSockets), so every agent's is from the
// same moment, each session noted with its server; false when no tmux
// server runs at all — the host going down can take them before the
// daemon, and a note written then would say nothing was running — or
// when tmux could not say, or a server changed while it was asked.
func (s *Server) agentNoteNow(agents []hostAgent, boot string) (agentLiveNote, bool) {
	note := agentLiveNote{Boot: boot, Servers: map[string]string{}, Sessions: map[string][]agentNote{}}
	now := time.Now().Unix()
	for _, socket := range tmuxSockets() {
		server, known := tmuxServerIDOn(socket)
		if !known {
			return note, false
		}
		if server == "" {
			continue
		}
		out, untitled, err := s.agentPanesOn(socket)
		if again, _ := tmuxServerIDOn(socket); err != nil || again != server {
			return note, false
		}
		note.Servers[socket] = server
		for _, a := range agents {
			for _, l := range parseAgentSessions(a, out, untitled, now) {
				note.Sessions[a.app] = append(note.Sessions[a.app], agentNote{Name: l.Name, Number: l.Number,
					Title: l.Title, Created: l.Created, LastAttached: l.lastAttached, Socket: socket})
			}
		}
	}
	if len(note.Servers) == 0 {
		return note, false
	}
	return note, true
}

// noteAgentSessions writes the note when it differs from last, the one
// written before, and returns what is in the file now. The sessions of a
// server that no longer runs at all stay in it (carryNote) — carried from
// the file, not from last: a loss taken in since (noteLostSessions), or
// an Archive, rewrote the file, and what it let go must stay gone.
func (s *Server) noteAgentSessions(agents []hostAgent, boot string, last []byte) []byte {
	note, ok := s.agentNoteNow(agents, boot)
	if !ok {
		return last
	}
	// read, carried and written under the lock: a loss a window takes in
	// meanwhile is never carried back
	s.agentStoppedMu.Lock()
	prev, _ := os.ReadFile(s.agentLiveFile())
	if was, ok := readLiveNote(prev); ok && was.Boot == boot {
		for socket, id := range was.Servers {
			if now := note.Servers[socket]; id != "" && now != "" && now != id {
				// another server runs: what the last one held is taken
				// in before the note moves on to the new one
				s.agentStoppedMu.Unlock()
				s.noteLostSessions(agents, boot, false)
				b, _ := os.ReadFile(s.agentLiveFile())
				return b
			}
		}
		carryNote(&note, was)
	}
	defer s.agentStoppedMu.Unlock()
	b, _ := json.Marshal(note)
	if bytes.Equal(b, last) {
		return last
	}
	if s.writeAgentFile(s.agentLiveFile(), b) != nil {
		return last
	}
	return b
}

// RunAgentNotes keeps agents/live.json for the life of the daemon.
func (s *Server) RunAgentNotes(ctx context.Context) {
	boot := hostBootID()
	if boot == "" {
		return // no restart can be told on this host
	}
	agents := agentList()
	var last []byte
	t := time.NewTicker(agentNotesEvery)
	defer t.Stop()
	for {
		last = s.noteAgentSessions(agents, boot, last)
		s.checkOldTmux(agents)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// agentsWith is every agent, with a among them — a test's own too: a loss
// is taken in for all of them at once, as the note is rewritten after it.
func agentsWith(a hostAgent) []hostAgent {
	list := agentList()
	if _, ok := hostAgents[a.app]; !ok {
		list = append(list, a)
	}
	return list
}

// NoteHostRestart turns the sessions a restart of the host ended — or,
// in the same boot, the end of their tmux server — into stopped ones. It
// runs once, before the daemon serves: a window opened first would start
// a session over one of their names.
func (s *Server) NoteHostRestart() {
	s.noteHostRestart(agentList(), hostBootID())
}

// noteHostRestart is NoteHostRestart for these agents in the boot named.
func (s *Server) noteHostRestart(agents []hostAgent, boot string) {
	s.noteLostSessions(agents, boot, true)
}

// noteLostSessions turns the noted sessions that tmux no longer has into
// stopped ones, when the note is from another boot or from a server that
// is not the one running now; with absent, also when no server runs at
// all — a daemon's start, a window about to open — but not in the pass
// that runs all the time, where no server is also how a host going down
// looks. The note is written again at once, whatever tmux says, so the
// loss is taken in once: a daemon restarted before the first session of
// the new boot would otherwise bring back a row Archive had let go. All
// of it under agentStoppedMu, so two callers, or a wake in between,
// never take one loss in twice.
func (s *Server) noteLostSessions(agents []hostAgent, boot string, absent bool) {
	if boot == "" {
		return
	}
	s.agentStoppedMu.Lock()
	defer s.agentStoppedMu.Unlock()
	b, err := os.ReadFile(s.agentLiveFile())
	if err != nil {
		return
	}
	note, ok := readLiveNote(b)
	if !ok || note.Boot == "" {
		return
	}
	ids := map[string]string{}
	running := false
	for _, socket := range tmuxSockets() {
		id, known := tmuxServerIDOn(socket)
		if !known {
			return // tmux could not say what runs: the next call asks again
		}
		ids[socket] = id
		running = running || id != ""
	}
	why, cause := "host restarted", ""
	var lost map[string]bool // the servers whose sessions are taken in; nil for every one
	if note.Boot == boot {
		lost = map[string]bool{}
		for socket, id := range note.Servers {
			cur, asked := ids[socket]
			if !asked || id == "" || cur == id || cur == "" && !absent {
				continue
			}
			lost[socket] = true
		}
		if len(lost) == 0 {
			return
		}
		why, cause = "tmux server ended", stoppedTmux
	}
	now, listed := s.agentNoteNow(agents, boot) // after a restart there is normally no server at all
	if running && !listed {
		return // a server runs that could not be listed: nothing is known lost yet
	}
	live := map[string]bool{}
	for _, list := range now.Sessions {
		for _, n := range list {
			live[n.Name] = true
		}
	}
	at := time.Now().Unix()
	s.loadStoppedLocked()
	added := 0
	for _, a := range agents {
		for _, n := range note.Sessions[a.app] {
			if lost != nil && !lost[n.Socket] || live[n.Name] || agentSessionNumber(a, n.Name) != n.Number {
				continue
			}
			id := s.agentConversation(a, n.Name)
			if id == "" {
				continue // no conversation yet: nothing to continue
			}
			list := slices.DeleteFunc(s.agentStopped[a.app], func(st stoppedSession) bool { return st.Name == n.Name })
			s.agentStopped[a.app] = append(list, stoppedSession{agentNote: n, Thread: id, Stopped: at, Why: cause})
			added++
		}
	}
	if added > 0 {
		s.saveStoppedLocked()
		log.Printf("%s: %d agent sessions stopped, to be continued from their columns", why, added)
	}
	if lost != nil {
		// a server not lost that runs no more keeps its sessions noted
		for socket := range lost {
			delete(note.Servers, socket)
		}
		carryNote(&now, note)
	}
	nb, _ := json.Marshal(now)
	s.writeAgentFile(s.agentLiveFile(), nb)
}

// checkOldTmux stops asking the old tmux server (tmuxOldSocket) once it
// holds none of exe's sessions — agents' or Terminals' — and the note
// keeps none there: each one ended, was put away, or was taken in as a
// stopped one. Asked again after a restart of the daemon, once.
func (s *Server) checkOldTmux(agents []hostAgent) {
	if !tmuxOldAsked() {
		return
	}
	cmd := tmuxOn(tmuxOldSocket, "list-sessions", "-F", "#{session_name}")
	if cmd == nil {
		return
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && !tmuxNoServer(stderr.String()) {
		return
	}
	for _, name := range strings.Fields(string(out)) {
		if termSessionNumber(name) != 0 {
			return
		}
		for _, a := range agents {
			if agentSessionNumber(a, name) != 0 {
				return
			}
		}
	}
	if b, err := os.ReadFile(s.agentLiveFile()); err == nil {
		if note, ok := readLiveNote(b); ok {
			for _, list := range note.Sessions {
				if slices.ContainsFunc(list, func(n agentNote) bool { return n.Socket == tmuxOldSocket }) {
					return
				}
			}
		}
	}
	tmuxOldDone.Store(true)
	log.Printf("tmux: the %s server holds no session of exe's any more, and is no longer asked", tmuxOldSocket)
}

// agentConversation is the conversation a session carried, as a resume
// needs it: the id its status file names — for Claude Code, only while its
// transcript is on this machine, which the CLI writes with the first
// prompt — "" for a session that had none yet.
func (s *Server) agentConversation(a hostAgent, name string) string {
	id := readAgentThreadID(s.agentStatusFile(a, name))
	if !agentIDPattern.MatchString(id) {
		return ""
	}
	if !a.notify && claudeSessionByID(claudeHome(), id) == nil {
		return ""
	}
	return id
}

// unnoteAgentSession takes a session Archive ended out of the note at
// once: when it was the last on the server, tmux goes with it, and the
// note is not written again while there is no server.
func (s *Server) unnoteAgentSession(a hostAgent, name string) {
	s.agentStoppedMu.Lock()
	defer s.agentStoppedMu.Unlock()
	s.unnoteAgentSessionLocked(a, name)
}

// unnoteAgentSessionLocked is unnoteAgentSession with agentStoppedMu held.
func (s *Server) unnoteAgentSessionLocked(a hostAgent, name string) {
	b, err := os.ReadFile(s.agentLiveFile())
	if err != nil {
		return
	}
	note, ok := readLiveNote(b)
	if !ok {
		return
	}
	list := note.Sessions[a.app]
	if i := slices.IndexFunc(list, func(n agentNote) bool { return n.Name == name }); i >= 0 {
		note.Sessions[a.app] = slices.Delete(list, i, i+1)
		nb, _ := json.Marshal(note)
		s.writeAgentFile(s.agentLiveFile(), nb)
	}
}

// writeAgentFile writes one of the files beside the status files.
func (s *Server) writeAgentFile(file string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o644)
}

// loadStoppedLocked reads agents/stopped.json the first time it is
// wanted; agentStoppedMu is held.
func (s *Server) loadStoppedLocked() {
	if s.agentStopped != nil {
		return
	}
	s.agentStopped = map[string][]stoppedSession{}
	if b, err := os.ReadFile(s.agentStoppedFile()); err == nil {
		json.Unmarshal(b, &s.agentStopped)
	}
}

// saveStoppedLocked writes the stopped sessions back; agentStoppedMu is
// held. The file goes once the last of them has.
func (s *Server) saveStoppedLocked() {
	for app, list := range s.agentStopped {
		if len(list) == 0 {
			delete(s.agentStopped, app)
		}
	}
	if len(s.agentStopped) == 0 {
		os.Remove(s.agentStoppedFile())
		return
	}
	b, _ := json.Marshal(s.agentStopped)
	s.writeAgentFile(s.agentStoppedFile(), b)
}

// stoppedSessions is the agent's stopped sessions, a copy.
func (s *Server) stoppedSessions(a hostAgent) []stoppedSession {
	s.agentStoppedMu.Lock()
	defer s.agentStoppedMu.Unlock()
	s.loadStoppedLocked()
	return slices.Clone(s.agentStopped[a.app])
}

// withStopped is the column's rows: the live sessions and, in their
// places by start, the stopped ones — less any whose name a live
// session has taken again.
func (s *Server) withStopped(a hostAgent, live []agentSession) []agentSession {
	stopped := s.stoppedSessions(a)
	if len(stopped) == 0 {
		return live
	}
	taken := map[string]bool{}
	for _, l := range live {
		taken[l.Name] = true
	}
	list := live
	for _, st := range stopped {
		if !taken[st.Name] {
			list = append(list, agentSession{Name: st.Name, Number: st.Number, Title: st.Title, Created: st.Created,
				Stopped: true, PutAway: st.PutAway, Why: st.Why, Resumable: true, lastAttached: st.LastAttached})
		}
	}
	sortAgentSessions(list)
	return list
}

// wakeAgentSession continues a stopped session under its own name: the
// CLI resumes its conversation — Claude Code in the folder its transcript
// was started in, Codex in its thread's — in a new tmux session, marked
// with the conversation at once as the column's resume marks one
// (noteClaudeSession, noteCodexThread). false, with no error, for a name
// that is not stopped, or that a live session holds again. A missing
// conversation keeps its row so a failed click never discards recovery
// information; Archive is the explicit way to let it go.
func (s *Server) wakeAgentSession(a hostAgent, name string) (bool, error) {
	s.agentStoppedMu.Lock()
	defer s.agentStoppedMu.Unlock()
	s.loadStoppedLocked()
	i := slices.IndexFunc(s.agentStopped[a.app], func(st stoppedSession) bool { return st.Name == name })
	if i < 0 {
		return false, nil
	}
	st := s.agentStopped[a.app][i]
	drop := func() {
		s.agentStopped[a.app] = slices.Delete(s.agentStopped[a.app], i, i+1)
		s.saveStoppedLocked()
	}
	if tmuxHas(name) {
		drop()
		return false, nil
	}
	if a.notify {
		dir, err := codexResumeDir(st.Thread)
		if err != nil {
			return false, fmt.Errorf("%w; the session has been kept", err)
		}
		if err := s.newAgentSessionIn(a, name, dir, "resume", st.Thread); err != nil {
			return false, err
		}
		s.noteCodexThread(a, name, st.Thread)
	} else {
		t := claudeSessionByID(claudeHome(), st.Thread)
		if t == nil {
			return false, fmt.Errorf("the conversation of %s could not be found on this machine; the session has been kept", name)
		}
		if err := s.newAgentSessionIn(a, name, existingDir(t.cwd), "--resume", st.Thread); err != nil {
			return false, err
		}
		s.noteClaudeSession(a, name, st.Thread, t.path)
	}
	drop()
	return true, nil
}

// wakeLastStopped continues, for a window opened while none of the
// agent's sessions runs, the stopped session it showed last — the latest
// a client landed on, else the latest started — and names it; "" when
// there is none, or it would not start.
func (s *Server) wakeLastStopped(a hostAgent) string {
	list := s.stoppedSessions(a)
	if len(list) == 0 {
		return ""
	}
	best := list[0]
	for _, st := range list[1:] {
		if st.LastAttached != best.LastAttached {
			if st.LastAttached > best.LastAttached {
				best = st
			}
		} else if st.Created > best.Created || st.Created == best.Created && st.Number > best.Number {
			best = st
		}
	}
	woke, err := s.wakeAgentSession(a, best.Name)
	if err != nil {
		log.Printf("%s: continuing %s: %v", a.title, best.Name, err)
	}
	if !woke {
		return ""
	}
	return best.Name
}

// wakeAllStopped continues every session of the agent's that a host
// restart stopped, the latest first; the first failure is the answer, the
// rest still start. One put away by hand stays put away: it was ended to
// get its memory back, and a click on its row is the way to continue it.
func (s *Server) wakeAllStopped(a hostAgent, each func()) error {
	list := s.stoppedSessions(a)
	sort.Slice(list, func(i, j int) bool { return list[i].Created > list[j].Created })
	var first error
	for _, st := range list {
		if st.PutAway {
			continue
		}
		if _, err := s.wakeAgentSession(a, st.Name); err != nil && first == nil {
			first = err
		}
		if each != nil {
			each()
		}
	}
	return first
}

// putAwayAgentSession ends a live session and keeps its row: the tmux
// session and the CLI in it go, as Archive's do, and the session joins
// the stopped ones under its name, number, title and day, with the
// conversation it carried, so a click continues it (wakeAgentSession).
// Its status files stay, as a stopped session's do: they name the
// conversation for Get Info and keep it out of the list of those started
// elsewhere. A session with no conversation yet is refused — there would
// be nothing to continue, and Archive is the way to end it. The measure,
// taken before the kill, is what the session gives back once it is
// settled (agentmemory.go).
func (s *Server) putAwayAgentSession(a hostAgent, name string) (archiveMeasure, error) {
	var none archiveMeasure
	live := s.agentSessions(a)
	i := slices.IndexFunc(live, func(l agentSession) bool { return l.Name == name })
	if i < 0 {
		return none, fmt.Errorf("no %s session %q is running", a.title, name)
	}
	id := s.agentConversation(a, name)
	if id == "" {
		return none, fmt.Errorf("%s has no conversation yet, so there is nothing to continue later", name)
	}
	cmd := tmuxFor(name, "kill-session", "-t", "="+name)
	if cmd == nil {
		return none, errors.New("sessions need tmux on this host")
	}
	s.agentStoppedMu.Lock()
	defer s.agentStoppedMu.Unlock()
	s.loadStoppedLocked()
	m := measureSession(name)
	if out, err := cmd.CombinedOutput(); err != nil {
		return none, fmt.Errorf("tmux kill-session: %s", strings.TrimSpace(string(out)))
	}
	l := live[i]
	list := slices.DeleteFunc(s.agentStopped[a.app], func(st stoppedSession) bool { return st.Name == name })
	s.agentStopped[a.app] = append(list, stoppedSession{
		agentNote: agentNote{Name: l.Name, Number: l.Number, Title: l.Title, Created: l.Created, LastAttached: l.lastAttached},
		Thread:    id, Stopped: time.Now().Unix(), PutAway: true})
	s.saveStoppedLocked()
	// out of the note of live sessions at once: a host restart inside the
	// next few seconds would otherwise stop it again as its own
	s.unnoteAgentSessionLocked(a, name)
	return m, nil
}

// forgetStopped lets a stopped session go — Archive on its row: the row
// leaves, and its status files with it, as Archive's do; the conversation
// stays on disk for Search and the CLI's own resume. false for a name
// that is not stopped, or that a live session holds again.
func (s *Server) forgetStopped(a hostAgent, name string) bool {
	s.agentStoppedMu.Lock()
	defer s.agentStoppedMu.Unlock()
	s.loadStoppedLocked()
	i := slices.IndexFunc(s.agentStopped[a.app], func(st stoppedSession) bool { return st.Name == name })
	if i < 0 {
		return false
	}
	s.agentStopped[a.app] = slices.Delete(s.agentStopped[a.app], i, i+1)
	s.saveStoppedLocked()
	if tmuxHas(name) {
		return false // a live session holds the name again: the status files and the Archive are its
	}
	os.Remove(s.agentStatusFile(a, name))
	os.Remove(s.agentStateFile(a, name))
	return true
}
