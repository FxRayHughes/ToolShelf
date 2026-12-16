package shelf

import (
	"errors"
	"regexp"
	"strings"
)

func init() {
	registerExtra("port", "port", listPorts, portArgs)
	registerExtra("mas", "mas", listMAS, masArgs)
}

func listPorts(op operation) ([]Item, error) {
	raw, err := op.extraCmd("port", "installed")
	if err != nil {
		return nil, err
	}
	return parsePorts(raw), nil
}

var portID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]{0,199}$`)

func validPortID(name string) bool {
	if !portID.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
		return false
	}
	// Pseudo-ports refer to sets of ports and must not reach a single-package action.
	switch strings.ToLower(name) {
	case "all", "current", "active", "inactive", "installed", "uninstalled", "outdated", "obsolete", "requested", "unrequested", "leaves", "rleaves", "dependentof", "depends", "broken", "known", "subports", "and", "or", "not":
		return false
	}
	return true
}

func parsePorts(text string) []Item {
	rows := []Item{}
	for _, row := range strings.Split(text, "\n") {
		fields := strings.Fields(row)
		if len(fields) < 2 || !validPortID(fields[0]) || !strings.HasPrefix(fields[1], "@") || len(fields[1]) == 1 {
			continue
		}
		rows = append(rows, Item{Name: fields[0], Version: fields[1][1:], Active: strings.Contains(row, "(active)")})
	}
	return rows
}
func portArgs(action, name string) ([]string, error) {
	if !validPortID(name) {
		return nil, errors.New("请输入单个 MacPorts 软件包名称")
	}
	switch action {
	case "install":
	case "update":
		action = "upgrade"
	case "remove":
		action = "uninstall"
	default:
		return nil, errors.New("不支持的 MacPorts 操作")
	}
	return []string{"-N", action, name}, nil
}

func listMAS(op operation) ([]Item, error) {
	raw, err := op.extraCmd("mas", "list")
	if err != nil {
		return nil, err
	}
	return parseMAS(raw), nil
}

var masRow = regexp.MustCompile(`^([1-9][0-9]{0,17})\s+(.+?)\s+\(([^()]+)\)$`)
var masColumns = regexp.MustCompile(`^([1-9][0-9]{0,17})\s+(.+?)\s{2,}(\S+)$`)
var masID = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
var masDisplay = regexp.MustCompile(`^.+ \(([1-9][0-9]{0,17})\)$`)

func parseMAS(text string) []Item {
	rows := []Item{}
	for _, row := range strings.Split(text, "\n") {
		line := strings.TrimSpace(row)
		m := masRow.FindStringSubmatch(line)
		if m == nil {
			m = masColumns.FindStringSubmatch(line)
		}
		if m == nil {
			continue
		}
		rows = append(rows, Item{Name: m[2] + " (" + m[1] + ")", Version: m[3], Active: true})
	}
	return rows
}
func masArgs(action, name string) ([]string, error) {
	if action != "install" && action != "update" {
		return nil, errors.New("App Store 仅支持安装与更新")
	}
	if action == "update" {
		if m := masDisplay.FindStringSubmatch(name); m != nil {
			name = m[1]
		}
	}
	if !masID.MatchString(name) {
		return nil, errors.New("请使用 App Store 数字 ID")
	}
	// `upgrade` is the v1 command and a supported alias for `update` in v2.
	if action == "update" {
		action = "upgrade"
	}
	return []string{action, name}, nil
}
