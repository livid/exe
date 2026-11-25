// Package jobctl runs an agent's CLI the way a shell runs a job, for a
// terminal that has no shell: an exe tmux session runs Claude Code or
// Codex as the pane's own process.
//
// Without a shell, Ctrl+Z leaves the CLI stuck. Claude Code takes the key
// itself: it gives the terminal back in line mode, says "Run `fg` to bring
// it back", sends its process group SIGTSTP and waits for the SIGCONT that
// a shell's fg sends. As a pane's process, though, the CLI leads a session
// of its own with nothing above it in that session — an orphaned process
// group — and the kernel throws a stop signal for such a group away
// (POSIX, "orphaned process group"). Nothing stops, so nothing continues,
// and the terminal stays in line mode for good.
//
// Run stands where the shell would. It starts the CLI in a process group
// of its own, as the terminal's foreground job; that group has a parent
// in the session, so it is no longer orphaned and Ctrl+Z stops it. Run
// sees the stop and continues the job at once, the same as fg: the CLI
// draws its screen again, and Ctrl+Z comes to nothing. A SIGSTOP is left
// alone: whoever sent it means the job to wait.
package jobctl

// Command is the hidden exe command that runs one: `exe fg-job <command>
// [argument...]`.
const Command = "fg-job"
