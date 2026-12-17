package shelf

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Network overrides are read only when creating a subprocess. They are never
// applied to the desktop process, which can run multiple inventories at once.
type Mirror struct {
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
}
type NetworkConfig struct {
	Proxy   string   `json:"proxy"`
	Mirror  string   `json:"mirror"`
	Mirrors []Mirror `json:"mirrors"`
}
type NetworkView struct {
	NetworkConfig
	ProxyHint     string   `json:"proxyHint"`
	MirrorHint    string   `json:"mirrorHint"`
	ProxyEnabled  bool     `json:"proxyEnabled"`
	MirrorEnabled bool     `json:"mirrorEnabled"`
	Defaults      []Mirror `json:"defaults"`
}
type networkSpec struct {
	proxyHint, mirrorHint string
	apply                 func(string, []string, NetworkConfig) ([]string, []string, error)
}

var networkLock sync.Mutex
var networkDir = os.UserConfigDir

const defaultProxyID = "default"

var safeAddress = regexp.MustCompile(`^https?://[a-zA-Z0-9.\[\]:_-]+(/[a-zA-Z0-9_+./~-]*)?$`)

func validateAddress(raw string, proxy bool) error {
	if raw == "" {
		return nil
	}
	bad := errors.New("仅允许无凭据、查询参数或片段的 HTTP(S) 地址 / Invalid HTTP(S) address")
	u, err := url.Parse(raw)
	if len(raw) > 2048 || !safeAddress.MatchString(raw) || err != nil || u.User != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || strings.Contains(raw, "..") {
		return bad
	}
	if proxy && u.Path != "" && u.Path != "/" {
		return errors.New("代理只接受主机与端口 / Proxy cannot contain a path")
	}
	if p := u.Port(); p != "" {
		n, e := strconv.Atoi(p)
		if e != nil || n < 1 || n > 65535 {
			return bad
		}
	}
	return nil
}
func networkSource(id string) (networkSpec, bool) {
	s := networkSpec{proxyHint: "HTTP_PROXY / HTTPS_PROXY"}
	switch id {
	case "toolshelf":
		s.mirrorHint = "GitHub Releases · HTTPS"
	case defaultProxyID, "go":
		// This entry holds only a proxy. Mirror formats differ between sources.
	case "npm", "pnpm", "bun":
		s.mirrorHint = "npm registry"
	case "mise":
		s.mirrorHint = "npm: (npm registry)"
	case "pipx", "uv":
		s.mirrorHint = "PyPI /simple/"
	case "cargo":
		s.mirrorHint = "crates.io · sparse index (HTTPS)"
	case "dotnet":
		s.mirrorHint = "NuGet --add-source (v3/index.json)"
	default:
		return platformNetwork(id)
	}
	return s, true
}
func mirrorDefaults(id string) ([]Mirror, string) {
	switch id {
	case "toolshelf":
		return []Mirror{{"https://gh-proxy.com/", true}, {"https://gh-proxy.org/", true}}, "https://github.com/"
	case "npm", "pnpm", "bun", "mise":
		return []Mirror{{"https://registry.npmmirror.com", true}, {"https://mirrors.cloud.tencent.com/npm/", true}, {"https://mirrors.huaweicloud.com/repository/npm/", true}}, "https://registry.npmjs.org/"
	case "uv", "pipx":
		return []Mirror{{"https://pypi.tuna.tsinghua.edu.cn/simple/", true}, {"https://mirrors.aliyun.com/pypi/simple/", true}}, "https://pypi.org/simple/"
	case "cargo":
		return []Mirror{{"https://rsproxy.cn/index/", true}, {"https://mirrors.tuna.tsinghua.edu.cn/crates.io-index/", true}}, "https://index.crates.io/"
	case "dotnet":
		return []Mirror{{"https://repo.huaweicloud.com/repository/nuget/v3/index.json", true}}, "https://api.nuget.org/v3/index.json"
	default:
		return platformMirrorDefaults(id)
	}
}
func mirrorCommand(id string, args []string) bool {
	if len(args) > 2 && args[0] == "exec" && args[1] == "--" && args[2] == id {
		args = args[3:]
	}
	if len(args) > 2 && args[0] == "/d" && args[1] == "/c" {
		args = args[3:]
	}
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		args = args[1:]
	}
	if len(args) == 0 {
		return false
	}
	if id == "mise" && !slices.ContainsFunc(args, func(s string) bool { return strings.HasPrefix(s, "npm:") }) {
		return false
	}
	if (id == "uv" || id == "dotnet") && args[0] == "tool" && len(args) > 1 {
		args = args[1:]
	}
	if args[0] == "store" {
		return len(args) > 1 && args[1] == "add"
	}
	if len(args) > 1 && args[1] == "--list" {
		return false
	}
	switch args[0] {
	case "pack", "add", "install", "use", "upgrade", "update", "download", "fetch":
		return true
	}
	return false
}
func networkView(id string, n NetworkConfig) (NetworkView, error) {
	s, ok := networkSource(id)
	if !ok {
		return NetworkView{}, errors.New("不支持的来源 / Unsupported source")
	}
	if (s.proxyHint == "" && n.Proxy != "") || (s.mirrorHint == "" && n.Mirror != "") {
		return NetworkView{}, errors.New("此来源不支持该选项 / Unsupported option")
	}
	if err := validateAddress(n.Proxy, true); err != nil {
		return NetworkView{}, err
	}
	if err := validateAddress(n.Mirror, false); err != nil {
		return NetworkView{}, err
	}
	if id == "cargo" && n.Mirror != "" && !strings.HasPrefix(n.Mirror, "https://") {
		return NetworkView{}, errors.New("Cargo sparse index requires HTTPS")
	}
	defaults, _ := mirrorDefaults(id)
	if n.Mirrors == nil {
		n.Mirrors = defaults
		if n.Mirror != "" {
			n.Mirrors = []Mirror{{n.Mirror, true}}
		}
	}
	if len(n.Mirrors) > 20 || (len(n.Mirrors) != 0 && s.mirrorHint == "") {
		return NetworkView{}, errors.New("不支持该镜像列表 / Invalid mirror list")
	}
	seen := map[string]bool{}
	for _, m := range n.Mirrors {
		if id == "toolshelf" && !strings.HasPrefix(m.URL, "https://") {
			return NetworkView{}, errors.New("GitHub mirrors require HTTPS")
		}
		key := strings.TrimRight(m.URL, "/")
		if key == "" || seen[key] {
			return NetworkView{}, errors.New("镜像地址为空或重复 / Empty or duplicate URL")
		}
		seen[key] = true
		if err := validateAddress(m.URL, false); err != nil {
			return NetworkView{}, err
		}
		if id == "cargo" && !strings.HasPrefix(m.URL, "https://") {
			return NetworkView{}, errors.New("Cargo sparse index requires HTTPS")
		}
	}
	return NetworkView{n, s.proxyHint, s.mirrorHint, s.proxyHint != "", s.mirrorHint != "", defaults}, nil
}
func loadNetwork() (map[string]NetworkConfig, string, error) {
	dir, e := networkDir()
	if e != nil {
		return nil, "", e
	}
	path := filepath.Join(dir, "ToolShelf", "network.json")
	all := map[string]NetworkConfig{}
	data, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return all, path, nil
	}
	if e != nil {
		return nil, path, e
	}
	if json.Unmarshal(data, &all) != nil || all == nil {
		return nil, path, errors.New("网络设置文件无效 / Invalid network settings")
	}
	return all, path, nil
}
func (Service) Network(id string) (NetworkView, error) {
	return readNetwork(id, false)
}

// Keep the editable value empty for inherited settings. Resolve the fallback
// from the same snapshot as the per-manager mirror when starting each command.
func readNetwork(id string, inherit bool) (NetworkView, error) {
	networkLock.Lock()
	defer networkLock.Unlock()
	all, _, e := loadNetwork()
	if e != nil {
		return NetworkView{}, e
	}
	v, err := networkView(id, all[id])
	if err == nil && inherit && v.Proxy == "" {
		// Even sources without their own proxy switch may honour proxy variables
		// in a user process. Privileged helpers may strip these on elevation.
		v.Proxy = all[defaultProxyID].Proxy
		err = validateAddress(v.Proxy, true)
	}
	return v, err
}
func (Service) SaveNetwork(id, proxy, mirror string) (NetworkView, error) {
	return storeNetwork(id, NetworkConfig{Proxy: strings.TrimSpace(proxy), Mirror: strings.TrimSpace(mirror)})
}
func (Service) SaveMirrors(id, proxy string, mirrors []Mirror) (NetworkView, error) {
	return storeNetwork(id, NetworkConfig{Proxy: strings.TrimSpace(proxy), Mirrors: mirrors})
}
func storeNetwork(id string, n NetworkConfig) (NetworkView, error) {
	v, e := networkView(id, n)
	if e != nil {
		return v, e
	}
	networkLock.Lock()
	defer networkLock.Unlock()
	all, path, e := loadNetwork()
	if e != nil {
		return v, e
	}
	if n.Proxy == "" && n.Mirror == "" && (n.Mirrors == nil || id == defaultProxyID) {
		delete(all, id)
	} else {
		all[id] = n
	}
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return v, e
	}
	f, e := os.CreateTemp(dir, ".network-*.tmp")
	if e != nil {
		return v, e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(all)
	closeErr := f.Close()
	if e != nil {
		return v, e
	}
	if closeErr != nil {
		return v, closeErr
	}
	return v, os.Rename(f.Name(), path)
}
func networkArgs(id, program string, args []string) ([]string, []string, error) {
	attempts, e := networkAttempts(id, program, args)
	if e != nil {
		return nil, nil, e
	}
	return attempts[0].args, attempts[0].env, nil
}

type networkAttempt struct {
	args  []string
	env   []string
	label string
}

func networkAttempts(id, program string, args []string) ([]networkAttempt, error) {
	s, ok := networkSource(id)
	if !ok {
		return []networkAttempt{{args: args}}, nil
	}
	v, e := readNetwork(id, true)
	if e != nil {
		return nil, e
	}
	var out []networkAttempt
	add := func(mirror, label string) error {
		a, env, err := applyNetwork(s, id, program, slices.Clone(args), NetworkConfig{Proxy: v.Proxy, Mirror: mirror})
		if err != nil {
			return err
		}
		out = append(out, networkAttempt{a, env, label})
		return nil
	}
	_, official := mirrorDefaults(id)
	if v.MirrorEnabled && mirrorCommand(id, args) {
		for _, m := range v.Mirrors {
			if m.Enabled && (official == "" || !strings.EqualFold(strings.TrimRight(m.URL, "/"), strings.TrimRight(official, "/"))) {
				if err := add(m.URL, m.URL); err != nil {
					return nil, err
				}
			}
		}
		if len(out) > 0 {
			if id == "cargo" {
				official = ""
			} // Cargo's built-in index cannot replace itself.
			label := official
			if label == "" {
				label = "default"
			}
			if err := add(official, label); err != nil {
				return nil, err
			}
			return out, nil
		}
	}
	if err := add("", ""); err != nil {
		return nil, err
	}
	return out, nil
}
func applyNetwork(s networkSpec, id, program string, args []string, n NetworkConfig) ([]string, []string, error) {
	if n.Proxy == "" && n.Mirror == "" {
		return args, nil, nil
	}
	var env []string
	set := func(value string, keys ...string) {
		if value != "" {
			for _, key := range keys {
				env = append(env, key+"="+value)
			}
		}
	}
	set(n.Proxy, "HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy")
	if s.apply != nil {
		a, b, e := s.apply(program, args, n)
		return a, append(env, b...), e
	}
	switch id {
	case "npm", "pnpm", "mise", "bun":
		set(n.Proxy, "npm_config_proxy", "npm_config_https_proxy")
		set(n.Mirror, "npm_config_registry", "NPM_CONFIG_REGISTRY")
		if id == "pnpm" || id == "mise" {
			set(n.Mirror, "pnpm_config_registry")
			set(n.Proxy, "pnpm_config_proxy", "pnpm_config_https_proxy")
		}
		if id == "bun" && n.Mirror != "" && len(args) > 0 && (args[0] == "add" || args[0] == "update") {
			args = append(args, "--registry", n.Mirror)
		}
	case "pipx", "uv":
		set(n.Mirror, "PIP_INDEX_URL", "UV_DEFAULT_INDEX", "UV_INDEX_URL")
		set(n.Proxy, "PIP_PROXY")
	case "cargo":
		set(n.Proxy, "CARGO_HTTP_PROXY")
		if n.Mirror != "" && len(args) > 1 && args[0] == "install" && args[1] != "--list" {
			index := "sparse+" + strings.TrimRight(n.Mirror, "/") + "/"
			args = append([]string{"--config", `source.crates-io.replace-with="toolshelf"`, "--config", `source.toolshelf.registry="` + index + `"`}, args...)
		}
	case "dotnet":
		if n.Mirror != "" && len(args) > 1 && args[0] == "tool" && (args[1] == "install" || args[1] == "update") {
			args = append(args, "--add-source", n.Mirror)
		}
	}
	return args, env, nil
}

// Keep the logical manager identity when routing through mise or a launcher.
func sourceFor(program string, args []string) string {
	id := strings.TrimSuffix(strings.ToLower(filepath.Base(program)), ".exe")
	if id == "mise" && len(args) > 2 && args[0] == "exec" && args[1] == "--" {
		return args[2]
	}
	if id == "cmd" && len(args) > 2 {
		return strings.TrimSuffix(args[2], ".cmd")
	}
	if id == "pwsh" || id == "powershell" {
		for _, arg := range args {
			if strings.EqualFold(filepath.Base(arg), "scoop.ps1") {
				return "scoop"
			}
		}
	}
	if id == "apt-get" {
		return "apt"
	}
	return id
}
