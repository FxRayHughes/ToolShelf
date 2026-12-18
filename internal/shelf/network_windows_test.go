package shelf

import (
	"slices"
	"testing"
)

func TestWinGetProxyOnlyForNetworkCommands(t *testing.T) {
	defer func() { checkWinGetProxy = winGetProxyAllowed }()
	checkWinGetProxy = func() bool { return true }
	spec, ok := platformNetwork("winget")
	if !ok {
		t.Fatal("WinGet unavailable")
	}
	proxy := NetworkConfig{Proxy: "http://127.0.0.1:7890"}
	t.Run("policy disabled", func(t *testing.T) {
		checkWinGetProxy = func() bool { return false }
		defer func() { checkWinGetProxy = func() bool { return true } }()
		args, env, e := applyNetwork(spec, "winget", "winget.exe", []string{"upgrade"}, proxy)
		if e != nil || slices.Contains(args, "--proxy") || !slices.Contains(env, "HTTPS_PROXY="+proxy.Proxy) {
			t.Fatal(args, env, e)
		}
	})
	tests := []struct {
		name, program string
		args, want    []string
	}{
		{"export inventory", "winget.exe", []string{"export", "--include-versions", "--source", "winget", "--disable-interactivity"}, []string{"export", "--include-versions", "--source", "winget", "--disable-interactivity"}},
		{"installed query", "winget.exe", []string{"list", "--source", "winget"}, []string{"list", "--source", "winget"}},
		{"install", "winget.exe", []string{"install", "--id", "Git.Git"}, []string{"install", "--id", "Git.Git", "--proxy", proxy.Proxy}},
		{"upgrade", "C:/Program Files/WinGet/winget.exe", []string{"upgrade", "--id", "Git.Git"}, []string{"upgrade", "--id", "Git.Git", "--proxy", proxy.Proxy}},
		{"download", "winget.exe", []string{"download", "--id", "Git.Git"}, []string{"download", "--id", "Git.Git", "--proxy", proxy.Proxy}},
		{"uninstall", "winget.exe", []string{"uninstall", "--id", "Git.Git"}, []string{"uninstall", "--id", "Git.Git"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, env, err := spec.apply(tt.program, slices.Clone(tt.args), proxy)
			if err != nil || !slices.Equal(got, tt.want) || len(env) != 0 {
				t.Fatalf("args=%v env=%v err=%v; want %v", got, env, err, tt.want)
			}
		})
	}
}
