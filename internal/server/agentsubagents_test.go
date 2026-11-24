package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// subagentFixture writes a subagent's meta file and transcript beside a
// conversation, each with its own time.
func subagentFixture(t *testing.T, transcript, id string, meta map[string]any, started, wrote time.Time) {
	t.Helper()
	dir := filepath.Join(transcript[:len(transcript)-len(".jsonl")], "subagents")
	os.MkdirAll(dir, 0o755)
	b, _ := json.Marshal(meta)
	m := filepath.Join(dir, "agent-"+id+".meta.json")
	l := filepath.Join(dir, "agent-"+id+".jsonl")
	if err := os.WriteFile(m, b, 0o644); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(l, []byte("{}\n"), 0o644)
	os.Chtimes(m, started, started)
	os.Chtimes(l, wrote, wrote)
}

func stopNotice(kind, ts, id string) string {
	text := `<task-notification>\n<task-id>` + id + `</task-id>\n<tool-use-id>toolu_x</tool-use-id>\n<status>killed</status>\n</task-notification>`
	switch kind {
	case "enqueue", "remove":
		return `{"type":"queue-operation","operation":"` + kind + `","timestamp":"` + ts + `","sessionId":"s","content":"` + text + `"}`
	case "prompt":
		return claudeUserLine(ts, "task-notification", `"`+text+`"`)
	}
	// the CLI's own record of a request it sent, which quotes the notice
	return `{"type":"api-request-blob","blob":{"messages":[{"role":"user","content":"{\"type\":\"queue-operation\",\"operation\":\"enqueue\"} ` + text + `"}]}}`
}

// A subagent is at work when its meta file says it was started in the
// background by the session, has no "finished", was written since the
// tmux session began, and has no stop notice it has not written past.
func TestClaudeRunningSubagents(t *testing.T) {
	dir := t.TempDir()
	transcript := filepath.Join(dir, "abc.jsonl")
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	stamp := func(d time.Duration) string { return ago(d).UTC().Format(time.RFC3339Nano) }
	since := ago(10 * time.Minute).Unix()
	bg := func(kind, what string, extra ...any) map[string]any {
		m := map[string]any{"agentType": kind, "description": what, "requestShape": "background", "spawnDepth": 1}
		for i := 0; i+1 < len(extra); i += 2 {
			m[extra[i].(string)] = extra[i+1]
		}
		return m
	}
	if got := claudeRunningSubagents(transcript, since); got != nil {
		t.Fatalf("no subagents folder: got %+v", got)
	}
	subagentFixture(t, transcript, "run1", bg("Explore", "Find where trades are signed"), ago(5*time.Minute), ago(time.Second))
	subagentFixture(t, transcript, "run0", bg("general-purpose", "Check the RSI maths"), ago(7*time.Minute), ago(30*time.Second))
	subagentFixture(t, transcript, "done1", bg("Explore", "done", "finished", true), ago(8*time.Minute), ago(6*time.Minute))
	subagentFixture(t, transcript, "fg1", bg("Explore", "foreground", "requestShape", "foreground"), ago(3*time.Minute), ago(3*time.Minute))
	subagentFixture(t, transcript, "deep1", bg("Explore", "a subagent's own", "spawnDepth", 2), ago(4*time.Minute), ago(time.Second))
	subagentFixture(t, transcript, "old1", bg("Explore", "from a CLI that is gone"), ago(20*time.Minute), ago(20*time.Minute))
	subagentFixture(t, transcript, "killed1", bg("Explore", "stopped by hand"), ago(6*time.Minute), ago(2*time.Minute))
	subagentFixture(t, transcript, "killed2", bg("Explore", "stopped, then its prompt"), ago(6*time.Minute), ago(150*time.Second))
	subagentFixture(t, transcript, "back1", bg("Plan", "sent a message after it stopped"), ago(6*time.Minute+30*time.Second), ago(time.Minute))
	writeLines(t, transcript,
		claudeUserLine(stamp(9*time.Minute), "human", `"audit the Solana app"`),
		stopNotice("enqueue", stamp(2*time.Minute), "killed1"),
		stopNotice("prompt", stamp(150*time.Second), "killed2"),
		stopNotice("enqueue", stamp(4*time.Minute), "back1"),
		// neither of these stops run1: a queue entry taken out, and a
		// request record quoting a notice
		stopNotice("remove", stamp(30*time.Second), "run1"),
		stopNotice("blob", stamp(30*time.Second), "run1"),
	)
	want := []agentSubagent{
		{Type: "general-purpose", Description: "Check the RSI maths"},
		{Type: "Plan", Description: "sent a message after it stopped"},
		{Type: "Explore", Description: "Find where trades are signed"},
	}
	if got := claudeRunningSubagents(transcript, since); !reflect.DeepEqual(got, want) {
		t.Errorf("running = %+v\nwant %+v", got, want)
	}
	// the file is read again only when it changes: run1 finishes
	subagentFixture(t, transcript, "run1", bg("Explore", "Find where trades are signed", "finished", true), ago(5*time.Minute+time.Second), ago(time.Second))
	if got := claudeRunningSubagents(transcript, since); len(got) != 2 {
		t.Errorf("after run1 finished: %+v", got)
	}
	// a stop notice arrives for back1 after its last write
	writeLines(t, transcript, stopNotice("enqueue", stamp(0), "back1"))
	if got := claudeRunningSubagents(transcript, since); !reflect.DeepEqual(got, want[:1]) {
		t.Errorf("after back1 stopped again: %+v", got)
	}
}

// A finished turn with subagents still out waits for them, not for the
// person: no Wants, and the subagents on the row. A question waits for
// the person whatever runs.
func TestMarkAgentStatesSubagents(t *testing.T) {
	s := &Server{StateDir: t.TempDir()}
	a := hostAgents["claude"]
	os.MkdirAll(filepath.Join(s.StateDir, "agents"), 0o755)
	now := time.Now()
	for _, c := range []struct{ name, word string }{{"exe-claude-2", "done"}, {"exe-claude-3", "waiting"}, {"exe-claude-4", "done"}} {
		transcript := filepath.Join(s.StateDir, c.name+".jsonl")
		writeLines(t, transcript, claudeUserLine(now.Add(-time.Minute).UTC().Format(time.RFC3339Nano), "human", `"go"`))
		b, _ := json.Marshal(map[string]string{"session_id": c.name, "transcript_path": transcript})
		os.WriteFile(s.agentStatusFile(a, c.name), b, 0o644)
		os.WriteFile(s.agentStateFile(a, c.name), []byte(c.word), 0o644)
		if c.name != "exe-claude-4" {
			subagentFixture(t, transcript, "x"+c.name[len(c.name)-1:], map[string]any{"agentType": "Explore", "description": "look", "requestShape": "background", "spawnDepth": 1}, now.Add(-30*time.Second), now)
		}
	}
	created := now.Add(-time.Hour).Unix()
	list := []agentSession{{Name: "exe-claude-2", Created: created}, {Name: "exe-claude-3", Created: created}, {Name: "exe-claude-4", Created: created}}
	s.markAgentStates(a, list)
	if l := list[0]; l.Wants || l.State != "done" || !reflect.DeepEqual(l.Subagents, []agentSubagent{{Type: "Explore", Description: "look"}}) {
		t.Errorf("done with a subagent out: %+v", l)
	}
	if l := list[1]; !l.Wants || l.Subagents != nil {
		t.Errorf("a question with a subagent out: %+v", l)
	}
	if l := list[2]; !l.Wants || l.Subagents != nil {
		t.Errorf("done, no subagents: %+v", l)
	}
	// the JSON the column reads
	b, _ := json.Marshal(list[0])
	var row struct {
		Wants     bool `json:"wants"`
		Subagents []struct {
			Type, Description string
		} `json:"subagents"`
	}
	if json.Unmarshal(b, &row) != nil || row.Wants || len(row.Subagents) != 1 || row.Subagents[0].Description != "look" {
		t.Errorf("row JSON = %s", b)
	}
	if b, _ := json.Marshal(list[2]); containsKey(b, "subagents") {
		t.Errorf("a row without subagents says the key: %s", b)
	}
}

func containsKey(b []byte, key string) bool {
	var m map[string]json.RawMessage
	json.Unmarshal(b, &m)
	_, ok := m[key]
	return ok
}
