package shelf

import (
	"encoding/json"
	"errors"
	"time"
)

type Update struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
}

// Keep network checks separate from local inventory and mutation preflight.
func (Service) Updates(manager string) (map[string]Update, error) {
	op := idle
	op.nodeOutdated = manager == "npm" || manager == "pnpm"
	return checkUpdates(manager, op.execute)
}

func checkUpdates(manager string, cmd runner) (map[string]Update, error) {
	var args []string
	switch manager {
	case "go":
		items, err := goTools(cmd)
		if err != nil {
			return nil, err
		}
		return goUpdates(items, cmd)
	case "mise":
		args = []string{"outdated", "--global", "--bump", "--json"}
	case "npm", "pnpm":
		args = []string{"outdated", "-g", "--json"}
	case "brew":
		args = []string{"outdated", "--json=v2"}
	default:
		return nil, errors.New("该来源不支持预览更新版本")
	}
	raw, err := cmd(45*time.Second, manager, args...)
	if err != nil {
		return nil, err
	}
	result := make(map[string]Update)
	if manager == "brew" {
		type packageInfo struct {
			Name    string `json:"name"`
			Version string `json:"current_version"`
			Pinned  bool   `json:"pinned"`
		}
		var doc struct{ Formulae, Casks []packageInfo }
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			return nil, err
		}
		for _, p := range append(doc.Formulae, doc.Casks...) {
			if !p.Pinned && p.Version != "" && p.Version != "latest" {
				result[p.Name] = Update{Latest: p.Version}
			}
		}
		return result, nil
	}
	var rows map[string]struct {
		Update
		Wanted string `json:"wanted"`
	}
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		return nil, err
	}
	for name, row := range rows {
		if row.Current == "" || row.Latest == "" {
			return nil, errors.New("无法识别更新版本")
		}
		// npm update respects the wanted range; pnpm update uses --latest.
		if manager == "npm" && row.Wanted != "" {
			row.Latest = row.Wanted
		}
		if row.Current != row.Latest {
			result[name] = row.Update
		}
	}
	return result, nil
}
