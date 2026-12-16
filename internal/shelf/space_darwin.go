package shelf

import (
	"fmt"
	"path/filepath"
)

func distroSpace(m, home string) (cacheSpec, error) {
	switch m {
	case "port":
		return cacheSpec{path: "/opt/local/var/macports/distfiles", note: "MacPorts 默认源码下载目录，仅统计。"}, nil
	case "mas":
		return cacheSpec{path: filepath.Join(home, "Library", "Caches", "com.apple.appstore"), note: "当前用户的 App Store 缓存估算，仅统计。"}, nil
	}
	return cacheSpec{}, fmt.Errorf("不支持的来源 %q", m)
}
