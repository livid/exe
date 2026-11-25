package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// hostShell is an interactive shell on a local pseudo-terminal. Close ends
// the session and reaps the shell process.
type hostShell interface {
	io.ReadWriteCloser
	Resize(cols, rows int)
}

// agentShell is an agent window's pty: a tmux client the window's
// session column moves between the agent's sessions (agentsessions.go).
// Current names the session the client shows, "" when it is no tmux
// client; Switch moves it to another session of the agent's. Scroll
// moves the window's view through the pane's tmux history for the
// browser's wheel: back that many lines for lines > 0, forward for < 0,
// and back to the live screen for 0.
type agentShell interface {
	hostShell
	Current() string
	Switch(session string) error
	Scroll(lines int) error
}

// termPingEvery is how often handleHostTerminal pings a window's link,
// and termPongWait how long a ping may go unanswered before the link
// counts as dead. The browser's own pulse runs a little faster (25 s),
// so a live link sees traffic both ways within the minute. Variables
// so a test can hurry them.
var (
	termPingEvery = 30 * time.Second
	termPongWait  = 15 * time.Second
)

// tmuxSocket names the tmux server the agent and Terminal sessions start
// on, as tmux's -L does: "exe", a server of exe's own; another name in
// tests, so they never touch it. Until 2026-11-22 the sessions ran on
// the user's default server, and any tmux command that missed its own
// server landed there: twice a scratch script's `TMUX_TMPDIR=<missing
// folder> tmux kill-server` ended every session at once.
var tmuxSocket = "exe"

// tmuxOldSocket names the server the sessions ran on before exe had one
// of its own — the user's default — and "" where there is none to ask
// (tests). A session started there keeps running there, listed with the
// rest and reached on its own server (tmuxSocketOf), until it ends or is
// put away; continued, it starts on tmuxSocket. tmuxOldDone is set once
// that server holds none of exe's sessions (checkOldTmux): from then on
// it is not asked at all.
var (
	tmuxOldSocket = "default"
	tmuxOldDone   atomic.Bool
)

// tmuxGuard makes the server tmuxSocket names refuse kill-server, set as
// each session starts there (tmuxGuardArgs) — on the server in /tmp
// alone, with no TMUX_TMPDIR: that is the one a tmux command that misses
// its own server falls back to. A scratch daemon, given a TMUX_TMPDIR of
// its own, keeps a server its cleanup can end. Off in tests, which end
// their own servers.
var tmuxGuard = true

// tmuxRefusal is what kill-server, and the abbreviations tmux would take
// for it, run instead on exe's server: has-session on a name no session
// has, so the command fails with this as its message. A target holds no
// colon or full stop.
const tmuxRefusal = "has-session -t '=REFUSED kill-server on the exe tmux server - it holds every agent and Terminal session'"

// tmuxGuardArgs are the commands that set the refusal, to follow a
// new-session on exe's server: tmux keeps them for the life of the
// server, and only this daemon starts it.
func tmuxGuardArgs() []string {
	var args []string
	for i, name := range []string{"kill-server", "kill-serve", "kill-serv", "kill-ser"} {
		args = append(args, ";", "set-option", "-s", fmt.Sprintf("command-alias[%d]", 90+i), name+"="+tmuxRefusal)
	}
	return args
}

// tmuxTmpdirWarn says once that TMUX_TMPDIR names no folder.
var tmuxTmpdirWarn sync.Once

// tmuxOn is a tmux command on the server socket names (-L), nil without
// tmux on PATH — or with a TMUX_TMPDIR that names no folder: tmux would
// quietly use /tmp then, which is where the real sessions are, and a
// scratch daemon started that way would take them for its own. No name
// is no server: the user's default server is "default", said outright.
// A new-session on exe's server sets the kill-server refusal too.
func tmuxOn(socket string, args ...string) *exec.Cmd {
	if socket == "" {
		return nil
	}
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		return nil
	}
	if dir := os.Getenv("TMUX_TMPDIR"); dir != "" {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			tmuxTmpdirWarn.Do(func() {
				log.Printf("tmux: TMUX_TMPDIR=%s is not a folder; sessions are off, as tmux would use the one in /tmp instead", dir)
			})
			return nil
		}
	}
	if tmuxGuard && socket == tmuxSocket && os.Getenv("TMUX_TMPDIR") == "" && len(args) > 0 && args[0] == "new-session" {
		args = append(args, tmuxGuardArgs()...)
	}
	cmd := exec.Command(tmux, append([]string{"-L", socket}, args...)...)
	cmd.Env = withoutTMUX(os.Environ())
	return cmd
}

// tmuxCmd is a tmux command on exe's server (tmuxSocket), where every
// session starts; nil without tmux (tmuxOn).
func tmuxCmd(args ...string) *exec.Cmd {
	return tmuxOn(tmuxSocket, args...)
}

// tmuxHere says whether sessions can run on this host: tmux is on PATH,
// and TMUX_TMPDIR names a folder when it is set.
func tmuxHere() bool { return tmuxCmd() != nil }

// tmuxSockets is the servers the sessions may be on: exe's own, and the
// old one while it may still hold some.
func tmuxSockets() []string {
	if tmuxOldAsked() {
		return []string{tmuxSocket, tmuxOldSocket}
	}
	return []string{tmuxSocket}
}

// tmuxOldAsked says whether the old server may still hold sessions.
func tmuxOldAsked() bool {
	return tmuxOldSocket != "" && tmuxOldSocket != tmuxSocket && !tmuxOldDone.Load()
}

// tmuxHasOn says whether the server socket names has the session.
func tmuxHasOn(socket, name string) bool {
	cmd := tmuxOn(socket, "has-session", "-t", "="+name)
	return cmd != nil && cmd.Run() == nil
}

// tmuxHas says whether any of the sessions' servers has the session.
func tmuxHas(name string) bool {
	return slices.ContainsFunc(tmuxSockets(), func(socket string) bool { return tmuxHasOn(socket, name) })
}

// tmuxSocketOf names the server that has the session: the old one for a
// session still running there, else exe's own, where it would start.
func tmuxSocketOf(name string) string {
	if tmuxOldAsked() && !tmuxHasOn(tmuxSocket, name) && tmuxHasOn(tmuxOldSocket, name) {
		return tmuxOldSocket
	}
	return tmuxSocket
}

// tmuxFor is a tmux command on the server that has the session.
func tmuxFor(name string, args ...string) *exec.Cmd {
	return tmuxOn(tmuxSocketOf(name), args...)
}

// tmuxEach runs one listing on each of the sessions' servers and joins
// what they print; an error only when none answered, which is also how
// it looks with no server running.
func tmuxEach(args ...string) (string, error) {
	var out strings.Builder
	var last error = errNoTmux
	answered := false
	for _, socket := range tmuxSockets() {
		cmd := tmuxOn(socket, args...)
		if cmd == nil {
			return "", errNoTmux
		}
		b, err := cmd.Output()
		if err != nil {
			last = err
			continue
		}
		answered = true
		out.Write(b)
		if len(b) > 0 && b[len(b)-1] != '\n' {
			out.WriteByte('\n')
		}
	}
	if !answered {
		return "", last
	}
	return out.String(), nil
}

// withoutTMUX is env less TMUX and TMUX_PANE. A daemon started inside
// tmux (a scratch one, run from an agent's session) has them, and tmux
// follows $TMUX to that server's socket whatever TMUX_TMPDIR says — so
// the commands that set their own environment and those that do not
// would talk to two servers — and refuses an attach there as nesting.
func withoutTMUX(env []string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, "TMUX=") && !strings.HasPrefix(kv, "TMUX_PANE=") {
			out = append(out, kv)
		}
	}
	return out
}

// hostAgent is an agent CLI the desktop opens in a window of its own: app
// is the ?app= value the browser sends, bin the command name, title the
// name shown to people, and session the tmux session that keeps the
// conversation alive between windows. homeDirs are extra per-user install
// locations (relative to $HOME) beyond the usual ones cliPath checks.
// statusLine marks a CLI with a status-line hook the window's status line
// can draw the session's figures from; openaiUsage one that runs on the
// ChatGPT sign-in, whose window's status line shows the subscription's
// usage windows instead (both agentstatus.go). notify marks Codex, which
// has no such hook but runs a notify command at the end of each turn and
// takes the terminal title and bell settings the session column reads
// (codexArgs, agentstatus.go).
type hostAgent struct {
	app, bin, title, session        string
	homeDirs                        []string
	statusLine, openaiUsage, notify bool
	// wheel is how many lines the CLI's own transcript moves for one
	// mouse wheel report, for a CLI that keeps its history in its own
	// alternate screen without asking for the mouse (unixShell.Scroll);
	// 0 for one that does not
	wheel int
}

var hostAgents = map[string]hostAgent{
	"claude": {app: "claude", bin: "claude", title: "Claude Code", session: "exe-claude",
		homeDirs: []string{filepath.Join(".claude", "local")}, statusLine: true},
	"codex": {app: "codex", bin: "codex", title: "Codex", session: "exe-codex", openaiUsage: true, notify: true, wheel: 3},
}

// AgentRunner is the exe binary an agent's CLI runs under, as the job of
// a shell would (`exe fg-job`, jobctl): the session has no shell to bring
// the CLI back after Ctrl+Z. main sets it to its own path; empty — in
// tests, in another program — runs the CLI by itself.
var AgentRunner string

// agentPath finds an agent's CLI on this host, "" when it is not installed.
func agentPath(a hostAgent) string { return cliPath(a.bin, a.homeDirs...) }

// claudePath finds the Claude Code CLI.
func claudePath() string { return agentPath(hostAgents["claude"]) }

// cliPath finds a CLI by name. The daemon often runs with a slim PATH
// (Supervisor, launchd), so when LookPath misses the usual install
// locations are checked directly: the per-user ones first — ~/.local/bin,
// any homeDirs, bun and npm's own global prefix, then every nvm node
// version's bin, newest first (npm -g installs land there; the shim needs
// the node beside it, which cliEnv puts on PATH) — then /usr/local/bin and
// Homebrew.
func cliPath(name string, homeDirs ...string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	var dirs []string
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
		for _, d := range homeDirs {
			dirs = append(dirs, filepath.Join(home, d))
		}
		dirs = append(dirs, filepath.Join(home, ".bun", "bin"), filepath.Join(home, ".npm-global", "bin"))
		if nvm, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin")); len(nvm) > 0 {
			sort.Sort(sort.Reverse(sort.StringSlice(nvm))) // v24 before v22 (string order: fine for two-digit majors)
			dirs = append(dirs, nvm...)
		}
	}
	dirs = append(dirs, "/usr/local/bin", "/opt/homebrew/bin")
	for _, d := range dirs {
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// agentProjectDir picks an agent's working directory: the exe checkout
// when this host carries one, the shared Workspace folder otherwise.
func (s *Server) agentProjectDir() string {
	if st, err := os.Stat("/www/exe"); err == nil && st.IsDir() {
		return "/www/exe"
	}
	return s.workspaceDir()
}

// cliPATH is the daemon's PATH with the CLI's own directory in front —
// the CLI's subshells inherit it, the daemon's PATH may not carry the
// user-level install location, and an npm shim (codex under nvm) needs
// the node beside it.
func cliPATH(bin string) string {
	path := os.Getenv("PATH")
	dir := filepath.Dir(bin)
	for _, p := range filepath.SplitList(path) {
		if p == dir {
			return path
		}
	}
	if path == "" {
		return dir
	}
	return dir + string(os.PathListSeparator) + path
}

// cliEnv is the daemon's environment with TERM set, PATH as cliPATH and
// no TMUX (withoutTMUX).
func cliEnv(bin string) []string {
	env := []string{"TERM=xterm-256color", "PATH=" + cliPATH(bin)}
	for _, kv := range withoutTMUX(os.Environ()) {
		if !strings.HasPrefix(kv, "PATH=") && !strings.HasPrefix(kv, "TERM=") {
			env = append(env, kv)
		}
	}
	return env
}

// shQuote single-quotes s for a shell command line — sh, bash, zsh and
// fish all read '…' literally and all accept '\” for a quote inside.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// termQuerySize is the cols×rows a window asks its link to start at
// (?cols=&rows=), else 80×24. A client attaching to a shared tmux
// session becomes the one tmux sizes the session to, so one that came
// in at 80×24 would jump the pane to that and back on every other
// window of it — each reload, each reconnect.
func termQuerySize(r *http.Request) (int, int) {
	cols, _ := strconv.Atoi(r.URL.Query().Get("cols"))
	rows, _ := strconv.Atoi(r.URL.Query().Get("rows"))
	if cols < 2 || cols > 1000 || rows < 2 || rows > 1000 {
		return 80, 24
	}
	return cols, rows
}

// handleHostTerminal bridges a browser WebSocket to a login shell on the
// host itself — the desktop's Terminal window. Same wire protocol as the
// VM terminal: binary frames carry terminal bytes both ways, text frames
// carry control messages ({"resize":[cols,rows]}). ?app=claude or
// ?app=codex runs that agent's CLI instead of a shell — the desktop's
// Claude Code and Codex icons (hostAgents); an agent window also gets
// text frames the other way for its status line (agentstatus.go):
// {"status":…} with the session's figures from Claude Code's status-line
// hook, {"usage":…} with the ChatGPT subscription's usage windows for
// Codex; and for its session column (agentsessions.go)
// {"sessions":[…],"current":…}, the agent's tmux sessions and the one the
// window shows — the session it showed last, whichever browser that was
// (lastAgentSession). The window sends {"switch":"exe-claude-2"} to move to
// another, {"new":true} to start one, {"archive":"exe-claude-2"} to
// end one, {"put_away":"exe-claude-2"} to end one and keep its row,
// stopped, for a click to continue (agentColumn.putAway) and, for Codex, {"resume":"<thread id>"} to continue a thread
// started elsewhere in a session of its own (the frames also carry
// "threads", those threads — codexthreads.go). A row "stopped" is a
// session a restart of the host ended: a switch to it continues it, and
// {"wake_all":true} continues every one a restart ended (agentrestart.go). What goes
// wrong comes back as {"error":…}. {"scroll":n} is
// the window's wheel: the daemon scrolls the pane's tmux history
// (unixShell.Scroll) — the browser terminal cannot, as tmux draws in
// its alternate screen, which keeps no scrollback. {"ping":t} is the
// window's pulse, answered {"pong":t}: the answer is how the browser
// tells a live link from one that died under it — a laptop back from
// sleep, a tunnel that came and went — while its socket still says
// open; the daemon's side of that pulse is the WebSocket ping below.
// The link's close says why it ended, and an agent window reads its
// reason (close 1000): "session ended" is final — the agent's last
// session is gone, the CLI exited or Archive took it — while "detached"
// means the sessions live on without this client (the CLI in the
// session on screen exited and others remain; a hang-up by hand) and
// the window reconnects to them.
// ?cmd=<command line> runs that one command in a login shell — the desktop
// menu's "terminal <command>" shortcut to a CLI tool; the session ends
// with the command. ?term=<n> attaches to Terminal number n's tmux
// session (termsessions.go), started by POST /v1/host/terminals: the
// link's close says "detached" while the session lives on, "closed"
// when a close box ended it and "session ended" when its shell exited —
// or at once, without a client, when there is no such session. The
// wheel's {"scroll":n} works there as in an agent window. With neither,
// the window is a one-off shell that ends with its link. ?cols= and
// ?rows= are the window's size, which the link starts at (termQuerySize).
func (s *Server) handleHostTerminal(w http.ResponseWriter, r *http.Request) {
	var sh hostShell
	var err error
	var agent *hostAgent
	var ash agentShell
	var session string // the agent session the window opens on
	var termName string
	cols, rows := termQuerySize(r)
	if app := r.URL.Query().Get("app"); app != "" {
		a, ok := hostAgents[app]
		if !ok {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("unknown app %q", app))
			return
		}
		if ash, session, err = s.startAgent(a, cols, rows); err == nil {
			sh = ash
		}
		agent = &a
	} else if t := r.URL.Query().Get("term"); t != "" {
		n := termSessionNumber(termSessionPrefix + t)
		if n == 0 {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("not a Terminal number: %q", t))
			return
		}
		termName = termSessionName(n)
		if !s.termAlive(termName) {
			// a window restored from a layout, or reconnecting, to a
			// session gone meanwhile: the close says why, and the
			// window never sees tmux's own complaint
			c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"*"}})
			if err == nil {
				c.Close(websocket.StatusNormalClosure, s.termEndReason(termName))
			}
			return
		}
		sh, err = startTermClient(termName, cols, rows)
	} else {
		sh, err = startHostShell(r.URL.Query().Get("cmd"), cols, rows)
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"*"}})
	if err != nil {
		sh.Close()
		return
	}
	c.SetReadLimit(1 << 20)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer sh.Close()
	defer c.CloseNow()
	// the session ending ends the socket (conns.go): the tmux client
	// detaches with it, the session stays
	go signOutWatch(r, ctx, cancel, c)

	out := &wsWriter{ctx: ctx, c: c}
	var col *agentColumn
	if agent != nil {
		col = newAgentColumn(s, *agent, ash, session, out)
	}
	go func() {
		io.Copy(out, sh) // pty output → browser; EOF when the shell exits
		// an agent window's tmux client can be gone with its sessions
		// still there: it detached, and the window comes back to them
		reason := "session ended"
		if agent != nil && len(s.agentSessions(*agent)) > 0 {
			reason = "detached"
		} else if termName != "" {
			reason = s.termEndReason(termName)
		}
		if col != nil {
			// Archive of the agent's last session ends the client with it:
			// the link stays up until what the session gave back is sent
			col.waitArchived()
		}
		c.Close(websocket.StatusNormalClosure, reason)
		cancel()
	}()
	// the link's pulse, the daemon's side: a ping every termPingEvery,
	// which the browser answers itself, with no script of the page's run
	// — a tab in the background, its timers throttled to one a minute,
	// answers as fast as the one in front. One unanswered for
	// termPongWait ends the link, and with it the tmux client, which
	// would otherwise sit attached until TCP gave the link up: a quarter
	// of an hour with output pending, the window's own reconnect
	// attached beside it the whole time. A blocked write holds the
	// frame lock the ping waits for, so a peer that stopped reading ends
	// the same way; cancelling the context frees the write.
	go func() {
		t := time.NewTicker(termPingEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			pctx, pcancel := context.WithTimeout(ctx, termPongWait)
			err := c.Ping(pctx)
			pcancel()
			if err != nil {
				cancel()
				return
			}
		}
	}()
	if col != nil {
		go col.follow(ctx)
		if agent.statusLine {
			go pushAgentStatus(ctx, out, col.statusFile)
		}
		if agent.openaiUsage {
			go pushOpenAIUsage(ctx, out, s.codexUsage, openaiUsageEvery)
		}
	}

	for {
		typ, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		switch typ {
		case websocket.MessageBinary:
			if _, err := sh.Write(data); err != nil {
				return
			}
			if col != nil && personInput(data) {
				s.noteAgentInput(col.current(), time.Now()) // someone is at this session: its turn end needs no push
			}
		case websocket.MessageText:
			var msg struct {
				Resize  []int           `json:"resize"`
				Switch  string          `json:"switch"`
				New     bool            `json:"new"`
				Dir     string          `json:"dir"`    // with new: the folder the session opens in (agentColumn.openIn)
				Prompt  string          `json:"prompt"` // with new: the initial task, passed as one CLI argument
				Archive string          `json:"archive"`
				PutAway string          `json:"put_away"`
				Resume  string          `json:"resume"`
				WakeAll bool            `json:"wake_all"`
				Scroll  *int            `json:"scroll"` // 0 means back to the live screen, so nil tells absent
				Ping    json.RawMessage `json:"ping"`   // echoed as is: the browser's stamp, not the daemon's business
			}
			if json.Unmarshal(data, &msg) != nil {
				continue
			}
			if len(msg.Ping) > 0 {
				if out.WriteText([]byte(`{"pong":`+string(msg.Ping)+`}`)) != nil {
					return
				}
			}
			if len(msg.Resize) == 2 {
				sh.Resize(msg.Resize[0], msg.Resize[1])
			}
			if sc, ok := sh.(interface{ Scroll(int) error }); ok && msg.Scroll != nil {
				// a failed scroll is not worth a toast on every wheel
				// notch; the window simply stays where it is
				sc.Scroll(*msg.Scroll)
			}
			if col == nil || (msg.Switch == "" && !msg.New && msg.Archive == "" && msg.PutAway == "" && msg.Resume == "" && !msg.WakeAll) {
				continue
			}
			if msg.WakeAll {
				col.wakeAll()
				continue
			}
			var err error
			switch {
			case msg.Switch != "":
				err = col.switchTo(msg.Switch)
			case msg.Archive != "":
				err = col.archive(msg.Archive)
			case msg.PutAway != "":
				err = col.putAway(msg.PutAway)
			case msg.Resume != "":
				err = col.resume(msg.Resume)
			default:
				err = col.openTask(msg.Dir, msg.Prompt)
			}
			if err != nil {
				b, _ := json.Marshal(map[string]string{"error": err.Error()})
				out.WriteText(b)
			}
		}
	}
}
