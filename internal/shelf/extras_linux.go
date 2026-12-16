package shelf

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
)

func init() {
	registerExtra("snap", "snap", linuxList("snap", parseSnap, "list"), snapArgs)
	registerExtra("flatpak", "flatpak", linuxList("flatpak", parseFlatpak, "list", "--user", "--app", "--columns=application,arch,branch,version,active"), flatpakArgs)
	registerExtra("zypper", "zypper", linuxList("zypper", parseZypper, "--no-refresh", "--xmlout", "search", "--installed-only", "--details", "--type", "package"), zypperArgs)
	registerExtra("apk", "apk", linuxList("apk", parseAPK, "list", "--installed"), apkArgs)
}

func linuxList(binary string, parse func(string) ([]Item, error), args ...string) func(op operation) ([]Item, error) {
	return func(op operation) ([]Item, error) {
		out, err := op.extraCmd(binary, args...)
		if err != nil {
			return nil, err
		}
		return parse(out)
	}
}

var (
	snapID       = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*(_[a-z0-9]{1,10})?$`)
	flatpakID    = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(\.[a-zA-Z_][a-zA-Z0-9_]*)+\.[a-zA-Z_][a-zA-Z0-9_-]*(/[a-zA-Z0-9_]+/[a-zA-Z0-9_][a-zA-Z0-9_.-]*)?$`)
	linuxPackage = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.+-]*$`)
	apkRelease   = regexp.MustCompile(`^(.+)-([0-9][a-zA-Z0-9._+~]*-r[0-9]+)$`)
)

func parseSnap(raw string) ([]Item, error) {
	items := []Item{}
	for i, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		// The first line is a localized header. An empty installation prints
		// only a one-line message instead of a table.
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 || !snapID.MatchString(fields[0]) {
			return nil, fmt.Errorf("无法解析 snap 清单第 %d 行", i+1)
		}
		items = append(items, Item{Name: fields[0], Version: fields[1], Active: true})
	}
	return items, nil
}

func parseFlatpak(raw string) ([]Item, error) {
	items := []Item{}
	for i, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(fields) != 5 {
			return nil, fmt.Errorf("无法解析 flatpak 清单第 %d 行", i+1)
		}
		// Keep the full ref to distinguish stable and beta installations.
		version := fields[3]
		if version == "" {
			version = fields[4]
		}
		items = append(items, Item{Name: strings.Join(fields[:3], "/"), Version: version, Active: true})
	}
	return items, nil
}

func parseZypper(raw string) ([]Item, error) {
	var result struct {
		XMLName  xml.Name `xml:"stream"`
		Packages []struct {
			Name    string `xml:"name,attr"`
			Version string `xml:"edition,attr"`
			Kind    string `xml:"kind,attr"`
			Status  string `xml:"status,attr"`
		} `xml:"search-result>solvable-list>solvable"`
	}
	if err := xml.Unmarshal([]byte(raw), &result); err != nil {
		return nil, fmt.Errorf("无法解析 zypper 清单: %w", err)
	}
	items := []Item{}
	seen := make(map[Item]bool)
	for _, pkg := range result.Packages {
		if pkg.Kind != "package" || !strings.HasPrefix(pkg.Status, "installed") {
			continue
		}
		it := Item{Name: pkg.Name, Version: pkg.Version, Active: true}
		if !seen[it] {
			items = append(items, it)
			seen[it] = true
		}
	}
	return items, nil
}

func parseAPK(raw string) ([]Item, error) {
	items := []Item{}
	for i, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		m := apkRelease.FindStringSubmatch(fields[0])
		if m == nil {
			return nil, fmt.Errorf("无法解析 apk 清单第 %d 行", i+1)
		}
		items = append(items, Item{Name: m[1], Version: m[2], Active: true})
	}
	return items, nil
}

func linuxArgs(action, name string, valid *regexp.Regexp, commands map[string][]string) ([]string, error) {
	args, ok := commands[action]
	if !ok || len(name) > 255 || strings.Contains(name, "..") || !valid.MatchString(name) {
		return nil, fmt.Errorf("无效的软件包名称或操作")
	}
	return append(args, name), nil
}

func snapArgs(action, name string) ([]string, error) {
	return linuxArgs(action, name, snapID, map[string][]string{
		"install": {"install"}, "update": {"refresh"}, "remove": {"remove"},
	})
}

func flatpakArgs(action, name string) ([]string, error) {
	if action != "install" && !strings.Contains(name, "/") {
		return nil, fmt.Errorf("请选择包含架构和分支的已安装应用")
	}
	return linuxArgs(action, name, flatpakID, map[string][]string{
		"install": {"install", "--user", "--app", "--noninteractive"},
		"update":  {"update", "--user", "--app", "--noninteractive"},
		"remove":  {"uninstall", "--user", "--app", "--noninteractive", "--no-related"},
	})
}

func zypperArgs(action, name string) ([]string, error) {
	return linuxArgs(action, name, linuxPackage, map[string][]string{
		"install": {"--non-interactive", "install", "--name"},
		"update":  {"--non-interactive", "update"},
		"remove":  {"--non-interactive", "remove", "--no-clean-deps", "--no-force-resolution"},
	})
}

func apkArgs(action, name string) ([]string, error) {
	return linuxArgs(action, name, linuxPackage, map[string][]string{
		"install": {"add"}, "update": {"upgrade"}, "remove": {"del"},
	})
}
