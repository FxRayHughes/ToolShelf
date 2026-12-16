package shelf

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func findProgram(name string) (string, error) { return exec.LookPath(name) }
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Cancel = func() error {
		stop, done := context.WithTimeout(context.Background(), 4*time.Second)
		defer done()
		kill := exec.CommandContext(stop, filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = cmd.SysProcAttr
		if kill.Run() != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
func shellProgram() string {
	if hasProgram("pwsh.exe") {
		return "pwsh.exe"
	}
	return "powershell.exe"
}
func (op operation) nativeNode(limit time.Duration, m string, args ...string) (string, error) {
	if path, err := findProgram(m + ".exe"); err == nil {
		return op.runExternal(limit, path, args...)
	}
	// npm/pnpm ship .cmd launchers. All arguments reaching this entry point
	// are validated package identifiers/versions or fixed switches.
	if _, err := findProgram(m + ".cmd"); err != nil {
		return "", err
	}
	return op.runExternal(limit, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), append([]string{"/d", "/c", m + ".cmd"}, args...)...)
}
func (op operation) platformExec(limit time.Duration, m string, args ...string) (string, error) {
	switch m {
	case "winget":
		return op.runExternal(limit, "winget.exe", args...)
	case "scoop":
		launcher, err := findProgram("scoop.ps1")
		if err != nil {
			return "", err
		}
		return op.runExternal(limit, shellProgram(), append([]string{"-NoLogo", "-NoProfile", "-NonInteractive", "-File", launcher}, args...)...)
	}
	return "", fmt.Errorf("Windows 不支持来源 %q", m)
}
func platformManagers() []string {
	var ids []string
	if hasProgram("scoop.ps1") && hasProgram(shellProgram()) {
		ids = append(ids, "scoop")
	}
	if hasProgram("winget.exe") {
		ids = append(ids, "winget")
	}
	return ids
}
func platformName(m, name string) bool {
	switch m {
	case "scoop":
		return simple.MatchString(name) || (strings.Count(name, "/") == 1 && moduleName.MatchString(name))
	case "winget":
		return simple.MatchString(name) && strings.Contains(name, ".")
	}
	return false
}
func platformArgs(m, action, name, version string) ([]string, error) {
	switch m {
	case "scoop":
		if action == "remove" {
			action = "uninstall"
		}
		return []string{action, name}, nil
	case "winget":
		verb := map[string]string{"install": "install", "update": "upgrade", "remove": "uninstall"}[action]
		if action == "remove" && strings.EqualFold(name, "Microsoft.AppInstaller") {
			return nil, fmt.Errorf("WinGet 不能移除自身")
		}
		args := []string{verb, "--id", name, "--exact", "--source", "winget", "--disable-interactivity"}
		if version != "" && action != "update" {
			if !simple.MatchString(version) || strings.EqualFold(version, "unknown") {
				return nil, fmt.Errorf("WinGet 版本不明确，请在终端核实后操作")
			}
			args = append(args, "--version", version)
		}
		return args, nil
	}
	return nil, fmt.Errorf("不支持的来源 %q", m)
}
func platformList(m string, cmd runner) ([]Item, error) {
	switch m {
	case "scoop":
		root := os.Getenv("SCOOP")
		if root == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			root = filepath.Join(home, "scoop")
		}
		return scoopItems(filepath.Join(root, "apps"))
	case "winget":
		// Native JSON export avoids locale-dependent, often truncated table rows.
		dir, err := os.MkdirTemp("", "toolshelf-winget-")
		if err != nil {
			return nil, err
		}
		defer os.Remove(dir)
		file := filepath.Join(dir, "packages.json")
		defer os.Remove(file)
		if _, err = cmd(2*time.Minute, m, "export", "--output", file, "--include-versions", "--source", "winget", "--disable-interactivity"); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		return wingetItems(data)
	}
	return nil, fmt.Errorf("Windows 不支持来源 %q", m)
}
func wingetItems(data []byte) ([]Item, error) {
	var doc struct {
		Sources []struct {
			Packages []struct{ PackageIdentifier, Version string }
		}
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(data), "\ufeff")), &doc); err != nil {
		return nil, err
	}
	roots := []string{}
	for _, base := range []string{os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramFiles")} {
		if base == "" {
			continue
		}
		root := filepath.Join(base, "Microsoft", "WinGet", "Packages")
		if base == os.Getenv("ProgramFiles") {
			root = filepath.Join(base, "WinGet", "Packages")
		}
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			if e.IsDir() {
				roots = append(roots, filepath.Join(root, e.Name()))
			}
		}
	}
	rows := []Item{}
	seen := map[string]bool{}
	for _, source := range doc.Sources {
		for _, pkg := range source.Packages {
			if pkg.PackageIdentifier == "" {
				continue
			}
			if pkg.Version == "" {
				pkg.Version = "Unknown"
			}
			key := pkg.PackageIdentifier + "\x00" + pkg.Version
			if seen[key] {
				continue
			}
			seen[key] = true
			item := Item{Name: pkg.PackageIdentifier, Version: pkg.Version, Active: true}
			for _, root := range roots {
				if strings.HasPrefix(strings.ToLower(filepath.Base(root)), strings.ToLower(item.Name)+"_") {
					item.Path = resolved(root)
					break
				}
			}
			rows = append(rows, item)
		}
	}
	return rows, nil
}

// MSI and EXE installs do not expose a path in the export. Account for
// common identities shared with mise as well as portable package paths.
var wingetNames = map[string]string{
	"7zip.7zip": "7zip", "github.cli": "gh", "git.git": "github:git-for-windows/git", "glab.glab": "glab", "golang.go": "go", "google.androidcli": "android-cli", "burntsushi.ripgrep.msvc": "ripgrep", "zig.zig": "zig", "microsoft.visualstudiocode": "vscode-cli", "godotengine.godotengine": "godot", "openjs.nodejs": "node", "openjs.nodejs.lts": "node", "coreybutler.nvmforwindows": "node", "python.pythoninstallmanager": "python",
}

func platformReference(manager string, item, ref Item) bool {
	if manager == "scoop" {
		return contains(filepath.Dir(item.Path), ref.Path)
	}
	if manager != "winget" {
		return false
	}
	id := strings.ToLower(item.Name)
	tool := wingetNames[id]
	switch {
	case strings.HasPrefix(id, "python.python."):
		tool = "python"
	case strings.HasPrefix(id, "microsoft.dotnet.sdk."):
		tool = "dotnet"
	case strings.Contains(id, "jdk") || strings.HasPrefix(id, "azul.zulu."):
		tool = "java"
	}
	return strings.EqualFold(ref.Name, tool) || strings.EqualFold(ref.Name, id) || strings.HasPrefix(strings.ToLower(filepath.Base(ref.Path)), id+"_")
}
