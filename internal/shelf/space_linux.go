package shelf

import (
	"fmt"
	"os"
	"path/filepath"
)

func distroSpace(m, home string) (cacheSpec, error) {
	if m == "flatpak" {
		root := os.Getenv("XDG_DATA_HOME")
		if root == "" {
			root = filepath.Join(home, ".local", "share")
		}
		return cacheSpec{path: filepath.Join(root, "flatpak", "repo"), note: "当前用户的 Flatpak 共享仓库，仅统计。"}, nil
	}
	p := map[string]string{"apt": "/var/cache/apt/archives", "dnf": "/var/cache/dnf", "pacman": "/var/cache/pacman/pkg", "zypper": "/var/cache/zypp/packages", "apk": "/var/cache/apk", "snap": "/var/lib/snapd/cache"}[m]
	if p == "" {
		return cacheSpec{}, fmt.Errorf("不支持的来源 %q", m)
	}
	return cacheSpec{path: p, note: "默认系统缓存目录，仅统计当前用户可读取的文件。"}, nil
}
