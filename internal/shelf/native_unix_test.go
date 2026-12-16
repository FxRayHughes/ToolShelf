//go:build linux || darwin

package shelf

import (
	"testing"
	"time"
)

func TestHomebrewJSON(t *testing.T) {
	rows, err := platformList("brew", func(_ time.Duration, m string, args ...string) (string, error) {
		if args[0] == "--prefix" {
			return "/opt/homebrew", nil
		}
		return `{"formulae":[{"name":"go@1.25","installed":[{"version":"1.25.0"},{"version":"1.25.2"}],"linked_keg":"1.25.2"}],"casks":[{"token":"app","installed":"2.1"}]}`, nil
	})
	if err != nil || len(rows) != 3 || rows[0].Active || !rows[1].Active || rows[2].Name != "app" {
		t.Fatal(rows, err)
	}
}
