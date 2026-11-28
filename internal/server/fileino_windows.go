//go:build windows

package server

import "os"

// fileIno has no inode to give on Windows: the tag rests on the file's time
// (NTFS keeps it to 100 ns) and its size.
func fileIno(fi os.FileInfo) uint64 { return 0 }
