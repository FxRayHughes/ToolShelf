//go:build darwin || linux

package shelf

import (
	"os"
	"strings"
	"syscall"
)

func protectedPortable(path string) bool {
	lower := strings.ToLower(path)
	if strings.Contains(lower, ".app/") {
		return true
	}
	for _, dir := range []string{"/system/", "/library/", "/applications/", "/private/etc/", "/usr/", "/bin/", "/lib/", "/lib64/", "/sbin/", "/etc/", "/dev/", "/sys/", "/proc/", "/boot/", "/run/", "/var/lib/"} {
		if strings.HasPrefix(lower, dir) {
			return true
		}
	}
	return false
}
func portableRedirect(fi os.FileInfo) bool { return fi.Mode()&os.ModeSymlink != 0 }
func portableSingle(_ *os.File, fi os.FileInfo) bool {
	stat, ok := fi.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1 && fi.Mode().Perm()&0111 != 0
}
