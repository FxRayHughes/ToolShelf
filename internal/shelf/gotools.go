package shelf

import (
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func miseHasGo() bool {
	out, err := execute(5*time.Second, "mise", "ls", "go", "--installed", "--json")
	var rows []json.RawMessage
	return err == nil && json.Unmarshal([]byte(out), &rows) == nil && len(rows) > 0
}

type goEnvironment struct{ GOBIN, GOPATH, GOVERSION string }

func (e goEnvironment) bin() string {
	if e.GOBIN != "" {
		return e.GOBIN
	}
	if paths := filepath.SplitList(e.GOPATH); len(paths) > 0 && paths[0] != "" {
		return filepath.Join(paths[0], "bin")
	}
	return ""
}

var goVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+incompatible)?$`)
var goMajor = regexp.MustCompile(`^v[1-9][0-9]*$`)

func goCommand(pkg string) string {
	if len(pkg) > 240 || !moduleName.MatchString(pkg) || strings.Contains(pkg, "..") {
		return ""
	}
	domain, _, _ := strings.Cut(pkg, "/")
	if !strings.Contains(domain, ".") {
		return ""
	}
	for _, part := range strings.Split(pkg, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") {
			return ""
		}
	}
	name := path.Base(pkg)
	if goMajor.MatchString(name) {
		name = path.Base(path.Dir(pkg))
	}
	if !simple.MatchString(name) || strings.EqualFold(name, "go") || strings.EqualFold(name, "gofmt") || strings.EqualFold(name, "mise") {
		return ""
	}
	return name
}

func goEnv(cmd runner) (goEnvironment, error) {
	var env goEnvironment
	raw, err := cmd(15*time.Second, "go", "env", "-json", "GOBIN", "GOPATH", "GOVERSION")
	if err != nil {
		return env, err
	}
	if err = json.Unmarshal([]byte(raw), &env); err != nil {
		return env, err
	}
	if !filepath.IsAbs(env.bin()) {
		return env, errors.New("无法确定 Go 安装目录")
	}
	return env, nil
}

func goTools(cmd runner) ([]Item, error) {
	env, err := goEnv(cmd)
	if err != nil {
		return nil, err
	}
	return env.tools(cmd)
}

func (env goEnvironment) tools(cmd runner) ([]Item, error) {
	var refs []Item
	var err error
	if hasProgram("mise") {
		refs, err = miseItems(cmd)
		if err != nil {
			return nil, err
		}
	}
	return scanGoTools(env, refs)
}

// Read embedded module metadata, never execute discovered binaries. Only the
// current go install destination is writable; older toolchains are read-only.
func scanGoTools(env goEnvironment, refs []Item) ([]Item, error) {
	rows := []Item{}
	seen := map[string]bool{}
	scan := func(dir, label string, active bool) error {
		if !filepath.IsAbs(dir) {
			return nil
		}
		dir = resolved(dir)
		key := dir
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return nil
		}
		seen[key] = true
		files, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, f := range files {
			if !f.Type().IsRegular() {
				continue
			}
			name := f.Name()
			if runtime.GOOS == "windows" {
				if !strings.EqualFold(filepath.Ext(name), ".exe") {
					continue
				}
				name = name[:len(name)-4]
			} else if stat, e := f.Info(); e != nil || stat.Mode()&0111 == 0 {
				continue
			}
			if name == "go" || name == "gofmt" {
				continue
			}
			file := filepath.Join(dir, f.Name())
			bi, e := buildinfo.ReadFile(file)
			if e != nil || bi.Main.Path == "" || bi.Main.Version == "" || goCommand(bi.Path) != name || (bi.Path != bi.Main.Path && !strings.HasPrefix(bi.Path, bi.Main.Path+"/")) {
				continue
			}
			row := Item{Name: name, Command: bi.Path, module: bi.Main.Path, Version: bi.Main.Version, Path: file, GoEnv: label, Active: active}
			for _, ref := range refs {
				if ref.Linked && contains(ref.Path, file) {
					row.Linked = true
					break
				}
			}
			rows = append(rows, row)
		}
		return nil
	}
	if err := scan(env.bin(), env.GOVERSION, true); err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if ref.Name == "go" && ref.Path != "" {
			if err := scan(filepath.Join(ref.Path, "bin"), "go"+ref.Version, false); err != nil {
				return nil, err
			}
		}
	}
	for _, p := range filepath.SplitList(env.GOPATH) {
		if err := scan(filepath.Join(p, "bin"), "GOPATH", false); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func runGoTool(action, pkg, version string, cmd runner) (string, error) {
	name := goCommand(pkg)
	if name == "" || (action != "install" && action != "update" && action != "remove") {
		return "", errors.New("请输入有效的 Go 命令包完整路径")
	}
	if action == "install" && version != "" && version != "latest" && !goVersion.MatchString(version) {
		return "", errors.New("Go 版本格式应为 v1.2.3")
	}
	env, err := goEnv(cmd)
	if err != nil {
		return "", err
	}
	filename := name
	if runtime.GOOS == "windows" {
		filename += ".exe"
	}
	dest := filepath.Join(resolved(env.bin()), filename)
	if _, e := os.Lstat(dest); e == nil || !os.IsNotExist(e) || action != "install" {
		rows, err := env.tools(cmd)
		if err != nil {
			return "", err
		}
		found := false
		for _, row := range rows {
			if row.Active && row.Path == dest && row.Command == pkg && !row.Linked && (action == "install" || row.Version == version) {
				found = true
				break
			}
		}
		if !found {
			return "", errors.New("目标不是当前 Go 环境中可管理的同名工具，请刷新列表")
		}
	}
	if action == "remove" {
		if err := os.Remove(dest); err != nil {
			return "", err
		}
		return fmt.Sprintf("已移除 %s", name), nil
	}
	if action == "update" || version == "" {
		version = "latest"
	}
	return cmd(10*time.Minute, "go", "install", pkg+"@"+version)
}

func goUpdates(items []Item, cmd runner) (map[string]Update, error) {
	result := map[string]Update{}
	args := []string{"list", "-m", "-u", "-e", "-json"}
	byModule := map[string][]Item{}
	for _, it := range items {
		if !it.Active || it.Linked || !goVersion.MatchString(it.Version) {
			continue
		}
		key := it.module + "@" + it.Version
		if byModule[key] == nil {
			args = append(args, key)
		}
		byModule[key] = append(byModule[key], it)
	}
	if len(byModule) == 0 {
		return result, nil
	}
	raw, err := cmd(45*time.Second, "go", args...)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	for dec.More() {
		var m struct {
			Path, Version string
			Update        *struct{ Version string }
			Error         *struct{ Err string }
		}
		if err := dec.Decode(&m); err != nil {
			return nil, err
		}
		if m.Error != nil {
			return nil, errors.New(m.Error.Err)
		}
		if m.Update != nil && goVersion.MatchString(m.Update.Version) {
			for _, it := range byModule[m.Path+"@"+m.Version] {
				result[it.Name] = Update{Current: it.Version, Latest: m.Update.Version}
			}
		}
	}
	return result, nil
}
