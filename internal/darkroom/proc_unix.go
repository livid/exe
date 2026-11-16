//go:build !windows

package darkroom

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// command is one ffmpeg in its own process group, killed with the group
// when ctx ends.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	// SVT-AV1 prints its settings to stderr whatever ffmpeg's log level;
	// errors only
	cmd.Env = append(os.Environ(), "SVT_LOG=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// lower gives a started encode the back seat: the desk, the VMs and the
// agents come first.
func lower(cmd *exec.Cmd) {
	if cmd.Process != nil {
		syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 10)
	}
}
