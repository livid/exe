//go:build linux

package darkroom

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// An encode on Linux runs in a systemd scope of its own with a memory
// ceiling, where the user's systemd will make one: a 4K AV1 encode in
// software can grow past several gigabytes, and on a host that also runs
// VMs and models a job that ran away once froze the machine. Without
// systemd the job runs uncapped, at low priority as everywhere.
var (
	capOnce sync.Once
	capOK   bool
	capMax  string
)

func capReady() bool {
	capOnce.Do(func() {
		if os.Getenv("XDG_RUNTIME_DIR") == "" {
			return
		}
		if _, err := exec.LookPath("systemd-run"); err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if exec.CommandContext(ctx, "systemd-run", "--user", "--scope", "--quiet", "--collect",
			"-p", "MemoryMax=64M", "true").Run() != nil {
			return
		}
		capMax = memoryCap()
		capOK = true
	})
	return capOK
}

// memoryCap is an eighth of the computer's memory, between 2 and 8 GB
func memoryCap() string {
	const gb = 1 << 30
	total := int64(16 * gb)
	if f, err := os.Open("/proc/meminfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "MemTotal:"); ok {
				if kb, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64); err == nil {
					total = kb * 1024
				}
			}
		}
		f.Close()
	}
	c := min(max(total/8, 2*gb), 8*gb)
	return fmt.Sprintf("%dM", c>>20)
}

// capped is the command line that runs name under the ceiling, in the
// scope unit named.
func capped(unit, name string, args []string) (string, []string) {
	if !capReady() {
		return name, args
	}
	// --scope makes the scope and then becomes the command itself, so the
	// process group killed on Cancel is ffmpeg's
	head := []string{"--user", "--scope", "--quiet", "--collect", "--unit=" + unit,
		"-p", "MemoryMax=" + capMax, "-p", "MemorySwapMax=0", "--", name}
	return "systemd-run", append(head, args...)
}

// stopScopes ends what an earlier daemon left running: a scope is not in
// the daemon's own cgroup, so a restart does not end it.
func stopScopes(prefix string) {
	if !capReady() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	exec.CommandContext(ctx, "systemctl", "--user", "stop", prefix+"*.scope").Run()
}
