package shelf

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func isolatedNetwork(t *testing.T) Service {
	dir := t.TempDir()
	old := networkDir
	networkDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { networkDir = old })
	return Service{}
}
func TestNetworkSettings(t *testing.T) {
	s := isolatedNetwork(t)
	for _, bad := range []string{"http://user:pass@localhost", "http://x?a=1", "http://a#b", "https://a:65536", "ftp://abc", "http://bad/../file", "http://x/;abc", "http://x/\nabc"} {
		if _, err := s.SaveNetwork("npm", "", bad); err == nil {
			t.Error(bad)
		}
	}
	if _, err := s.SaveNetwork("npm", "http://localhost:123/path", ""); err == nil {
		t.Error("proxy path")
	}
	if _, err := s.SaveNetwork("unknown", "", ""); err == nil {
		t.Error("unknown source")
	}
	for _, id := range []string{"npm", "pnpm", "mise", "cargo", "uv", "pipx", "bun", "dotnet"} {
		if _, err := s.SaveNetwork(id, "http://127.0.0.1:7777", "https://"+id+".invalid/"); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"npm", "pnpm", "mise", "cargo", "uv", "pipx", "bun", "dotnet"} {
		cmd := []string{"install", "foo"}
		if id == "mise" {
			cmd = []string{"use", "-g", "npm:foo"}
		}
		if id == "dotnet" {
			cmd = []string{"tool", "install", "foo"}
		}
		args, env, err := networkArgs(id, id, cmd)
		if err != nil || !slices.Contains(env, "HTTP_PROXY=http://127.0.0.1:7777") || !strings.Contains(strings.Join(append(args, env...), " "), "https://"+id+".invalid/") {
			t.Fatal(id, args, env, err)
		}
	}
	if _, e := s.SaveNetwork("pnpm", "", ""); e != nil {
		t.Fatal(e)
	}
	_, env, e := networkArgs("pnpm", "pnpm", nil)
	if e != nil || len(env) != 0 {
		t.Fatal(env, e)
	}
	if v, e := s.Network("npm"); e != nil || v.Mirror != "https://npm.invalid/" {
		t.Fatal(v, e)
	}
}
func TestNetworkDefaultProxy(t *testing.T) {
	s := isolatedNetwork(t)
	const primary, secondary = "http://127.0.0.1:7890", "http://127.0.0.1:1080"
	const mirror = "https://npm.invalid/"
	save := func(id, proxy, registry string) {
		t.Helper()
		if _, err := s.SaveNetwork(id, proxy, registry); err != nil {
			t.Fatal(err)
		}
	}
	check := func(id, want string) {
		t.Helper()
		_, env, err := networkArgs(id, id, []string{"install", "pkg"})
		if err != nil {
			t.Fatal(err)
		}
		if want == "" {
			if slices.ContainsFunc(env, func(v string) bool { return strings.Contains(strings.ToLower(v), "proxy=") }) {
				t.Fatal(id, env)
			}
		} else if !slices.Contains(env, "HTTPS_PROXY="+want) || !slices.Contains(env, "http_proxy="+want) {
			t.Fatal(id, env)
		}
		if id == "npm" && !slices.Contains(env, "npm_config_registry="+mirror) {
			t.Fatal(env)
		}
	}
	if _, err := s.SaveNetwork("default", "", mirror); err == nil {
		t.Fatal("default cannot contain a mirror")
	}
	if _, err := s.SaveNetwork("default", "http://host/path", ""); err == nil {
		t.Fatal("invalid proxy accepted")
	}
	save("npm", "", mirror)
	save("default", primary, "")
	check("npm", primary)
	check("pnpm", primary)
	check("unknown", "")
	for _, id := range s.Managers() {
		_, env, err := networkArgs(id, id, []string{"list"})
		if err != nil || !slices.Contains(env, "HTTPS_PROXY="+primary) {
			t.Fatal(id, env, err)
		}
	}
	if raw, err := s.Network("npm"); err != nil || raw.Proxy != "" {
		t.Fatal(raw, err)
	}
	save("npm", secondary, mirror)
	check("npm", secondary)
	check("pnpm", primary)
	save("npm", "", mirror)
	check("npm", primary)
	save("default", secondary, "")
	check("npm", secondary)
	save("default", "", "")
	check("pnpm", "")
}

func TestNetworkMirrorPriority(t *testing.T) {
	s := isolatedNetwork(t)
	command := []string{"exec", "--", "npm", "install", "-g", "test"}
	attempts := func(cmd []string, count int) []networkAttempt {
		t.Helper()
		a, e := networkAttempts("npm", "mise", cmd)
		if e != nil || len(a) != count {
			t.Fatal(e, a)
		}
		return a
	}
	attempts(command, 4)
	if _, e := s.SaveNetwork("npm", "", "https://legacy.invalid/"); e != nil {
		t.Fatal(e)
	}
	if got := attempts(command, 2)[0].label; got != "https://legacy.invalid/" {
		t.Fatal(got)
	}
	m := []Mirror{{"https://skip.invalid/", false}, {"https://b.invalid/", true}, {"https://a.invalid/", true}}
	if _, e := s.SaveMirrors("npm", "", m); e != nil {
		t.Fatal(e)
	}
	for i, item := range attempts(command, 3) {
		want := []string{m[1].URL, m[2].URL, "https://registry.npmjs.org/"}[i]
		if item.label != want || !slices.Contains(item.env, "npm_config_registry="+want) {
			t.Fatal(item)
		}
	}
	attempts([]string{"list", "--global"}, 1)
	attempts([]string{"cache", "verify"}, 1)
	if _, e := s.SaveMirrors("npm", "", []Mirror{}); e != nil {
		t.Fatal(e)
	}
	if len(attempts(command, 1)[0].env) != 0 {
		t.Fatal("deleted list must remain empty")
	}
}
func TestNetworkNodeCLI(t *testing.T) {
	if os.Getenv("SHELF_INTEGRATION") != "1" {
		t.Skip("local node toolchain required")
	}
	t.Setenv("MISE_AUTO_INSTALL", "0")
	s := isolatedNetwork(t)
	if _, err := s.SaveNetwork("default", "http://127.0.0.1:7777", ""); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"npm", "pnpm"} {
		mirror := "https://" + id + ".invalid/"
		proxy, expected := "", "http://127.0.0.1:7777"
		if id == "pnpm" {
			proxy = "http://127.0.0.1:4321"
			expected = proxy
		}
		if _, err := s.SaveNetwork(id, proxy, mirror); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]string{"proxy": expected} {
			got, e := execute(20*time.Second, id, "config", "get", key)
			if e != nil || !strings.Contains(got, want) {
				t.Errorf("%s %s override was not applied: %v", id, key, e)
			}
		}
	}
}
