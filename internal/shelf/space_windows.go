package shelf

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func spaceLink(fi os.FileInfo) bool {
	v, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return fi.Mode()&os.ModeSymlink != 0 || ok && v.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func platformSpace(m, home string, cmd runner) (cacheSpec, error) {
	var p, n string
	switch m {
	case "scoop":
		p = os.Getenv("SCOOP_CACHE")
		if p == "" {
			if value, e := cmd(12*time.Second, "scoop", "config", "cache_path"); e == nil && filepath.IsAbs(strings.TrimSpace(value)) {
				p = strings.TrimSpace(value)
			}
		}
		if p == "" {
			base := os.Getenv("SCOOP")
			if base == "" {
				base = filepath.Join(home, "scoop")
			}
			p = filepath.Join(base, "cache")
		}
		n = "Scoop 下载缓存，仅统计。"
	case "winget":
		p = filepath.Join(os.TempDir(), "WinGet")
		n = "WinGet 默认临时下载目录，仅统计。"
	case "choco":
		p = filepath.Join(os.TempDir(), "chocolatey")
		n = "Chocolatey 默认临时目录，仅统计。"
	default:
		return cacheSpec{}, fmt.Errorf("不支持的来源 %q", m)
	}
	return cacheSpec{path: p, note: n}, nil
}
