// Package shelf manages global tools, independently of the GUI's working directory.
package shelf

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Item struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Path        string `json:"path"`
	Active      bool   `json:"active"`
	Linked      bool   `json:"linked"`
	Group       string `json:"group,omitempty"`
	Referenced  bool   `json:"referenced,omitempty"`
	OwnerUpdate bool   `json:"ownerUpdate,omitempty"`
	Pinned      bool   `json:"pinned,omitempty"`
	Command     string `json:"command,omitempty"`
	GoEnv       string `json:"goEnv,omitempty"`
	module      string
}

type Service struct{}

func (Service) Managers() []string {
	ids := append([]string{"mise", "npm", "pnpm"}, platformManagers()...)
	if hasProgram("go") || hasProgram("mise") && miseHasGo() {
		ids = append(ids, "go")
	}
	return append(ids, extraManagers()...)
}

func (Service) List(manager string) ([]Item, error) {
	return inventory(manager, execute)
}

// Keep the synchronous API on the same FIFO as background requests.
func (Service) Run(manager, action, name, version string) (string, error) {
	job, err := jobs.submit(manager, action, name, version)
	if err != nil {
		return "", err
	}
	<-job.done
	return job.output, job.err
}

type listFunc func(string) ([]Item, error)
type runner func(time.Duration, string, ...string) (string, error)

var (
	simple     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+-]*$`)
	npmName    = regexp.MustCompile(`^(@[A-Za-z0-9][A-Za-z0-9_.-]*/)?[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	moduleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)+$`)
)

func validName(manager, name string) bool {
	if len(name) > 240 || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
		return false
	}
	switch manager {
	case "npm", "pnpm":
		return npmName.MatchString(name)
	case "mise":
		backend, pkg, ok := strings.Cut(name, ":")
		if !ok {
			return simple.MatchString(name)
		}
		switch backend {
		case "npm":
			return npmName.MatchString(pkg)
		case "go", "github", "gitlab", "aqua", "ubi":
			return moduleName.MatchString(pkg)
		case "cargo", "pypi", "gem", "dotnet", "conda":
			return simple.MatchString(pkg)
		}
	}
	return platformName(manager, name)
}

func run(manager, action, name, version string, list listFunc, exec runner) (string, error) {
	return idle.run(manager, action, name, version, list, exec)
}
func (op operation) run(manager, action, name, version string, list listFunc, exec runner) (string, error) {
	if manager == "go" {
		return runGoTool(action, name, version, exec)
	}
	if isExtra(manager) {
		return op.extraRun(manager, action, name, version)
	}
	// Native package version labels may contain epochs or distribution suffixes.
	// Only compare these against the inventory, never pass them as shell input.
	strictVersion := action == "install" || manager == "mise" || manager == "npm" || manager == "pnpm"
	if !validName(manager, name) || (version != "" && (len(version) > 256 || strings.ContainsAny(version, "\x00\r\n") || (strictVersion && (!simple.MatchString(version) || strings.Contains(version, "..") || strings.HasSuffix(version, "."))))) {
		return "", errors.New("不支持的管理器、包名或版本格式")
	}
	switch action {
	case "use":
		if manager != "mise" || version == "" {
			return "", errors.New("仅可切换已安装的 mise 版本")
		}
	case "remove":
		if version == "" {
			return "", errors.New("移除时需要指定完整版本")
		}
	case "install", "update":
	default:
		return "", errors.New("不支持的操作")
	}
	if manager == "npm" && (strings.EqualFold(name, "npm") || strings.EqualFold(name, "pnpm")) {
		return "", errors.New("npm 和 pnpm 为现有全局工具提供入口，请通过 mise 管理")
	}
	if manager != "mise" && manager != "npm" && manager != "pnpm" && manager != "winget" && action == "install" && version != "" {
		return "", errors.New("该来源仅支持安装默认版本")
	}
	target := name
	if version != "" {
		target += "@" + version
	}
	if action != "install" || manager != "mise" {
		items, err := list(manager)
		if err != nil {
			return "", err
		}
		matchName := name
		if manager != "npm" && manager != "pnpm" && manager != "mise" {
			matchName = filepath.Base(name)
		}
		if strings.EqualFold(matchName, "mise") && action == "remove" {
			return "", errors.New("不能在管理器中卸载 mise 本身")
		}
		found := false
		for _, it := range items {
			if !strings.EqualFold(it.Name, matchName) {
				continue
			}
			if action != "install" && version != "" && version != it.Version {
				continue
			}
			if action == "update" && !it.Active {
				continue
			}
			if manager == "mise" && name != it.Name {
				continue
			}
			found = true
			if action == "remove" && it.Active && manager == "mise" {
				return "", errors.New("当前全局版本正在使用，请先切换版本")
			}
			if manager != "mise" && action != "install" && !it.Active {
				return "", errors.New("历史版本仅供查看")
			}
			if it.Linked && !(manager == "mise" && action == "use") && !(action == "update" && it.OwnerUpdate && it.Active && it.Referenced) {
				return "", errors.New("此安装是链接或仍被 mise 引用，请先解除关联")
			}
		}
		if !found && action != "install" {
			return "", errors.New("未找到对应的已安装版本，或该版本未激活，请刷新列表")
		}
	}
	var args []string
	switch manager {
	case "mise":
		switch action {
		case "install", "use":
			args = []string{"use", "-g", "--pin", target}
		case "update":
			args = []string{"upgrade", "--global", "--bump", "--no-prune", name}
		case "remove":
			args = []string{"uninstall", target}
		}
	case "npm", "pnpm":
		switch action {
		case "install":
			args = []string{"install", "-g", target}
			if manager == "pnpm" {
				args[0] = "add"
			}
		case "update":
			args = []string{"update", "-g", name}
			if manager == "pnpm" {
				args = append(args, "--latest")
			}
		case "remove":
			args = []string{"uninstall", "-g", name}
			if manager == "pnpm" {
				args[0] = "remove"
			}
		}
	default:
		var err error
		args, err = platformArgs(manager, action, name, version)
		if err != nil {
			return "", err
		}
	}
	output, err := exec(10*time.Minute, manager, args...)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(output) == "" {
		output = fmt.Sprintf("%s %s · %s 操作完成", manager, action, name)
	}
	return output, nil
}

// Tool roots are compared at path-component boundaries. A node runtime may
// contain many unrelated npm packages, so only protect descendants of the
// package being removed, not arbitrary neighbours of a referenced directory.
func contains(root, path string) bool {
	if root == "" || path == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
