//go:build darwin || linux

package shelf

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// GUI launches from Finder do not inherit shell startup scripts. Keep the
// inherited search order, then append common Homebrew and user tool paths.
func guiPath() string {
	dirs := filepath.SplitList(os.Getenv("PATH"))
	home, _ := os.UserHomeDir()
	if home != "" {
		for _, p := range []string{".local/bin", ".local/share/pnpm", ".local/share/pnpm/bin", "Library/pnpm", "Library/pnpm/bin", ".cargo/bin", ".bun/bin", "go/bin", ".local/share/mise/shims"} {
			dirs = append(dirs, filepath.Join(home, p))
		}
	}
	dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin", "/usr/local/go/bin", "/opt/local/bin", "/home/linuxbrew/.linuxbrew/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin")
	return strings.Join(dirs, ":")
}
func findProgram(name string) (string, error) {
	if strings.Contains(name, "/") {
		return exec.LookPath(name)
	}
	for _, dir := range filepath.SplitList(guiPath()) {
		if filepath.IsAbs(dir) {
			if p, e := exec.LookPath(filepath.Join(dir, name)); e == nil {
				return p, nil
			}
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}
func resolved(path string) string {
	if path != "" {
		if p, e := filepath.EvalSymlinks(path); e == nil {
			return p
		}
	}
	return path
}
func configureProcess(cmd *exec.Cmd) {
	cmd.Env = append(cmd.Env, "PATH="+guiPath(), "HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_AUTOREMOVE=1", "HOMEBREW_NO_INSTALL_CLEANUP=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
func (op operation) nativeNode(limit time.Duration, m string, args ...string) (string, error) {
	return op.runExternal(limit, m, args...)
}
func (op operation) platformExec(limit time.Duration, m string, args ...string) (string, error) {
	if m == "brew" {
		return op.runExternal(limit, "brew", args...)
	}
	return op.distroExec(limit, m, args...)
}
func platformManagers() []string {
	var ids []string
	if hasProgram("brew") {
		ids = append(ids, "brew")
	}
	return append(ids, distroManagers()...)
}

var brewName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+-]*(@[A-Za-z0-9][A-Za-z0-9_.+-]*)?$`)

func platformName(m, name string) bool {
	if m == "brew" {
		return brewName.MatchString(name)
	}
	return distroName(m, name)
}
func platformArgs(m, action, name, version string) ([]string, error) {
	if m == "brew" {
		verb := map[string]string{"install": "install", "update": "upgrade", "remove": "uninstall"}[action]
		return []string{verb, name}, nil
	}
	return distroArgs(m, action, name)
}
func platformList(m string, cmd runner) ([]Item, error) {
	if m != "brew" {
		return distroList(m, cmd)
	}
	raw, err := cmd(2*time.Minute, m, "info", "--installed", "--json=v2")
	if err != nil {
		return nil, err
	}
	prefix, err := cmd(time.Minute, m, "--prefix")
	if err != nil {
		return nil, err
	}
	var doc struct {
		Formulae []struct {
			Name      string
			Installed []struct{ Version string }
			Linked    string `json:"linked_keg"`
		}
		Casks []struct {
			Token     string
			Installed any
		}
	}
	if err = json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil, err
	}
	var rows []Item
	for _, f := range doc.Formulae {
		for i, k := range f.Installed {
			active := f.Linked == k.Version || (f.Linked == "" && i == len(f.Installed)-1)
			rows = append(rows, Item{Name: f.Name, Version: k.Version, Active: active, Path: resolved(filepath.Join(prefix, "Cellar", f.Name, k.Version))})
		}
	}
	for _, c := range doc.Casks {
		versions := []string{}
		switch v := c.Installed.(type) {
		case string:
			versions = append(versions, v)
		case []any:
			for _, s := range v {
				if str, ok := s.(string); ok {
					versions = append(versions, str)
				}
			}
		}
		for i, v := range versions {
			rows = append(rows, Item{Name: c.Token, Version: v, Active: i == len(versions)-1, Path: resolved(filepath.Join(prefix, "Caskroom", c.Token, v))})
		}
	}
	return rows, nil
}
func platformReference(m string, item, ref Item) bool {
	if m == "npm" || m == "pnpm" {
		return false
	}
	if m == "brew" && item.Path != "" && contains(filepath.Dir(item.Path), ref.Path) {
		return true
	}
	name, _, _ := strings.Cut(item.Name, ":")
	name, _, _ = strings.Cut(name, "@")
	if ref.Name == name {
		return true
	}
	switch name {
	case "golang":
		return ref.Name == "go"
	case "nodejs":
		return ref.Name == "node"
	case "openjdk":
		return ref.Name == "java"
	}
	return false
}
func missingSource(m string) error { return fmt.Errorf("该平台不支持来源 %q", m) }
