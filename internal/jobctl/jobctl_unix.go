//go:build unix

package jobctl

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"golang.org/x/term"
)

// Run runs argv as the terminal's foreground job, continues it when it
// stops — but for SIGSTOP — and returns its exit status — 128 plus the signal's number
// when a signal ended it, as a shell says. The terminal is standard input.
// With none, argv runs as a plain child.
func Run(argv []string) int {
	if len(argv) == 0 {
		fmt.Fprintf(os.Stderr, "usage: exe %s command [argument...]\n", Command)
		return 2
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "exe %s: %v\n", Command, err)
		return 127
	}
	// Caught, never ignored. Run is a background group once the job has the
	// terminal, and SIGTTOU or SIGTTIN must not stop it; a signal the session
	// gets — tmux ending it, a hangup — goes on to the job. An ignored
	// signal stays ignored across exec: a CLI started with SIGTSTP ignored
	// would be stuck again. One caught is the CLI's default.
	sigs := make(chan os.Signal, 8)
	signal.Notify(sigs, syscall.SIGTTOU, syscall.SIGTTIN, syscall.SIGTSTP,
		syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	attr := &os.ProcAttr{Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}}
	job := term.IsTerminal(int(os.Stdin.Fd()))
	if job {
		attr.Sys = &syscall.SysProcAttr{Setpgid: true, Foreground: true, Ctty: 0}
	}
	p, err := os.StartProcess(path, argv, attr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "exe %s: %v\n", Command, err)
		return 126
	}
	group := p.Pid
	if job {
		group = -p.Pid
	}
	go func() {
		for sig := range sigs {
			switch sig {
			case syscall.SIGHUP, syscall.SIGTERM:
				// and continued, as a shell does for its stopped jobs: a
				// job a SIGSTOP holds gets the signal only when it runs
				if p.Signal(sig) == nil {
					syscall.Kill(group, syscall.SIGCONT)
				}
			case syscall.SIGINT, syscall.SIGQUIT:
				p.Signal(sig) // a pidfd where there is one: never a reused pid
			}
		}
	}()
	for {
		var ws syscall.WaitStatus
		_, err := syscall.Wait4(p.Pid, &ws, syscall.WUNTRACED, nil)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "exe %s: %v\n", Command, err)
			return 1
		}
		switch {
		case ws.Stopped():
			// Ctrl+Z, or a read or write the terminal stopped: what fg
			// undoes. A SIGSTOP sent on purpose, to hold a session, stays.
			// Stopped, not reaped: the group is still the job's.
			if ws.StopSignal() != syscall.SIGSTOP {
				syscall.Kill(group, syscall.SIGCONT)
			}
		case ws.Exited():
			return ws.ExitStatus()
		case ws.Signaled():
			return 128 + int(ws.Signal())
		}
	}
}
