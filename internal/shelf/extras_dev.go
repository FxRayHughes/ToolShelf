package shelf

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// These inventories describe explicitly installed tools, never the environment's
// complete dependency graph. In particular pipx's injected packages are omitted.
func init() {
	for _, id := range []string{"cargo", "dotnet", "pipx", "uv", "bun"} {
		registerExtra(id, id, func(op operation) ([]Item, error) { return listDevTools(id, op.extraCmd) }, func(action, name string) ([]string, error) { return devToolArgs(id, action, name) })
	}
}

var (
	devPackageName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9_.-]*[A-Za-z0-9])?$`)
	devCrateName   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)
	devBunName     = regexp.MustCompile(`^(@[A-Za-z0-9][A-Za-z0-9_.-]*/)?[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	devVersionLine = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_.-]*) v([0-9][^\s:]*)(?: (\(.*\)))?:?$`)
	devColor       = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

func devToolName(id, name string) bool {
	if len(name) > 214 || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
		return false
	}
	switch id {
	case "cargo":
		return devCrateName.MatchString(name)
	case "bun":
		return devBunName.MatchString(name)
	case "dotnet", "pipx", "uv":
		return devPackageName.MatchString(name)
	}
	return false
}

func devToolArgs(id, action, name string) ([]string, error) {
	if !devToolName(id, name) {
		return nil, fmt.Errorf("%s 软件包名称无效", id)
	}
	if action != "install" && action != "update" && action != "remove" {
		return nil, fmt.Errorf("不支持的操作 %q", action)
	}
	verb := map[string]string{"install": "install", "update": "upgrade", "remove": "uninstall"}[action]
	switch id {
	case "cargo":
		// cargo install resolves newer releases without overwriting unrelated binaries with --force.
		if action == "update" {
			verb = "install"
		}
		return []string{verb, name}, nil
	case "dotnet":
		if action == "update" {
			verb = "update"
		}
		return []string{"tool", verb, "--global", name}, nil
	case "pipx":
		return []string{verb, name}, nil
	case "uv":
		return []string{"tool", verb, name}, nil
	case "bun":
		switch action {
		case "install":
			return []string{"add", "--global", name}, nil
		case "update":
			return []string{"update", "--global", "--latest", name}, nil
		case "remove":
			return []string{"remove", "--global", name}, nil
		}
	}
	return nil, fmt.Errorf("未知管理器 %q", id)
}

func listDevTools(id string, cmd func(string, ...string) (string, error)) ([]Item, error) {
	args, ok := map[string][]string{
		"cargo": {"install", "--list"}, "dotnet": {"tool", "list", "--global"},
		"pipx": {"list", "--json"}, "uv": {"tool", "list"}, "bun": {"pm", "ls", "--global"},
	}[id]
	if !ok {
		return nil, fmt.Errorf("未知管理器 %q", id)
	}
	out, err := cmd(id, args...)
	if err != nil {
		// Bun exits 1 before the first global install. Do not hide other errors.
		if id == "bun" && strings.Contains(out+err.Error(), "No package.json was found for directory") {
			return []Item{}, nil
		}
		return nil, err
	}
	out = devColor.ReplaceAllString(out, "")
	rows := []Item{}
	add := func(name, version, path string, linked bool) {
		if devToolName(id, name) && version != "" {
			rows = append(rows, Item{Name: name, Version: version, Path: path, Active: true, Linked: linked})
		}
	}
	switch id {
	case "pipx":
		var data struct {
			Venvs map[string]struct {
				Metadata struct {
					Main struct {
						Version string            `json:"package_version"`
						Apps    []json.RawMessage `json:"app_paths"`
					} `json:"main_package"`
				} `json:"metadata"`
			} `json:"venvs"`
		}
		if err := json.Unmarshal([]byte(out), &data); err != nil {
			return nil, fmt.Errorf("pipx 清单格式无效: %w", err)
		}
		for name, env := range data.Venvs {
			pkg := env.Metadata.Main
			path := ""
			if len(pkg.Apps) > 0 {
				var app string
				if json.Unmarshal(pkg.Apps[0], &app) != nil {
					var obj struct {
						Path string `json:"__Path__"`
					}
					if json.Unmarshal(pkg.Apps[0], &obj) == nil {
						app = obj.Path
					}
				}
				if filepath.IsAbs(app) {
					path = filepath.Dir(filepath.Dir(app))
				}
			}
			add(name, pkg.Version, path, false)
		}
	case "cargo", "uv":
		for _, line := range strings.Split(out, "\n") {
			m := devVersionLine.FindStringSubmatch(strings.TrimRight(line, " \r"))
			if m == nil {
				continue
			}
			path := ""
			if id == "cargo" {
				path = devToolRoot("CARGO_INSTALL_ROOT", "CARGO_HOME", ".cargo", "bin")
			}
			add(m[1], m[2], path, m[3] != "")
		}
		if id == "uv" && len(rows) > 0 {
			if dir, e := cmd("uv", "tool", "dir"); e == nil && filepath.IsAbs(strings.TrimSpace(dir)) {
				for i := range rows {
					rows[i].Path = filepath.Join(strings.TrimSpace(dir), rows[i].Name)
				}
			}
		}
	case "dotnet":
		// The column headings are localized. Only consume rows after the ruler.
		table := false
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "---") {
				table = true
				continue
			}
			fields := strings.Fields(line)
			if table && len(fields) >= 3 && fields[1][0] >= '0' && fields[1][0] <= '9' {
				add(fields[0], fields[1], devToolRoot("DOTNET_CLI_HOME", "", ".dotnet", "tools"), false)
			}
		}
	case "bun":
		dir := ""
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimRight(line, " \r")
			if root, _, found := strings.Cut(line, " node_modules ("); found && filepath.IsAbs(root) {
				dir = filepath.Join(root, "node_modules")
				continue
			}
			// Only root branches are direct packages. Never trim indentation here.
			if !strings.HasPrefix(line, "├── ") && !strings.HasPrefix(line, "└── ") {
				continue
			}
			pkg := strings.TrimSpace(line[len("├── "):])
			i := strings.LastIndexByte(pkg, '@')
			if i <= 0 {
				continue
			}
			name, version := pkg[:i], pkg[i+1:]
			path := ""
			if dir != "" {
				path = filepath.Join(dir, name)
			}
			add(name, version, path, strings.Contains(version, ":"))
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows, nil
}

func devToolRoot(primary, secondary, subdir, leaf string) string {
	root := os.Getenv(primary)
	if secondary != "" {
		if root == "" {
			root = os.Getenv(secondary)
		}
		if root != "" {
			return filepath.Join(root, leaf)
		}
	}
	if root == "" {
		root, _ = os.UserHomeDir()
	}
	if root == "" {
		return ""
	}
	return filepath.Join(root, subdir, leaf)
}
