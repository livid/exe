//go:build !windows

package server

import (
	"os"
	"syscall"
)

// fileIno is the file's inode number. A PUT and a sync apply each write a
// new file and rename it into place, so the number changes with every such
// write, even inside one tick of a coarse file clock (fileETag).
func fileIno(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Ino)
	}
	return 0
}
