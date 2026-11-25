//go:build unix

package jobctl

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

// The test binary is exe's own stand-in: run with JOBCTL_TEST_RUN=1, it
// is `exe fg-job`.
func TestMain(m *testing.M) {
	if os.Getenv("JOBCTL_TEST_RUN") == "1" {
		os.Exit(Run(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// suspender does what Claude Code does on Ctrl+Z: it sends its own
// process group SIGTSTP and goes on only when SIGCONT comes, as a shell's
// fg sends it. "continued" is the CONT; "stuck" means none came.
const suspender = `trap 'echo continued; exit 0' CONT; kill -TSTP 0; sleep 1 & wait; echo stuck`

// onPTY runs cmd as a tmux pane's process is run — the leader of a
// session of its own, on a terminal — and returns what it wrote.
func onPTY(t *testing.T, cmd *exec.Cmd) string {
	t.Helper()
	f, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out bytes.Buffer
	done := make(chan struct{})
	go func() { io.Copy(&out, f); close(done) }() // EIO at the end, once the session's gone
	werr := make(chan error, 1)
	go func() { werr <- cmd.Wait() }()
	select {
	case <-werr:
	case <-time.After(10 * time.Second):
		cmd.Process.Kill()
		t.Fatal("the command never ended")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
	return out.String()
}

func runner(args ...string) *exec.Cmd {
	self, _ := os.Executable()
	cmd := exec.Command(self, args...)
	cmd.Env = append(os.Environ(), "JOBCTL_TEST_RUN=1")
	return cmd
}

// Without a shell the stop is thrown away and the CLI waits on: the cause.
func TestSuspendAloneIsStuck(t *testing.T) {
	out := onPTY(t, exec.Command("sh", "-c", suspender))
	if !strings.Contains(out, "stuck") || strings.Contains(out, "continued") {
		t.Fatalf("a session leader's SIGTSTP was not thrown away: %q", out)
	}
}

// Under Run the stop happens and Run continues it, as fg would.
func TestSuspendIsContinued(t *testing.T) {
	out := onPTY(t, runner("sh", "-c", suspender))
	if !strings.Contains(out, "continued") || strings.Contains(out, "stuck") {
		t.Fatalf("the job was not continued: %q", out)
	}
}

// The job's exit status is Run's, a signal's as a shell gives it, and the
// arguments arrive as they were given.
func TestExitStatus(t *testing.T) {
	for _, tc := range []struct {
		script string
		want   int
	}{
		{`exit 0`, 0},
		{`exit 3`, 3},
		{`kill -TERM $$`, 128 + 15},
	} {
		cmd := runner("sh", "-c", tc.script)
		onPTY(t, cmd)
		if got := cmd.ProcessState.ExitCode(); got != tc.want {
			t.Errorf("%s: exit %d, want %d", tc.script, got, tc.want)
		}
	}
	cmd := runner("printf", "%s|", "it's", "two words", "--")
	if out := onPTY(t, cmd); !strings.Contains(out, "it's|two words|--|") {
		t.Fatalf("arguments changed: %q", out)
	}
}

// A hangup — tmux ending the session — reaches the job.
func TestHangupReachesJob(t *testing.T) {
	cmd := runner("sh", "-c", `trap 'echo hup; exit 7' HUP; echo ready; sleep 5 & wait`)
	f, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out bytes.Buffer
	buf := make([]byte, 256)
	for !strings.Contains(out.String(), "ready") {
		f.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, err := f.Read(buf)
		if err != nil {
			t.Fatalf("no ready: %v %q", err, out.String())
		}
		out.Write(buf[:n])
	}
	f.Close() // the pty's master gone: the hangup a killed tmux pane gets
	werr := make(chan error, 1)
	go func() { werr <- cmd.Wait() }()
	select {
	case <-werr:
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
		t.Fatal("the job outlived the hangup")
	}
	if got := cmd.ProcessState.ExitCode(); got != 7 {
		t.Fatalf("exit %d, want the job's 7 from its HUP trap", got)
	}
}

// No terminal: the command runs as a plain child.
func TestNoTerminal(t *testing.T) {
	cmd := runner("sh", "-c", `echo plain; exit 4`)
	out, _ := cmd.Output()
	if string(out) != "plain\n" || cmd.ProcessState.ExitCode() != 4 {
		t.Fatalf("got %q, exit %d", out, cmd.ProcessState.ExitCode())
	}
}
