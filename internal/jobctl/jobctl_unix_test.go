//go:build unix

package jobctl

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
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

func runner(args ...string) *exec.Cmd {
	self, _ := os.Executable()
	cmd := exec.Command(self, args...)
	cmd.Env = append(os.Environ(), "JOBCTL_TEST_RUN=1")
	return cmd
}

// ptyRun is a command run as a tmux pane's process is run — the leader of
// a session of its own, on a terminal — with what it writes read as it
// comes. The pty's file takes no read deadline, so a goroutine reads.
type ptyRun struct {
	t    *testing.T
	cmd  *exec.Cmd
	f    *os.File
	mu   sync.Mutex
	out  bytes.Buffer
	read chan struct{} // closed at EOF: the session is gone
	done chan struct{} // closed when the command has ended
}

func start(t *testing.T, cmd *exec.Cmd) *ptyRun {
	t.Helper()
	f, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	tm := &ptyRun{t: t, cmd: cmd, f: f, read: make(chan struct{}), done: make(chan struct{})}
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := f.Read(buf)
			tm.mu.Lock()
			tm.out.Write(buf[:n])
			tm.mu.Unlock()
			if err != nil {
				close(tm.read)
				return
			}
		}
	}()
	go func() { cmd.Wait(); close(tm.done) }()
	t.Cleanup(func() {
		select {
		case <-tm.done:
		default:
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			cmd.Process.Kill()
			<-tm.done
		}
		f.Close()
	})
	return tm
}

func (tm *ptyRun) text() string {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.out.String()
}

// waitFor says whether want was written within d.
func (tm *ptyRun) waitFor(want string, d time.Duration) bool {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if strings.Contains(tm.text(), want) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return strings.Contains(tm.text(), want)
}

// wait waits up to d for the command to end, and gives all it wrote.
func (tm *ptyRun) wait(d time.Duration) string {
	tm.t.Helper()
	select {
	case <-tm.done:
	case <-time.After(d):
		tm.t.Fatalf("the command never ended: %q", tm.text())
	}
	select {
	case <-tm.read: // EIO at the end, once the session is gone
	case <-time.After(2 * time.Second):
	}
	return tm.text()
}

// pid is the number the job printed after "pid ".
func (tm *ptyRun) pid() int {
	tm.t.Helper()
	if !tm.waitFor("\n", 5*time.Second) {
		tm.t.Fatalf("no pid: %q", tm.text())
	}
	var pid int
	if _, err := fmt.Sscanf(strings.TrimSpace(tm.text()), "pid %d", &pid); err != nil || pid <= 0 {
		tm.t.Fatalf("no pid in %q", tm.text())
	}
	return pid
}

// stopped says whether ps shows the process stopped.
func stopped(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", fmt.Sprint(pid)).Output()
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "T")
}

// Without a shell the stop is thrown away and the CLI waits on: the cause.
func TestSuspendAloneIsStuck(t *testing.T) {
	out := start(t, exec.Command("sh", "-c", suspender)).wait(10 * time.Second)
	if !strings.Contains(out, "stuck") || strings.Contains(out, "continued") {
		t.Fatalf("a session leader's SIGTSTP was not thrown away: %q", out)
	}
}

// Under Run the stop happens and Run continues it, as fg would.
func TestSuspendIsContinued(t *testing.T) {
	out := start(t, runner("sh", "-c", suspender)).wait(10 * time.Second)
	if !strings.Contains(out, "continued") || strings.Contains(out, "stuck") {
		t.Fatalf("the job was not continued: %q", out)
	}
}

// A SIGSTOP holds the job until someone continues it.
func TestStopSignalHolds(t *testing.T) {
	tm := start(t, runner("sh", "-c", `echo pid $$; kill -STOP $$; echo after`))
	pid := tm.pid()
	if tm.waitFor("after", 500*time.Millisecond) || !stopped(pid) {
		t.Fatalf("the job went on after SIGSTOP: %q", tm.text())
	}
	if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if out := tm.wait(5 * time.Second); !strings.Contains(out, "after") {
		t.Fatalf("the job did not go on after SIGCONT: %q", out)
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
		start(t, cmd).wait(10 * time.Second)
		if got := cmd.ProcessState.ExitCode(); got != tc.want {
			t.Errorf("%s: exit %d, want %d", tc.script, got, tc.want)
		}
	}
	out := start(t, runner("printf", "%s|", "it's", "two words", "--")).wait(10 * time.Second)
	if !strings.Contains(out, "it's|two words|--|") {
		t.Fatalf("arguments changed: %q", out)
	}
}

// A hangup — tmux ending the session — reaches the job, a running one and
// one a SIGSTOP holds: the session's leader is the one the kernel tells.
func TestHangupReachesJob(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		want         int
	}{
		{"running", `trap 'exit 7' HUP; echo pid $$; sleep 5 & wait`, 7},
		{"stopped", `echo pid $$; kill -STOP $$; sleep 5`, 128 + int(syscall.SIGHUP)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// No reader may be left blocked on the master: the fd closes
			// only when the last read on it returns, and so no hangup comes.
			cmd := runner("sh", "-c", tc.script)
			f, err := pty.Start(cmd)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			go func() { cmd.Wait(); close(done) }()
			t.Cleanup(func() {
				select {
				case <-done:
				default:
					syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
					cmd.Process.Kill()
					<-done
				}
				f.Close()
			})
			var out []byte
			buf := make([]byte, 256)
			for !bytes.Contains(out, []byte("\n")) {
				n, err := f.Read(buf)
				if err != nil {
					t.Fatalf("no pid: %v %q", err, out)
				}
				out = append(out, buf[:n]...)
			}
			var pid int
			if _, err := fmt.Sscanf(string(bytes.TrimSpace(out)), "pid %d", &pid); err != nil || pid <= 0 {
				t.Fatalf("no pid in %q", out)
			}
			if tc.name == "stopped" {
				for i := 0; i < 50 && !stopped(pid); i++ {
					time.Sleep(20 * time.Millisecond)
				}
				if !stopped(pid) {
					t.Fatal("the job never stopped")
				}
			}
			f.Close() // the pty's master gone: the hangup a killed tmux pane gets
			select {
			case <-done:
			case <-time.After(4 * time.Second):
				t.Fatal("the job outlived the hangup")
			}
			if got := cmd.ProcessState.ExitCode(); got != tc.want {
				t.Fatalf("exit %d, want %d", got, tc.want)
			}
		})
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
