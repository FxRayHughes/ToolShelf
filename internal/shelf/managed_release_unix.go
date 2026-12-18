//go:build darwin || linux

package shelf

import (
	"os"
	"syscall"
)

// JARs and resource files need not have their execute bit set.
func managedSingle(_ *os.File, fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1
}
