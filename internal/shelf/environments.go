package shelf

import (
	"errors"
	"slices"
	"time"
)

// A version selector only applies to one read-only invocation. Never write
// the user's mise configuration or accept an arbitrary tool/command pair.
var environmentTools = map[string][]string{
	"npm": {"node", "npm"}, "pnpm": {"node", "pnpm"},
	"cargo": {"rust", "cargo"}, "dotnet": {"dotnet"}, "bun": {"bun"},
	"pipx": {"python", "pipx"}, "uv": {"python", "uv"},
}

func (Service) EnvironmentList(manager, tool, version string) ([]Item, error) {
	if manager == "npm" && tool == "shared" && version == "" {
		return sharedNPM(execute)
	}
	return environmentList(manager, tool, version, execute)
}

func environmentList(manager, tool, version string, cmd runner) ([]Item, error) {
	if !slices.Contains(environmentTools[manager], tool) || !simple.MatchString(version) || len(version) > 128 {
		return nil, errors.New("不支持的工具环境")
	}
	refs, err := miseItems(cmd)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(refs, func(r Item) bool { return r.Name == tool && r.Version == version }) {
		return nil, errors.New("所选环境未安装，请刷新清单")
	}
	read := func(binary string, args ...string) (string, error) {
		return cmd(time.Minute, "mise", append([]string{"exec", tool + "@" + version, "--", binary}, args...)...)
	}
	var rows []Item
	if manager == "npm" || manager == "pnpm" {
		args := []string{"list", "-g", "--depth=0", "--json"}
		if manager == "npm" {
			args = append(args, "--long")
		}
		raw, e := read(manager, args...)
		if e != nil {
			return nil, e
		}
		rows, err = nodeItems(manager, raw)
	} else {
		rows, err = listDevTools(manager, read)
	}
	for i := range rows {
		rows[i].Active = false
	}
	return rows, err
}
