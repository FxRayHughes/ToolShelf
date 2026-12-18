//go:build darwin || linux

package shelf

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func miseAvailable(path string) (uint64, error) {
	var stat unix.Statfs_t
	err := unix.Statfs(path, &stat)
	return uint64(stat.Bavail) * uint64(stat.Bsize), err
}

func miseSingle(_ *os.File, fi os.FileInfo) bool {
	stat, ok := fi.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}
