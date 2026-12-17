package shelf

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type SpaceInfo struct {
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	Cleanable bool   `json:"cleanable"`
	Note      string `json:"note"`
}

type cacheSpec struct {
	path, note string
	clean      []string
}

func (Service) Space(manager string) (SpaceInfo, error) { return measureSpace(manager, cacheCommand) }

func cacheCommand(limit time.Duration, m string, args ...string) (string, error) {
	return idle.cacheCommand(limit, m, args...)
}
func (op operation) cacheCommand(limit time.Duration, m string, args ...string) (string, error) {
	switch m {
	case "mise", "npm", "pnpm", "go":
		return op.execute(limit, m, args...)
	}
	return op.runExternal(limit, m, args...)
}
func cacheLocation(m string, cmd runner) (cacheSpec, error) {
	home, e := os.UserHomeDir()
	if e != nil {
		return cacheSpec{}, e
	}
	var s cacheSpec
	switch m {
	case "mise":
		s.path, e = cmd(12*time.Second, m, "cache", "path")
		s.note = "元数据缓存，仅修剪过期文件。"
		s.clean = []string{"cache", "prune"}
	case "npm":
		s.path, e = cmd(12*time.Second, m, "config", "get", "cache")
		if s.path != "" {
			s.path = filepath.Join(s.path, "_cacache")
		}
		s.note = "内容缓存，校验并回收无引用内容。"
		s.clean = []string{"cache", "verify"}
	case "pnpm":
		s.path, e = cmd(12*time.Second, m, "store", "path")
		s.note = "共享内容存储，可能包含硬链接，仅统计。"
	case "dotnet":
		var raw string
		raw, e = cmd(12*time.Second, m, "nuget", "locals", "http-cache", "--list", "--force-english-output")
		for _, line := range strings.Split(raw, "\n") {
			if p, ok := strings.CutPrefix(strings.TrimSpace(line), "http-cache:"); ok {
				s.path = strings.TrimSpace(p)
			}
		}
		s.note = "NuGet HTTP 缓存，不包含已安装包。"
		s.clean = []string{"nuget", "locals", "http-cache", "--clear"}
	case "go":
		s.path, e = cmd(12*time.Second, m, "env", "GOMODCACHE")
		s.note = "Go 模块缓存，仅统计。"
	case "cargo":
		root := os.Getenv("CARGO_HOME")
		if root == "" {
			root = filepath.Join(home, ".cargo")
		}
		s.path = filepath.Join(root, "registry", "cache")
		s.note = "注册表下载缓存，仅统计。"
	case "uv":
		s.path, e = cmd(12*time.Second, m, "cache", "dir")
		s.note = "仅修剪未使用的缓存对象。"
		s.clean = []string{"cache", "prune"}
	case "pipx":
		s.path, e = cmd(12*time.Second, m, "environment", "--value", "PIPX_LOCAL_VENVS")
		s.note = "工具虚拟环境占用，仅统计。"
	case "bun":
		s.path = os.Getenv("BUN_INSTALL_CACHE_DIR")
		if s.path == "" {
			p := os.Getenv("BUN_INSTALL")
			if p == "" {
				p = filepath.Join(home, ".bun")
			}
			s.path = filepath.Join(p, "install", "cache")
		}
		s.note = "Bun 全局缓存，按环境变量或默认位置估算。"
	default:
		return platformSpace(m, home, cmd)
	}
	return s, e
}

// Restrict cache maintenance to conventional, dedicated directories. Custom
// paths can still be measured but are never passed to a deletion command.
func safeCache(m, path string) bool {
	home, e := os.UserHomeDir()
	if e != nil {
		return false
	}
	dirs := []string{filepath.Join(home, ".cache"), filepath.Join(home, "Library", "Caches")}
	var approved []string
	switch m {
	case "mise":
		approved = append(approved, filepath.Join(home, "AppData", "Local", "Temp", "mise"))
	case "uv":
		approved = append(approved, filepath.Join(home, "AppData", "Local", "uv", "cache"))
	case "npm":
		approved = append(approved, filepath.Join(home, ".npm", "_cacache"), filepath.Join(home, "AppData", "Local", "npm-cache", "_cacache"))
	case "dotnet":
		approved = append(approved, filepath.Join(home, ".local", "share", "NuGet", "v3-cache"), filepath.Join(home, "AppData", "Local", "NuGet", "v3-cache"))
	default:
		return false
	}
	for _, base := range dirs {
		switch m {
		case "uv", "mise":
			approved = append(approved, filepath.Join(base, m))
		case "dotnet":
			approved = append(approved, filepath.Join(base, "NuGet", "v3-cache"))
		}
	}
	for _, a := range approved {
		if filepath.Clean(path) == a || resolved(path) == a {
			return true
		}
	}
	return false
}
func measureSpace(m string, cmd runner) (SpaceInfo, error) {
	s, e := cacheLocation(m, cmd)
	if e != nil {
		return SpaceInfo{}, e
	}
	if !filepath.IsAbs(s.path) || strings.ContainsAny(s.path, "\n\r\x00") || strings.HasPrefix(s.path, `\\`) {
		return SpaceInfo{}, errors.New("无法识别本地存储位置")
	}
	p := filepath.Clean(s.path)
	home, _ := os.UserHomeDir()
	if p == filepath.Dir(p) || p == home {
		return SpaceInfo{}, errors.New("拒绝扫描根目录或个人目录")
	}
	info := SpaceInfo{Path: p, Note: s.note}
	for part := p; part != filepath.Dir(part); part = filepath.Dir(part) {
		fi, err := os.Lstat(part)
		if errors.Is(err, os.ErrNotExist) {
			info.Note += " 目录尚未创建。"
			return info, nil
		}
		if err != nil {
			return info, err
		}
		if spaceLink(fi) || !fi.IsDir() {
			info.Note += " 已跳过链接或非目录。"
			return info, nil
		}
	}
	size, partial, err := scanSpace(p, 200000, time.Now().Add(4*time.Second))
	if err != nil {
		return info, err
	}
	info.Bytes = size
	if partial {
		info.Note += " 存在链接、不可读文件或达到扫描上限，仅显示部分占用。"
	}
	info.Cleanable = !partial && size > 0 && len(s.clean) > 0 && safeCache(m, p)
	if !info.Cleanable && len(s.clean) > 0 {
		info.Note += " 当前目录仅供查看。"
	}
	return info, nil
}

// Read bounded batches; WalkDir sorts entire directories in memory. Root keeps
// directory reopens confined even when another process replaces an entry.
func scanSpace(path string, limit int, deadline time.Time) (int64, bool, error) {
	root, e := os.OpenRoot(path)
	if e != nil {
		return 0, false, e
	}
	defer root.Close()
	var total int64
	partial := false
	var visit func(string, int)
	visit = func(rel string, depth int) {
		if depth > 48 {
			partial = true
			return
		}
		f, err := root.Open(rel)
		if err != nil {
			partial = true
			return
		}
		defer f.Close()
		for {
			entries, err := f.ReadDir(128)
			for _, entry := range entries {
				if limit <= 0 || time.Now().After(deadline) {
					partial = true
					return
				}
				limit--
				name := filepath.Join(rel, entry.Name())
				fi, err := entry.Info()
				if err != nil || spaceLink(fi) {
					partial = true
					continue
				}
				if fi.IsDir() {
					visit(name, depth+1)
				} else if fi.Mode().IsRegular() {
					total += fi.Size()
				}
			}
			if err != nil {
				if err != io.EOF {
					partial = true
				}
				return
			}
		}
	}
	visit(".", 0)
	return total, partial, nil
}

// The queued writer owns operations. Never accept a client path or CLI flags.
func cleanCache(manager string) (string, error) { return maintainCache(manager, cacheCommand) }
func maintainCache(m string, cmd runner) (string, error) {
	info, e := measureSpace(m, cmd)
	if e != nil {
		return "", e
	}
	if !info.Cleanable {
		return "", errors.New("此目录没有可安全执行的缓存维护操作")
	}
	spec, e := cacheLocation(m, cmd)
	if e != nil {
		return "", e
	}
	if filepath.Clean(spec.path) != info.Path || len(spec.clean) == 0 {
		return "", errors.New("缓存位置发生变化，请刷新")
	}
	msg, e := cmd(5*time.Minute, m, spec.clean...)
	if e == nil && msg == "" {
		msg = fmt.Sprintf("%s 缓存维护已完成", m)
	}
	return msg, e
}
