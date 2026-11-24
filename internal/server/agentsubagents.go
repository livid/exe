package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// A Claude Code session can end its turn while subagents it started in
// the background still work. The Stop hook writes "done", and the column
// marked the row with the bell, as if the session waited for the person;
// it waits for its subagents, and starts a turn of its own as each one
// stops. The column marks such a row with the hollow green dot and the
// number of subagents still at work instead (agentSession.Subagents).
//
// The CLI keeps a file for each subagent beside the conversation,
// <conversation>/subagents/agent-<id>.meta.json: written when the
// subagent starts — its kind, what it was asked, how it was started, how
// deep it is — and written again with "finished":true when it ends by
// itself. One stopped before its end (TaskStop, the person) never gets
// the word, and neither does one whose CLI quit under it. The
// conversation says the first: the moment a subagent stops, done or not,
// a notice naming its id is queued for the session ("<task-notification>
// <task-id>id</task-id> … <status>killed</status>"), which claudeTrailLine
// keeps (agentTurn.stops). So a subagent still runs when its file
//
//   - says it was started in the background, by the session itself:
//     depth 1 (a subagent's own subagents report to it, not to the
//     session; a foreground one runs inside an open turn, which the
//     green dot already says);
//   - has no "finished";
//   - was written since the session's tmux session began: one from
//     before belongs to a CLI that is gone, a restart of the host's;
//   - and has no stop notice, or has written to its own transcript since
//     the last one: the session can send a stopped subagent a message,
//     and it runs again.

// agentSubagent is one subagent at work: its kind ("Explore",
// "general-purpose", an agent of the person's own) and what it was asked.
type agentSubagent struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

// subagentResumeMargin: the last line a stopped subagent writes to its
// own transcript and the notice of its stop are a few milliseconds apart,
// and file times are read in whole seconds here, so its transcript must
// have moved on by more than this to count as running again.
const subagentResumeMargin = 3

// subagentMeta is the part of a subagent's meta file the column reads.
type subagentMeta struct {
	AgentType    string `json:"agentType"`
	Description  string `json:"description"`
	RequestShape string `json:"requestShape"`
	SpawnDepth   int    `json:"spawnDepth"`
	Finished     bool   `json:"finished"`
}

// The column asks every two seconds, and a session that ran many
// subagents keeps all their files: each is read again only when its time
// or size has changed.
type subagentMetaRead struct {
	mod  time.Time
	size int64
	meta subagentMeta
	ok   bool
}

var subagentMetas sync.Map // path → subagentMetaRead

func readSubagentMeta(path string, info os.FileInfo) (subagentMeta, bool) {
	if v, ok := subagentMetas.Load(path); ok {
		if r := v.(subagentMetaRead); r.mod.Equal(info.ModTime()) && r.size == info.Size() {
			return r.meta, r.ok
		}
	}
	r := subagentMetaRead{mod: info.ModTime(), size: info.Size()}
	if b, err := os.ReadFile(path); err == nil {
		r.ok = json.Unmarshal(b, &r.meta) == nil
	}
	subagentMetas.Store(path, r)
	return r.meta, r.ok
}

// claudeSubagents lists the subagents of a Claude Code session that are
// still at work, the first started first; none when its conversation is
// not known.
func (s *Server) claudeSubagents(a hostAgent, ss agentSession) []agentSubagent {
	path := claudeTrailPath(s.agentStatusFile(a, ss.Name))
	if path == "" {
		return nil
	}
	return claudeRunningSubagents(path, ss.Created)
}

// claudeRunningSubagents reads the subagent files beside a conversation's
// transcript and keeps those still at work, by the rules above. since is
// when the session's tmux session began, Unix seconds (0: not known).
func claudeRunningSubagents(transcript string, since int64) []agentSubagent {
	dir := filepath.Join(strings.TrimSuffix(transcript, ".jsonl"), "subagents")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type run struct {
		id    string
		start time.Time
		sub   agentSubagent
	}
	var runs []run
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".meta.json")
		if !ok || !strings.HasPrefix(name, "agent-") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().Unix() < since {
			continue
		}
		m, ok := readSubagentMeta(filepath.Join(dir, e.Name()), info)
		if !ok || m.Finished || m.RequestShape != "background" || m.SpawnDepth > 1 {
			continue
		}
		runs = append(runs, run{strings.TrimPrefix(name, "agent-"), info.ModTime(), agentSubagent{Type: m.AgentType, Description: m.Description}})
	}
	if len(runs) == 0 {
		return nil
	}
	stops := agentTrailOf(transcript, claudeTrailLine).stops
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].start.Before(runs[j].start) })
	var subs []agentSubagent
	for _, r := range runs {
		if at, ok := stops[r.id]; ok {
			st, err := os.Stat(filepath.Join(dir, "agent-"+r.id+".jsonl"))
			if err != nil || st.ModTime().Unix() <= at+subagentResumeMargin {
				continue
			}
		}
		subs = append(subs, r.sub)
	}
	return subs
}
