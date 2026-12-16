package shelf

import (
	"slices"
	"testing"
)

func TestLinuxNetworkArgs(t *testing.T) {
	const proxy = "http://127.0.0.1:8080"
	const mirror = "https://repo.example/os"
	for _, tc := range []struct {
		id, program     string
		input, expected []string
	}{
		{"apt", "/usr/bin/apt-get", []string{"install", "tool"}, []string{"-o", "Acquire::http::Proxy=" + proxy, "-o", "Acquire::https::Proxy=" + proxy, "install", "tool"}},
		{"dnf", "dnf", []string{"download", "tool"}, []string{"--setopt=proxy=" + proxy, "download", "tool"}},
		{"apt", "dpkg-query", []string{"-W"}, []string{"-W"}},
		{"apk", "apk", []string{"fetch", "tool"}, []string{"fetch", "--repository", mirror, "tool"}},
		{"apk", "apk", []string{"list", "--installed"}, []string{"list", "--installed"}},
		{"zypper", "zypper", []string{"--non-interactive", "update", "tool"}, []string{"--plus-repo", mirror, "--non-interactive", "update", "tool"}},
		{"zypper", "zypper", []string{"--non-interactive", "remove", "tool"}, []string{"--non-interactive", "remove", "tool"}},
	} {
		spec, ok := platformNetwork(tc.id)
		if !ok || spec.apply == nil {
			t.Fatal(tc.id)
		}
		got, env, err := spec.apply(tc.program, tc.input, NetworkConfig{Proxy: proxy, Mirror: mirror})
		if err != nil || !slices.Equal(got, tc.expected) || len(env) != 0 {
			t.Fatal(tc, got, err)
		}
	}
	for _, id := range []string{"snap", "pacman"} {
		s, ok := platformNetwork(id)
		if !ok || s.mirrorHint != "" || s.proxyHint != "" {
			t.Fatal(id)
		}
	}
}
