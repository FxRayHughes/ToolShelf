package shelf

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func init() { registerExtra("choco", "choco", listChoco, chocoArgs) }

func listChoco(op operation) ([]Item, error) {
	// Chocolatey 1.x searches remote packages by default. Only v2 removed -lo.
	version, err := op.extraCmd("choco", "--version")
	if err != nil {
		return nil, err
	}
	args := []string{"list", "--limit-output"}
	if !chocoModern.MatchString(version) {
		args = append(args, "--local-only")
	}
	text, err := op.extraCmd("choco", args...)
	if err != nil {
		return nil, err
	}
	root := os.Getenv("ChocolateyInstall")
	if root == "" {
		root = filepath.Join(os.Getenv("ProgramData"), "chocolatey")
	}
	return parseChoco(text, root), nil
}

var chocoModern = regexp.MustCompile(`(?m)^\s*(?:[2-9]|[1-9][0-9]+)\.[0-9]+\.`)
var chocoID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,99}$`)

func validChocoID(name string) bool {
	return chocoID.MatchString(name) && !strings.Contains(name, "..") && !strings.HasSuffix(name, ".") && !strings.EqualFold(name, "all")
}

func parseChoco(text, root string) []Item {
	items := []Item{}
	for _, row := range strings.Split(text, "\n") {
		name, v, found := strings.Cut(strings.TrimSpace(row), "|")
		if !found || !validChocoID(name) || v == "" || strings.ContainsAny(v, "| \t") {
			continue
		}
		items = append(items, Item{Name: name, Version: v, Active: true, Path: filepath.Join(root, "lib", name)})
	}
	return items
}

func chocoArgs(action, name string) ([]string, error) {
	if !validChocoID(name) {
		return nil, errors.New("请输入单个 Chocolatey 软件包名称")
	}
	switch action {
	case "install":
	case "update":
		action = "upgrade"
	case "remove":
		if strings.EqualFold(name, "chocolatey") {
			return nil, errors.New("不能卸载 Chocolatey 本身")
		}
		action = "uninstall"
	default:
		return nil, errors.New("不支持的 Chocolatey 操作")
	}
	return []string{action, name, "-y"}, nil
}
