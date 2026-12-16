package shelf

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Resolve system programs separately from user-controlled GUI search paths.
func systemProgram(name string) (string, error) {
	if filepath.Base(name) != name {
		return "", exec.ErrNotFound
	}
	for _, d := range []string{"/usr/bin", "/usr/sbin", "/bin", "/sbin"} {
		if path, err := exec.LookPath(filepath.Join(d, name)); err == nil {
			return path, nil
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}
func distroManagers() []string {
	ids := []string{}
	for _, m := range []string{"apt", "dnf", "pacman"} {
		if _, err := systemProgram(systemPrograms[m]); err != nil {
			continue
		}
		if _, err := systemProgram(queryPrograms[m]); err == nil {
			ids = append(ids, m)
		}
	}
	return ids
}

var systemPrograms = map[string]string{"apt": "apt-get", "dnf": "dnf", "pacman": "pacman"}
var queryPrograms = map[string]string{"apt": "dpkg-query", "dnf": "rpm", "pacman": "pacman"}
var debName = regexp.MustCompile(`^[a-z0-9][a-z0-9.+-]*(:[a-z0-9-]+)?$`)
var archName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+@-]*$`)

func distroName(m, name string) bool {
	switch m {
	case "apt":
		return debName.MatchString(name) && !strings.HasSuffix(name, "-") && !strings.HasSuffix(name, "+")
	case "dnf":
		return simple.MatchString(name)
	case "pacman":
		return archName.MatchString(name)
	}
	return false
}
func distroArgs(m, action, name string) ([]string, error) {
	switch m {
	case "apt":
		switch action {
		case "install":
			return []string{"--no-remove", "install", name}, nil
		case "update":
			return []string{"--no-remove", "--only-upgrade", "install", name}, nil
		case "remove":
			return []string{"remove", name}, nil
		}
	case "dnf":
		if action == "remove" {
			return []string{"remove", "--noautoremove", name}, nil
		}
		if action == "update" {
			action = "upgrade"
		}
		return []string{action, name}, nil
	case "pacman":
		if action == "remove" {
			return []string{"-R", name}, nil
		}
		return []string{"-S", "--needed", name}, nil
	}
	return nil, missingSource(m)
}
func (op operation) distroExec(limit time.Duration, m string, args ...string) (string, error) {
	if systemPrograms[m] == "" {
		return "", missingSource(m)
	}
	if len(args) > 0 && args[0] == "query" {
		p, e := systemProgram(queryPrograms[m])
		if e != nil {
			return "", e
		}
		return op.runExternal(limit, p, args[1:]...)
	}
	return op.elevated(limit, systemPrograms[m], args...)
}
func distroList(m string, cmd runner) ([]Item, error) {
	args := []string{"query"}
	switch m {
	case "apt":
		args = append(args, "-W", "-f=${db:Status-Status} ${binary:Package} ${Version}\\n")
	case "dnf":
		args = append(args, "-qa", "--qf", "%{NAME}.%{ARCH} %{EPOCHNUM}:%{VERSION}-%{RELEASE}\\n")
	case "pacman":
		args = append(args, "-Q")
	default:
		return nil, missingSource(m)
	}
	raw, err := cmd(time.Minute, m, args...)
	if err != nil {
		return nil, err
	}
	items := []Item{}
	seen := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Fields(line)
		if m == "apt" {
			if len(f) != 3 || f[0] != "installed" {
				continue
			}
			f = f[1:]
		}
		if len(f) != 2 || seen[line] {
			continue
		}
		seen[line] = true
		items = append(items, Item{Name: f[0], Version: f[1], Active: true})
	}
	return items, nil
}

// The terminal stays attached to the transaction. pkexec receives the absolute
// package-manager executable directly, never an elevated shell. No yes flags.
func (op operation) elevated(limit time.Duration, program string, args ...string) (string, error) {
	switch program {
	case "apt-get", "dnf", "pacman", "apk", "snap", "zypper":
	default:
		return "", missingSource(program)
	}
	path, err := systemProgram(program)
	if err != nil {
		return "", err
	}
	// pkexec resets the environment. Only pass package-manager-native flags
	// to the selected executable, never a privileged shell or env wrapper.
	id := program
	if program == "apt-get" {
		id = "apt"
	}
	args, _, err = networkArgs(id, program, args)
	if err != nil {
		return "", err
	}
	auth, err := systemProgram("pkexec")
	if err != nil {
		return "", fmt.Errorf("系统操作需要 polkit 授权：%w", err)
	}
	sh, err := systemProgram("sh")
	if err != nil {
		return "", err
	}
	term := ""
	var options []string
	for _, t := range []string{"gnome-terminal", "konsole", "xterm", "kitty", "alacritty"} {
		p, e := systemProgram(t)
		if e != nil {
			continue
		}
		term = p
		options = []string{"-e"}
		if t == "gnome-terminal" {
			options = []string{"--wait", "--"}
		} else if t == "konsole" {
			options = []string{"--nofork", "-e"}
		}
		break
	}
	if term == "" {
		return "", fmt.Errorf("系统事务需要可交互终端（GNOME Terminal、Konsole、XTerm、Kitty 或 Alacritty），请从终端执行")
	}
	dir, err := os.MkdirTemp("", "toolshelf-result-")
	if err != nil {
		return "", err
	}
	defer os.Remove(dir)
	result := filepath.Join(dir, "status")
	defer os.Remove(result)
	const script = `status=$1; shift; "$@"; rc=$?; printf '%s' "$rc" > "$status"; if [ "$rc" -ne 0 ]; then printf '\nExit: %s. Press Enter to close.' "$rc"; read -r _; fi; exit "$rc"`
	options = append(options, sh, "-c", script, "toolshelf", result, auth, path)
	options = append(options, args...)
	_, err = op.runExternal(limit, term, options...)
	data, e := os.ReadFile(result)
	if e != nil {
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("未收到系统事务结果，请刷新清单确认")
	}
	if string(data) != "0" {
		return "", fmt.Errorf("系统授权被拒绝、操作取消或执行失败（退出码 %s）", data)
	}
	return "系统事务已结束，请核对清单", nil
}
