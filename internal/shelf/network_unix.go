//go:build darwin || linux

package shelf

import "strings"

func platformMirrorDefaults(id string) ([]Mirror, string) {
	if id == "brew" {
		return []Mirror{{"https://mirrors.tuna.tsinghua.edu.cn/homebrew-bottles", true}}, "https://ghcr.io/v2/homebrew/core"
	}
	return []Mirror{}, ""
}
func platformNetwork(id string) (networkSpec, bool) {
	if id == "brew" {
		return networkSpec{proxyHint: "HTTP(S)_PROXY", mirrorHint: "HOMEBREW_BOTTLE_DOMAIN", apply: brewNetwork}, true
	}
	return distroNetwork(id)
}

func brewNetwork(_ string, args []string, n NetworkConfig) ([]string, []string, error) {
	if n.Mirror == "" {
		return args, nil, nil
	}
	return args, []string{"HOMEBREW_BOTTLE_DOMAIN=" + strings.TrimRight(n.Mirror, "/")}, nil
}
