//go:build windows

package darkroom

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// BELOW_NORMAL_PRIORITY_CLASS: the desk, the VMs and the agents come first
const belowNormal = 0x00004000

func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	// SVT-AV1 prints its settings to stderr whatever ffmpeg's log level;
	// errors only
	cmd.Env = append(os.Environ(), "SVT_LOG=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: belowNormal, HideWindow: true}
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

func lower(*exec.Cmd) {}
