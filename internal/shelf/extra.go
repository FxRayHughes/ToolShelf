package shelf

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type adapter struct {
	binary string
	list   func(operation) ([]Item, error)
	args   func(string, string) ([]string, error)
}

var extraSources = map[string]adapter{}

func registerExtra(id, binary string, list func(operation) ([]Item, error), args func(string, string) ([]string, error)) {
	if isExtra(id) {
		panic("duplicate manager: " + id)
	}
	extraSources[id] = adapter{binary, list, args}
}
func isExtra(id string) bool { _, ok := extraSources[id]; return ok }
func extraManagers() []string {
	var result []string
	for id, a := range extraSources {
		if hasProgram(a.binary) {
			result = append(result, id)
		}
	}
	sort.Strings(result)
	return result
}
func (op operation) extraCmd(binary string, args ...string) (string, error) {
	return op.runExternal(time.Minute, binary, args...)
}
func extraList(id string) ([]Item, error) { return idle.extraList(id) }
func (op operation) extraList(id string) ([]Item, error) {
	a := extraSources[id]
	rows, err := a.list(op)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	if rows == nil {
		rows = []Item{}
	}
	if hasProgram("mise") && len(rows) > 0 {
		refs, e := miseItems(op.execute)
		if e != nil {
			return nil, fmt.Errorf("无法核对 mise 引用: %w", e)
		}
		for i, r := range rows {
			if r.Path == "" {
				continue
			}
			root := resolved(r.Path)
			for _, ref := range refs {
				if ref.Linked && contains(root, ref.Path) {
					rows[i].Linked = true
					break
				}
			}
		}
	}
	return rows, nil
}
func (op operation) extraRun(id, action, name, version string) (string, error) {
	a := extraSources[id]
	if len(name) == 0 || len(name) > 240 || strings.HasPrefix(name, "-") || strings.Contains(name, "..") || strings.ContainsAny(name, "\x00\r\n\t") {
		return "", errors.New("无效包名")
	}
	if action != "install" && action != "remove" && action != "update" {
		return "", errors.New("不支持的操作")
	}
	if action == "install" && version != "" {
		return "", errors.New("该来源仅支持默认版本")
	}
	args, e := a.args(action, name)
	if e != nil {
		return "", e
	}
	rows, e := op.extraList(id)
	if e != nil {
		return "", e
	}
	found := false
	for _, r := range rows {
		if !strings.EqualFold(r.Name, name) {
			continue
		}
		if r.Linked {
			return "", errors.New("此安装仍被引用，不能修改")
		}
		if action == "remove" && r.Version != version {
			return "", errors.New("存在多个同名版本，请在终端中指定需要移除的版本")
		}
		if r.Active && r.Version == version {
			found = true
		}
	}
	if action != "install" && !found {
		return "", errors.New("未找到当前版本，请刷新清单")
	}
	if action == "remove" && (strings.EqualFold(name, "mise") || strings.EqualFold(name, a.binary)) {
		return "", errors.New("不能卸载管理器自身")
	}
	return op.runExtraMutation(a.binary, args)
}
