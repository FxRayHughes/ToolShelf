//go:build linux || darwin

package shelf

import (
	"os"
	"time"
)

func spaceLink(fi os.FileInfo) bool { return fi.Mode()&os.ModeSymlink != 0 }
func platformSpace(m, home string, cmd runner) (cacheSpec, error) {
	if m == "brew" {
		p, e := cmd(12*time.Second, "brew", "--cache")
		return cacheSpec{path: p, note: "Homebrew 下载缓存，仅统计。"}, e
	}
	return distroSpace(m, home)
}
