package shelf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSpaceBounds(t *testing.T) {
	d := t.TempDir()
	for _, n := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(d, n), []byte("ab"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		limit   int
		total   int64
		partial bool
	}{{0, 0, true}, {1, 2, true}, {2, 4, false}} {
		n, p, e := scanSpace(d, tc.limit, time.Now().Add(time.Second))
		if e != nil || n != tc.total || p != tc.partial {
			t.Fatal(n, p, e)
		}
	}
	if err := os.Symlink(d, filepath.Join(d, "cycle")); err == nil {
		n, p, e := scanSpace(d, 100, time.Now().Add(time.Second))
		if n != 4 || !p || e != nil {
			t.Fatal(n, p, e)
		}
	}
}
func TestSpaceMaintenance(t *testing.T) {
	// macOS temporary paths can start with /var, a symlink to /private/var.
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".npm", "_cacache")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data"), []byte("cache"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	mock := func(_ time.Duration, m string, a ...string) (string, error) {
		args := strings.Join(a, " ")
		switch m + " " + args {
		case "npm config get cache":
			return filepath.Dir(dir), nil
		case "npm cache verify":
			calls++
			return "", nil
		case "mise cache path", "pnpm store path":
			return dir, nil
		}
		t.Fatalf("unexpected %s %s", m, args)
		return "", nil
	}
	for _, m := range []string{"pnpm", "mise", "unknown"} {
		if _, e := maintainCache(m, mock); e == nil {
			t.Fatal(m)
		}
	}
	if _, e := maintainCache("npm", mock); e != nil || calls != 1 {
		t.Fatal(calls, e)
	}
}
func TestSpaceReadOnly(t *testing.T) {
	if os.Getenv("SHELF_INTEGRATION") != "1" {
		t.Skip("local filesystem")
	}
	for _, m := range (Service{}).Managers() {
		t.Run(m, func(t *testing.T) {
			r, e := (Service{}).Space(m)
			if e != nil {
				t.Fatal(e)
			}
			t.Logf("%+v", r)
		})
	}
}
