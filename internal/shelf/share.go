package shelf

import (
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Only selectors cross the bridge. Source files and destinations are always
// resolved from a fresh inventory, both for preview and at queue execution.
type ShareRequest struct {
	Manager     string `json:"manager"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Tool        string `json:"tool"`
	Environment string `json:"environment"`
	Target      string `json:"target"`
}
type SharePlan struct {
	Mise   bool   `json:"mise"`
	Target string `json:"target"`
	OnPath bool   `json:"onPath"`
	Shared bool   `json:"shared"`
	source string
	args   []string
}

func miseShareName(manager string, item Item) string {
	if !simple.MatchString(item.Version) || strings.Contains(item.Version, "..") || len(item.Version) > 256 {
		return ""
	}
	backend, pkg := manager, item.Name
	switch manager {
	case "go":
		if !goVersion.MatchString(item.Version) {
			return ""
		}
		pkg = item.Command
	case "npm", "pnpm", "bun":
		if !validNameForShare("npm", pkg) {
			return ""
		}
		backend = "npm"
	case "uv", "pipx":
		backend = "pypi"
	case "cargo", "dotnet":
	default:
		return ""
	}
	name := backend + ":" + pkg
	if !validName("mise", name) {
		return ""
	}
	return name
}

func planMiseShare(m string, src Item, cmd runner) (SharePlan, error) {
	name := miseShareName(m, src)
	if name == "" {
		return SharePlan{}, nil
	}
	backends, err := cmd(10*time.Second, "mise", "backends")
	backend, _, _ := strings.Cut(name, ":")
	if err != nil || !slices.Contains(strings.Fields(backends), backend) {
		return SharePlan{}, nil
	}
	rows, err := miseItems(cmd)
	if err != nil {
		return SharePlan{}, err
	}
	p := SharePlan{Mise: true, Target: name + "@" + src.Version, source: src.Path}
	for _, r := range rows {
		if r.Name != name || !r.Active {
			continue
		}
		if r.Linked || strings.TrimPrefix(r.Version, "v") != strings.TrimPrefix(src.Version, "v") {
			return SharePlan{}, errors.New("mise 已管理其他版本或链接，请在 mise 中切换版本")
		}
		p.Shared = true
	}
	return p, nil
}

func (Service) PreviewShare(req ShareRequest) (SharePlan, error) { return planShare(req, execute) }
func (Service) EnqueueShare(req ShareRequest) (int, error) {
	if req.Target == "" || len(req.Target) > 4096 || len(req.Tool) > 32 || len(req.Environment) > 128 {
		return 0, errors.New("请先确认共享目录")
	}
	j, err := jobs.submitTask(req.Manager, "share", req.Name, req.Version, &req)
	if err != nil {
		return 0, err
	}
	return j.task.ID, nil
}

func npmSharedDirs() (prefix, bin, modules string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", "", err
	}
	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		if !filepath.IsAbs(appData) {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		prefix = filepath.Join(appData, "npm")
		return prefix, prefix, filepath.Join(prefix, "node_modules"), nil
	}
	prefix = filepath.Join(home, ".local")
	return prefix, filepath.Join(prefix, "bin"), filepath.Join(prefix, "lib", "node_modules"), nil
}
func sharedNPM(cmd runner) ([]Item, error) {
	prefix, _, modules, err := npmSharedDirs()
	if err != nil {
		return nil, err
	}
	if _, e := os.Stat(modules); os.IsNotExist(e) {
		return []Item{}, nil
	}
	raw, err := cmd(time.Minute, "npm", "list", "-g", "--depth=0", "--json", "--long", "--prefix", prefix)
	if err != nil {
		return nil, err
	}
	rows, err := nodeItems("npm", raw)
	for i := range rows {
		rows[i].Active = false
	}
	return rows, err
}

func planShare(req ShareRequest, cmd runner) (SharePlan, error) {
	var p SharePlan
	m, n, v := req.Manager, req.Name, req.Version
	if m != "go" && len(environmentTools[m]) == 0 {
		return p, errors.New("此管理器不支持共享工具")
	}
	if len(v) > 256 || v == "" || len(n) > 240 || strings.Contains(n, "..") {
		return p, errors.New("无效的工具或版本")
	}
	var rows []Item
	var err error
	if m == "go" {
		env, e := goEnv(cmd)
		if e != nil {
			return p, e
		}
		if paths := filepath.SplitList(env.GOPATH); len(paths) > 0 && filepath.IsAbs(paths[0]) {
			p.Target = filepath.Join(paths[0], "bin")
		}
		rows, err = env.tools(cmd)
	} else if req.Tool != "" {
		rows, err = environmentList(m, req.Tool, req.Environment, cmd)
	} else {
		rows, err = inventory(m, cmd)
	}
	if err != nil {
		return p, err
	}
	var src *Item
	for i := range rows {
		r := &rows[i]
		if r.Name == n && r.Version == v && !r.Linked && (m != "go" || r.GoEnv == req.Environment) {
			src = r
			break
		}
	}
	if src == nil {
		return p, errors.New("未找到对应的非链接工具，请刷新清单")
	}
	p.source = src.Path
	if hasProgram("mise") {
		plan, e := planMiseShare(m, *src, cmd)
		if e != nil || plan.Mise {
			return plan, e
		}
	}
	if m == "go" {
		if p.Target == "" {
			return p, errors.New("未找到 GOPATH")
		}
		dest := filepath.Join(p.Target, filepath.Base(src.Path))
		if info, e := os.Lstat(dest); e == nil {
			orig, err := os.Stat(src.Path)
			if err != nil {
				return p, err
			}
			if !os.SameFile(info, orig) && !sameGoBuild(dest, info, *src) {
				return p, errors.New("共享目录中已存在同名文件，不会覆盖")
			}
			p.Shared = true
		} else if !os.IsNotExist(e) {
			return p, e
		}
	} else {
		if !simple.MatchString(v) || strings.Contains(v, "..") || !validNameForShare(m, n) {
			return p, errors.New("不支持此工具的名称或版本")
		}
		var global []Item
		if m == "npm" {
			prefix, bin, _, e := npmSharedDirs()
			if e != nil {
				return p, e
			}
			p.Target = bin
			global, err = sharedNPM(cmd)
			p.args = []string{"install", "-g", "--prefix", prefix, n + "@" + v}
		} else {
			if req.Tool == "" {
				global = rows
			} else {
				global, err = inventory(m, cmd)
			}
			if err == nil {
				p.Target, p.args, err = sharedCommand(m, n, v, cmd)
			}
		}
		if err != nil {
			return p, err
		}
		for _, r := range global {
			if strings.EqualFold(r.Name, n) {
				if r.Linked || r.Version != v {
					return p, errors.New("共享目录中有其他版本或链接，不会覆盖")
				}
				p.Shared = true
				break
			}
		}
	}
	if !filepath.IsAbs(p.Target) {
		return p, errors.New("无法确认共享工具目录")
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) && resolved(dir) == resolved(p.Target) {
			p.OnPath = true
			break
		}
	}
	return p, nil
}
func sameGoBuild(dest string, info os.FileInfo, src Item) bool {
	if !info.Mode().IsRegular() {
		return false
	}
	bi, err := buildinfo.ReadFile(dest)
	return err == nil && bi.Path == src.Command && bi.Main.Version == src.Version && bi.Main.Path == src.module
}

func validNameForShare(m, n string) bool {
	if m == "npm" || m == "pnpm" {
		return validName(m, n) && n != "npm" && n != "pnpm" && n != "corepack" && n != "node"
	}
	return devToolName(m, n) && !strings.EqualFold(m, n)
}
func sharedCommand(m, n, v string, cmd runner) (string, []string, error) {
	switch m {
	case "pnpm":
		dir, e := cmd(15*time.Second, m, "bin", "-g")
		return strings.TrimSpace(dir), []string{"add", "-g", n + "@" + v}, e
	case "cargo":
		return devToolRoot("CARGO_INSTALL_ROOT", "CARGO_HOME", ".cargo", "bin"), []string{"install", n, "--version", "=" + v}, nil
	case "dotnet":
		return devToolRoot("DOTNET_CLI_HOME", "", ".dotnet", "tools"), []string{"tool", "install", "--global", n, "--version", v}, nil
	case "uv":
		dir, e := idle.extraCmd("uv", "tool", "dir", "--bin")
		return strings.TrimSpace(dir), []string{"tool", "install", n + "==" + v}, e
	case "pipx":
		dir, e := idle.extraCmd("pipx", "environment", "--value", "PIPX_BIN_DIR")
		return strings.TrimSpace(dir), []string{"install", n + "==" + v}, e
	case "bun":
		dir, e := idle.extraCmd("bun", "pm", "bin", "-g")
		return strings.TrimSpace(dir), []string{"add", "--global", n + "@" + v}, e
	}
	return "", nil, errors.New("不支持的共享目录")
}
func (op operation) shareTool(req ShareRequest) (string, error) {
	p, err := planShare(req, op.execute)
	if err != nil {
		return "", err
	}
	if p.Target != req.Target || p.Shared {
		return "", errors.New("共享目录或工具状态已变化，请重新确认")
	}
	if err := op.ctx.Err(); err != nil {
		return "", err
	}
	if p.Mise {
		// Never retry via a second installer after a potentially partial mutation.
		return op.execute(10*time.Minute, "mise", "use", "-g", "--pin", p.Target)
	}
	switch req.Manager {
	case "go":
		err = copyGoTool(p.source, p.Target)
	case "npm", "pnpm":
		_, err = op.execute(10*time.Minute, req.Manager, p.args...)
	default:
		_, err = op.runExtraMutation(req.Manager, p.args)
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s %s · %s", req.Name, req.Version, p.Target), nil
}

// Publish a complete executable without replacing an existing command.
func copyGoTool(source, dir string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	out, err := os.CreateTemp(dir, ".toolshelf-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Chmod(0755)
	}
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(out.Name(), filepath.Join(dir, filepath.Base(source)))
}
