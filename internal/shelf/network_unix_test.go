//go:build darwin || linux

package shelf

import (
	"slices"
	"testing"
)

func TestBrewNetwork(t *testing.T) {
	spec, ok := platformNetwork("brew")
	if !ok || spec.proxyHint == "" || spec.mirrorHint == "" {
		t.Fatal("missing Homebrew settings")
	}
	args := []string{"fetch", "go"}
	got, env, err := spec.apply("/opt/homebrew/bin/brew", args, NetworkConfig{Mirror: "https://bottles.example/base/"})
	if err != nil || !slices.Equal(got, args) || !slices.Equal(env, []string{"HOMEBREW_BOTTLE_DOMAIN=https://bottles.example/base"}) {
		t.Fatal(got, env, err)
	}
	if _, ok = platformNetwork("winget"); ok {
		t.Fatal("cross-platform source")
	}
}
