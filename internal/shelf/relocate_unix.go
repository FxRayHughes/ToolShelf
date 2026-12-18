//go:build darwin || linux

package shelf

import (
	"os"
	"syscall"
)

func relocationMkdir(path string) error { return os.Mkdir(path, 0700) }
func relocationProtected(path string) bool {
	if protectedPortable(path + "/") {
		return true
	}
	switch path {
	case "/home", "/Users", "/var", "/tmp", "/private", "/private/var", "/private/tmp", "/opt", "/Volumes", "/mnt", "/root":
		return true
	}
	home, err := os.UserHomeDir()
	return err == nil && contains(path, home)
}
func relocationSingle(_ *os.File, fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1
}
func relocationDirectoryLink(os.FileInfo) bool         { return false }
func relocationLink(target, path string, _ bool) error { return os.Symlink(target, path) }
