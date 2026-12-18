package shelf

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type StorageLocation struct {
	Key     string `json:"key"`
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Logical string `json:"logical"`
	Issue   string `json:"issue"`
}

// StorageLocations queries the same global environment as the inventory. Keys
// describe roles, not paths: a move must re-query and check the physical path.
func (Service) StorageLocations(manager string) ([]StorageLocation, error) {
	return discoverStorage(manager, cacheCommand)
}

func discoverStorage(m string, cmd runner) ([]StorageLocation, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	query := func(args ...string) string {
		out, err := cmd(12*time.Second, m, args...)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}
	rows := []StorageLocation{}
	add := func(kind, logical string) {
		if !storageLocal(logical) {
			return
		}
		logical = filepath.Clean(logical)
		fi, err := os.Stat(logical)
		if err != nil || !fi.IsDir() {
			return
		}
		physical := resolved(logical)
		if !storageLocal(physical) || storageProtected(logical, home) || storageProtected(physical, resolved(home)) {
			return
		}
		if target, err := os.Stat(physical); err != nil || !os.SameFile(fi, target) {
			return
		}
		// resolved returns the input on failure. Don't trust an unresolved
		// link (including junctions in an ancestor) as a physical address.
		for p := physical; p != filepath.Dir(p); p = filepath.Dir(p) {
			info, err := os.Lstat(p)
			if err != nil || spaceLink(info) {
				return
			}
		}
		for _, row := range rows {
			if strings.EqualFold(row.Path, physical) {
				return
			}
		}
		key := m + "-" + kind
		issue := storageIssue(key, logical, physical)
		rows = append(rows, StorageLocation{Key: key, Kind: kind, Path: physical, Logical: logical, Issue: issue})
	}
	env := func(key, fallback string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return fallback
	}
	switch m {
	case "mise":
		var doc struct{ Dirs struct{ Data, Cache string } }
		if os.Getenv("MISE_DATA_DIR") == "" || os.Getenv("MISE_CACHE_DIR") == "" {
			if err := json.Unmarshal([]byte(query("doctor", "--json")), &doc); err != nil {
				doc.Dirs.Data, doc.Dirs.Cache = "", ""
			}
		}
		data := env("MISE_DATA_DIR", doc.Dirs.Data)
		cache := env("MISE_CACHE_DIR", doc.Dirs.Cache)
		if data == "" {
			data = filepath.Join(env("XDG_DATA_HOME", filepath.Join(home, ".local", "share")), "mise")
			if runtime.GOOS == "windows" {
				data = filepath.Join(env("LOCALAPPDATA", filepath.Join(home, "AppData", "Local")), "mise")
			}
		}
		if cache == "" {
			cache = query("cache", "path")
		}
		add("data", data)
		add("cache", cache)
	case "scoop":
		// Read config directly: the Scoop launcher may bootstrap its own
		// installation, and config output can contain localized diagnostics.
		var config struct {
			Root  string `json:"root_path"`
			Cache string `json:"cache_path"`
		}
		cfg := filepath.Join(env("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "scoop", "config.json")
		if storageLocal(cfg) {
			if raw, err := os.ReadFile(cfg); err == nil {
				if json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &config) != nil {
					return nil, errors.New("Scoop 配置无法识别")
				}
			} else if !os.IsNotExist(err) {
				return nil, err
			}
		}
		root := env("SCOOP", config.Root)
		if root == "" {
			root = filepath.Join(home, "scoop")
		}
		cache := env("SCOOP_CACHE", config.Cache)
		if cache == "" {
			cache = filepath.Join(root, "cache")
		}
		add("data", filepath.Join(root, "apps"))
		add("cache", cache)
	case "npm":
		// The prefix can be the runtime itself. Only take the module tree
		// and npm's content-addressed cache, never the containing directory.
		add("modules", query("root", "-g"))
		if cache := query("config", "get", "cache"); storageLocal(cache) {
			add("cache", filepath.Join(cache, "_cacache"))
		}
	case "pnpm":
		add("global", query("root", "-g"))
		add("store", query("store", "path"))
	case "go":
		var g struct {
			goEnvironment
			GOCACHE, GOMODCACHE string
		}
		if json.Unmarshal([]byte(query("env", "-json", "GOBIN", "GOPATH", "GOCACHE", "GOMODCACHE")), &g) == nil {
			// mise often sets GOBIN to the SDK's own bin. Prefer the
			// dedicated GOPATH/bin in that case, never the SDK.
			bin := g.bin()
			if storageLocal(bin) && storageHas(bin, "go", "go.exe", "gofmt", "gofmt.exe") {
				g.GOBIN = ""
				bin = g.bin()
			}
			add("tools", bin)
			add("modules", g.GOMODCACHE)
			add("cache", g.GOCACHE)
		}
	case "cargo":
		root := env("CARGO_HOME", filepath.Join(home, ".cargo"))
		add("tools", filepath.Join(env("CARGO_INSTALL_ROOT", root), "bin"))
		add("cache", filepath.Join(root, "registry"))
	case "bun":
		root := filepath.Join(env("BUN_INSTALL", filepath.Join(home, ".bun")), "install")
		add("global", env("BUN_INSTALL_GLOBAL_DIR", filepath.Join(root, "global")))
		add("cache", env("BUN_INSTALL_CACHE_DIR", filepath.Join(root, "cache")))
	case "uv":
		add("tools", query("tool", "dir"))
		add("cache", query("cache", "dir"))
	case "pipx":
		add("tools", query("environment", "--value", "PIPX_LOCAL_VENVS"))
		add("cache", query("environment", "--value", "PIPX_VENV_CACHEDIR"))
	case "dotnet":
		add("tools", filepath.Join(env("DOTNET_CLI_HOME", home), ".dotnet", "tools"))
		for _, line := range strings.Split(query("nuget", "locals", "http-cache", "--list", "--force-english-output"), "\n") {
			if p, ok := strings.CutPrefix(strings.TrimSpace(line), "http-cache:"); ok {
				add("cache", strings.TrimSpace(p))
				break
			}
		}
	case "brew":
		add("cache", query("--cache")) // Cellar and Caskroom can be shared.
	default:
		return nil, errors.New("此来源由系统管理或没有可安全迁移的用户专用目录")
	}
	if len(rows) == 0 {
		return nil, errors.New("未找到可确认的本地用户专用目录，请检查安装和配置")
	}
	return rows, nil
}

func storageLocal(p string) bool {
	if !filepath.IsAbs(p) || strings.ContainsAny(p, "\x00\r\n") || strings.HasPrefix(filepath.ToSlash(p), "//") {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(p), "/") {
		if part == ".." {
			return false
		}
	}
	return !miseUnsafeDir(filepath.Clean(p))
}

func storageProtected(p, home string) bool {
	if contains(p, home) || contains(p, os.TempDir()) || contains(p, resolved(os.TempDir())) {
		return true
	}
	for _, key := range []string{"LOCALAPPDATA", "APPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "PNPM_HOME", "SCOOP", "CARGO_HOME", "BUN_INSTALL"} {
		if dir := os.Getenv(key); filepath.IsAbs(dir) && (contains(p, dir) || contains(p, resolved(dir))) {
			return true
		}
	}
	for _, key := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "PUBLIC", "SCOOP_GLOBAL"} {
		if contains(os.Getenv(key), p) {
			return true
		}
	}
	if runtime.GOOS != "windows" {
		for _, dir := range []string{"/usr", "/opt", "/var", "/private/etc", "/System", "/Library", "/Applications", "/nix", "/snap", "/run", "/srv", "/Users/Shared"} {
			if contains(dir, p) && !contains(home, p) {
				return true
			}
		}
	}
	for _, dir := range []string{".cache", ".config", ".local/share", ".local/bin", "Library/Caches", "AppData", "Desktop", "Documents", "Downloads", "Pictures", "Music", "Videos", ".ssh", ".gnupg", "bin", ".cargo", ".bun", "go", "scoop", ".dotnet"} {
		if contains(p, filepath.Join(home, dir)) {
			return true
		}
	}
	return false
}

func storageHas(dir string, names ...string) bool {
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// Check the logical role independently of the physical basename. A user may
// have already moved the directory through one or more compatibility links.
func storageIssue(key, logical, p string) string {
	suffix := func(s string) bool { return strings.HasSuffix(strings.ToLower(filepath.ToSlash(logical)), "/"+s) }
	has := func(names ...string) bool { return storageHas(p, names...) }
	if has(".git", ".hg", "go.mod", "Cargo.toml", "pyproject.toml", "pom.xml", "build.gradle", "build.gradle.kts", "node.exe", "go.exe", "gofmt.exe", ".ssh", ".config", ".local", "AppData") || (key != "bun-global" && key != "pnpm-global" && has("package.json")) {
		return "目录包含项目、用户或运行时文件，禁止迁移"
	}
	// A dedicated logical name must not lend its authority to an unrelated
	// root through a junction (e.g. node_modules -> a shared SDK directory).
	if !strings.EqualFold(filepath.Base(logical), filepath.Base(p)) {
		switch strings.ToLower(filepath.Base(p)) {
		case "cache":
			if key != "mise-cache" || !(has(".auto_prune", "downloads-cas") || strings.EqualFold(filepath.Base(filepath.Dir(p)), "mise")) {
				return "链接指向通用缓存目录，仅供查看"
			}
		case "apps", "bin", "code", "data", "desktop", "documents", "downloads", "lib", "nodejs", "programs", "projects", "share", "src", "temp", "tools", "users", "work", "workspace":
			return "链接指向通用目录，仅供查看"
		}
	}
	var ok bool
	switch key {
	case "mise-data":
		ok = has("installs") && (suffix("mise") || has("shims", "downloads"))
	case "mise-cache":
		ok = !has("installs", "shims") && (suffix("mise") || suffix("mise/cache") || has(".auto_prune", "downloads-cas"))
	case "scoop-data":
		ok = suffix("apps") && (suffix("scoop/apps") || has("scoop"))
	case "scoop-cache":
		ok = suffix("scoop/cache") || suffix("scoop-cache") || (suffix("cache") && storageHas(filepath.Dir(logical), "buckets", "shims"))
	case "npm-modules":
		ok = suffix("node_modules") && !storageHas(filepath.Dir(logical), ".git", "package.json") && !storageHas(filepath.Dir(p), ".git", "package.json")
	case "npm-cache":
		ok = suffix("_cacache")
	case "pnpm-global":
		ok = strings.Contains(strings.ToLower(filepath.ToSlash(logical)), "/pnpm/global/") || suffix("pnpm/global")
	case "pnpm-store":
		ok = has("files") && has("index", "links", "projects") || strings.HasSuffix(strings.ToLower(filepath.ToSlash(filepath.Dir(logical))), "/pnpm/store")
	case "go-tools":
		ok = suffix("go/bin") && !has("go", "gofmt")
	case "go-modules":
		ok = suffix("pkg/mod") || has("cache/download")
	case "go-cache":
		ok = suffix("go-build") || has("trim.txt")
	case "cargo-tools":
		ok = suffix(".cargo/bin") || suffix("cargo/bin") || (suffix("bin") && storageHas(filepath.Dir(logical), ".crates2.json"))
	case "cargo-cache":
		ok = suffix("registry") && (suffix(".cargo/registry") || has("index", "src"))
	case "bun-global":
		ok = suffix("install/global") && has("node_modules")
	case "bun-cache":
		ok = suffix(".bun/install/cache") || suffix("bun/install/cache") || suffix("bun-cache")
	case "uv-tools":
		ok = suffix("uv/tools")
	case "uv-cache":
		ok = suffix("uv/cache") || suffix(".cache/uv") || has("archive-v0", "wheels-v5")
	case "pipx-tools":
		ok = suffix("pipx/venvs") || suffix(".pipx/venvs")
	case "pipx-cache":
		ok = suffix("pipx/.cache") || suffix("pipx/cache") || suffix(".cache/pipx") || suffix("pipx/.cache/venvs")
	case "dotnet-tools":
		ok = suffix(".dotnet/tools")
	case "dotnet-cache":
		ok = suffix("nuget/v3-cache")
	case "brew-cache":
		ok = suffix("caches/homebrew") || suffix(".cache/homebrew") || has("downloads") && has("api")
	}
	if !ok {
		return "无法确认是该管理器的专用目录，仅供查看"
	}
	return ""
}
