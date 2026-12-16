package shelf

import (
	"strings"
	"testing"
	"time"
)

func TestDistroSources(t *testing.T) {
	for _, tc := range []struct{ m, raw, name string }{
		{"apt", "installed libx:amd64 1:2.3~deb+1\nconfig-files old 1.2", "libx:amd64"},
		{"dnf", "tool.x86_64 0:1.0-1", "tool.x86_64"},
		{"pacman", "tool 2:1-2", "tool"},
	} {
		rows, e := distroList(tc.m, func(_ time.Duration, _ string, args ...string) (string, error) { return tc.raw, nil })
		if e != nil || len(rows) != 1 || !validName(tc.m, rows[0].Name) || rows[0].Name != tc.name {
			t.Fatal(tc, rows, e)
		}
		args, e := distroArgs(tc.m, "remove", tc.name)
		if e != nil {
			t.Fatal(e)
		}
		for _, arg := range args {
			if arg == "-y" || arg == "--noconfirm" || strings.HasPrefix(arg, "--assumeyes") {
				t.Fatal(args)
			}
		}
	}
	if distroName("apt", "xyz-") {
		t.Fatal("apt action suffix accepted")
	}
}
