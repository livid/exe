//go:build !windows

package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The move to a tmux server of exe's own, end to end on two test servers:
// "old" stands for the user's default server, where an earlier daemon
// left two sessions and a note that names that server alone. Nothing the
// move does may stop them; they stay listed and reachable until they end
// or are put away, and from then on everything starts on exe's server.
func TestTmuxOldServerLive(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux on this host")
	}
	boot := hostBootID()
	if boot == "" {
		t.Skip("no boot id on this host")
	}
	pid := os.Getpid()
	tmuxSocket = fmt.Sprintf("exe-test-new-%d", pid)
	tmuxOldSocket = fmt.Sprintf("exe-test-old-%d", pid)
	tmuxOldDone.Store(false)
	end := func(socket string) {
		if c := tmuxOn(socket, "kill-server"); c != nil {
			c.Run()
		}
	}
	defer func() {
		end(tmuxSocket)
		end(tmuxOldSocket)
		tmuxSocket, tmuxOldSocket = testTmuxNone, ""
		tmuxOldDone.Store(false)
	}()

	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	work := t.TempDir()
	bin := t.TempDir()
	cli := filepath.Join(bin, "fakecli")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\nexec sleep 600\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := hostAgent{app: "fake", bin: cli, title: "Fake", session: "exe-fake"}
	hostAgents["fake"] = a // for the prompt handler
	defer delete(hostAgents, "fake")
	agents := []hostAgent{a}
	s := &Server{StateDir: t.TempDir()}
	os.MkdirAll(filepath.Join(s.StateDir, "agents"), 0o755)
	conversation := func(name, id string) {
		t.Helper()
		dir := filepath.Join(home, "projects", "-work")
		os.MkdirAll(dir, 0o755)
		path := filepath.Join(dir, id+".jsonl")
		line, _ := json.Marshal(map[string]any{"type": "user", "cwd": work, "sessionId": id, "timestamp": "2026-11-22T07:00:00Z",
			"message": map[string]any{"role": "user", "content": "carry on"}})
		os.WriteFile(path, append(line, '\n'), 0o644)
		b, _ := json.Marshal(map[string]string{"session_id": id, "transcript_path": path})
		os.WriteFile(s.agentStatusFile(a, name), b, 0o644)
	}
	names := func(list []agentSession) string {
		var n []string
		for _, l := range list {
			n = append(n, l.Name)
		}
		slices.Sort(n)
		return strings.Join(n, ",")
	}
	stopped := func() string {
		var n []string
		for _, st := range s.stoppedSessions(a) {
			n = append(n, st.Name)
		}
		slices.Sort(n)
		return strings.Join(n, ",")
	}
	const (
		id2 = "77777777-1111-4222-8333-444444444444"
		id3 = "77777777-2222-4333-8444-555555555555"
		id4 = "77777777-3333-4444-8555-666666666666"
	)

	// what the earlier daemon left: 2 and 3 on the old server, and a note
	// of the old shape, one server
	for _, name := range []string{"exe-fake-2", "exe-fake-3"} {
		if out, err := tmuxOn(tmuxOldSocket, "new-session", "-d", "-s", name, "-c", work, cli).CombinedOutput(); err != nil {
			t.Fatalf("old session %s: %v %s", name, err, out)
		}
	}
	conversation("exe-fake-2", id2)
	conversation("exe-fake-3", id3)
	oldID, _ := tmuxServerIDOn(tmuxOldSocket)
	legacy, _ := json.Marshal(map[string]any{"boot": boot, "server": oldID, "sessions": map[string]any{"fake": []map[string]any{
		{"name": "exe-fake-2", "number": 2, "created": 1}, {"name": "exe-fake-3", "number": 3, "created": 2}}}})
	os.WriteFile(s.agentLiveFile(), legacy, 0o644)

	// the new daemon starts: nothing is lost, both are listed and found
	s.noteHostRestart(agents, boot)
	if got := stopped(); got != "" {
		t.Fatalf("the restart that brings exe's server stopped %q", got)
	}
	if got := names(s.agentSessions(a)); got != "exe-fake-2,exe-fake-3" {
		t.Fatalf("listed %q, want both old sessions", got)
	}
	if got := tmuxSocketOf("exe-fake-2"); got != tmuxOldSocket {
		t.Fatalf("exe-fake-2 is on %q, want the old server", got)
	}

	// a new session takes the next number, on exe's server; a name still
	// running on the old server is not started again
	if got := s.nextAgentSession(a); got != "exe-fake-4" {
		t.Fatalf("next session %q, want exe-fake-4", got)
	}
	if err := s.newAgentSession(a, "exe-fake-4"); err != nil {
		t.Fatal(err)
	}
	conversation("exe-fake-4", id4)
	if !tmuxHasOn(tmuxSocket, "exe-fake-4") || tmuxHasOn(tmuxOldSocket, "exe-fake-4") {
		t.Fatal("exe-fake-4 did not start on exe's server alone")
	}
	if err := s.newAgentSession(a, "exe-fake-2"); err == nil || !strings.Contains(err.Error(), "duplicate session") {
		t.Fatalf("starting exe-fake-2 again: %v, want a duplicate", err)
	}

	// the note names both servers, and each session's own
	last := s.noteAgentSessions(agents, boot, nil)
	note, _ := readLiveNote(last)
	on := map[string]string{}
	for _, n := range note.Sessions["fake"] {
		on[n.Name] = n.Socket
	}
	if note.Servers[tmuxOldSocket] != oldID || note.Servers[tmuxSocket] == "" ||
		on["exe-fake-2"] != tmuxOldSocket || on["exe-fake-3"] != tmuxOldSocket || on["exe-fake-4"] != tmuxSocket {
		t.Fatalf("note %+v", note)
	}
	if again := s.noteAgentSessions(agents, boot, last); string(again) != string(last) {
		t.Fatalf("a pass with nothing new wrote the note again: %s", again)
	}

	// a window opens on exe's server and moves to the old one and back,
	// in the same client process
	sh, session, err := s.startAgent(a, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	go io.Copy(io.Discard, sh)
	defer sh.Close()
	current := func(want string) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if sh.Current() == want {
				return
			}
		}
		t.Fatalf("the window shows %q, want %q", sh.Current(), want)
	}
	clientOn := func(socket, session string) bool {
		out, _ := tmuxOn(socket, "list-clients", "-F", "#{client_session}").Output()
		return slices.Contains(strings.Fields(string(out)), session)
	}
	current(session)
	for _, step := range []struct{ session, socket string }{
		{"exe-fake-2", tmuxOldSocket}, // across
		{"exe-fake-3", tmuxOldSocket}, // within the old server
		{"exe-fake-4", tmuxSocket},    // back across
	} {
		if err := sh.Switch(step.session); err != nil {
			t.Fatalf("switch to %s: %v", step.session, err)
		}
		current(step.session)
		if !clientOn(step.socket, step.session) {
			t.Fatalf("no client of %s on %s", step.session, step.socket)
		}
	}
	if err := sh.Scroll(3); err != nil {
		t.Fatalf("scroll after the moves: %v", err)
	}
	sh.Scroll(0)

	// a prompt reaches a session on the old server
	r := httptest.NewRequest("POST", "/v1/agents/fake/sessions/exe-fake-3/prompt", strings.NewReader(`{"prompt":"hello old server"}`))
	r.SetPathValue("app", "fake")
	r.SetPathValue("name", "exe-fake-3")
	w := httptest.NewRecorder()
	s.handleAgentSessionPrompt(w, r)
	if w.Code != 204 {
		t.Fatalf("prompt: %d %s", w.Code, w.Body)
	}
	screen, _ := tmuxOn(tmuxOldSocket, "capture-pane", "-p", "-t", "=exe-fake-3:").Output()
	if !strings.Contains(string(screen), "hello old server") {
		t.Fatalf("the old session's screen lacks the prompt:\n%s", screen)
	}

	// Put Away on the old server, then Continue: it comes back on exe's
	if _, err := s.putAwayAgentSession(a, "exe-fake-3"); err != nil {
		t.Fatal(err)
	}
	if tmuxHasOn(tmuxOldSocket, "exe-fake-3") {
		t.Fatal("exe-fake-3 still runs on the old server")
	}
	if woke, err := s.wakeAgentSession(a, "exe-fake-3"); !woke || err != nil {
		t.Fatalf("continue exe-fake-3: %v, %v", woke, err)
	}
	if !tmuxHasOn(tmuxSocket, "exe-fake-3") {
		t.Fatal("exe-fake-3 did not continue on exe's server")
	}
	last = s.noteAgentSessions(agents, boot, last)

	// the old server ends while the pass watches: no server there is how
	// a host going down looks, so 2 stays noted, and is not stopped
	end(tmuxOldSocket)
	last = s.noteAgentSessions(agents, boot, last)
	note, _ = readLiveNote(last)
	if !slices.ContainsFunc(note.Sessions["fake"], func(n agentNote) bool { return n.Name == "exe-fake-2" && n.Socket == tmuxOldSocket }) ||
		note.Servers[tmuxOldSocket] != oldID {
		t.Fatalf("the note dropped the old server's session: %+v", note)
	}
	if got := stopped(); got != "" {
		t.Fatalf("stopped %q while the pass watched", got)
	}
	s.checkOldTmux(agents)
	if tmuxOldDone.Load() {
		t.Fatal("the old server was let go while the note still holds a session there")
	}

	// a window about to open takes 2 in; 3 and 4 run on
	s.noteLostSessions(agents, boot, true)
	if got := stopped(); got != "exe-fake-2" {
		t.Fatalf("stopped %q, want exe-fake-2", got)
	}
	for _, st := range s.stoppedSessions(a) {
		if st.Why != stoppedTmux {
			t.Fatalf("%s stopped for %q, want its tmux server", st.Name, st.Why)
		}
	}
	if got := names(s.agentSessions(a)); got != "exe-fake,exe-fake-3,exe-fake-4" {
		t.Fatalf("live %q after the old server ended", got)
	}

	// the pass after, with a new session to note, keeps 2 out of the note
	if err := s.newAgentSession(a, "exe-fake-6"); err != nil {
		t.Fatal(err)
	}
	last = s.noteAgentSessions(agents, boot, last)
	note, _ = readLiveNote(last)
	if slices.ContainsFunc(note.Sessions["fake"], func(n agentNote) bool { return n.Name == "exe-fake-2" }) || note.Servers[tmuxOldSocket] != "" {
		t.Fatalf("the pass brought the session taken in back into the note: %+v", note)
	}

	// the old server holds nothing of exe's now: it is asked no more
	s.checkOldTmux(agents)
	if !tmuxOldDone.Load() || !slices.Equal(tmuxSockets(), []string{tmuxSocket}) {
		t.Fatalf("still asking %v", tmuxSockets())
	}
}

// exe's own server refuses kill-server, its abbreviations too, from the
// first session that starts it: a detached one, or a window's (-A). Only
// the one in /tmp: a scratch daemon's, in a TMUX_TMPDIR of its own, can
// still be ended by its cleanup.
func TestTmuxGuardLive(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux on this host")
	}
	t.Setenv("TMUX_TMPDIR", "")
	tmuxSocket = fmt.Sprintf("exe-test-guard-%d", os.Getpid())
	tmuxGuard = true
	lift := func() {
		for i := 90; i < 94; i++ {
			tmuxCmd("set-option", "-su", fmt.Sprintf("command-alias[%d]", i)).Run()
		}
		tmuxCmd("kill-server").Run()
	}
	defer func() { tmuxGuard = false; lift(); tmuxSocket = testTmuxNone }()

	bin := t.TempDir()
	cli := filepath.Join(bin, "fakecli")
	os.WriteFile(cli, []byte("#!/bin/sh\nexec sleep 600\n"), 0o755)
	a := hostAgent{app: "fake", bin: cli, title: "Fake", session: "exe-fake"}
	s := &Server{StateDir: t.TempDir()}
	refused := func() {
		t.Helper()
		for _, c := range []string{"kill-server", "kill-serve", "kill-serv", "kill-ser"} {
			out, err := tmuxCmd(c).CombinedOutput()
			if err == nil || !strings.Contains(string(out), "REFUSED kill-server") {
				t.Fatalf("%s: %v %q, want the refusal", c, err, out)
			}
		}
		if id, _ := tmuxServerID(); id == "" {
			t.Fatal("the server ended")
		}
	}

	if err := s.newAgentSession(a, "exe-fake-2"); err != nil {
		t.Fatal(err)
	}
	refused()
	lift()

	sh, _, err := s.startAgent(a, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	go io.Copy(io.Discard, sh)
	defer sh.Close()
	for end := time.Now().Add(3 * time.Second); sh.Current() != "exe-fake" && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
	if sh.Current() != "exe-fake" {
		t.Fatal("the window did not attach to exe-fake")
	}
	refused()

	// a scratch daemon's server, in a folder of its own: no refusal
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	if err := s.newAgentSession(a, "exe-fake-3"); err != nil {
		t.Fatal(err)
	}
	if out, err := tmuxCmd("kill-server").CombinedOutput(); err != nil {
		t.Fatalf("kill-server on a scratch folder's server: %v %s", err, out)
	}
	if tmuxHasOn(tmuxSocket, "exe-fake-3") {
		t.Fatal("the scratch folder's server still runs")
	}
	t.Setenv("TMUX_TMPDIR", "")
}

// A TMUX_TMPDIR that names no folder turns sessions off rather than
// letting tmux use the one in /tmp; and no socket name is no server.
func TestTmuxNoFallback(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("no tmux on this host")
	}
	if tmuxOn("", "list-sessions") != nil {
		t.Fatal("a command with no socket name")
	}
	t.Setenv("TMUX_TMPDIR", t.TempDir())
	if !tmuxHere() {
		t.Fatal("no tmux with a TMUX_TMPDIR that is there")
	}
	t.Setenv("TMUX_TMPDIR", filepath.Join(t.TempDir(), "missing"))
	if tmuxHere() || tmuxCmd("kill-server") != nil {
		t.Fatal("tmux with a TMUX_TMPDIR that is not there")
	}
}

// A note from before exe had a server of its own is read as the old
// server's, sessions and all.
func TestReadLiveNoteLegacy(t *testing.T) {
	defer func(old string) { tmuxOldSocket = old }(tmuxOldSocket)
	tmuxOldSocket = "default"
	note, ok := readLiveNote([]byte(`{"boot":"b","server":"12:34","sessions":{"claude":[{"name":"exe-claude-2","number":2,"created":1}]}}`))
	if !ok || note.Server != "" || len(note.Servers) != 1 || note.Servers["default"] != "12:34" ||
		note.Sessions["claude"][0].Socket != "default" {
		t.Fatalf("legacy note read as %+v", note)
	}
	note, _ = readLiveNote([]byte(`{"boot":"b","servers":{"exe":"5:6"},"sessions":{"claude":[{"name":"exe-claude-3","number":3,"socket":"exe"}]}}`))
	if note.Servers["exe"] != "5:6" || len(note.Servers) != 1 || note.Sessions["claude"][0].Socket != "exe" {
		t.Fatalf("note read as %+v", note)
	}
}
