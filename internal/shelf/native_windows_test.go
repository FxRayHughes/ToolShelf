package shelf

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWingetProtection(t *testing.T) {
	cmd := func(_ time.Duration, m string, args ...string) (string, error) {
		if m == "mise" {
			return `{"go":[{"version":"1.25","install_path":"D:/Go","symlinked_to":"D:/Go"}]}`, nil
		}
		if m != "winget" || len(args) < 3 || args[0] != "export" {
			t.Fatalf("unexpected call %s %v", m, args)
		}
		return "", os.WriteFile(args[2], []byte("\ufeff"+`{"Sources":[{"Packages":[{"PackageIdentifier":"GoLang.Go","Version":"1.25"},{"PackageIdentifier":"Demo.Example"}]}]}`), 0600)
	}
	rows, e := inventory("winget", cmd)
	if e != nil || len(rows) != 2 || rows[0].Version != "Unknown" || !rows[1].Linked {
		t.Fatal(rows, e)
	}
	if _, err := platformArgs("winget", "remove", "Demo.Example", "Unknown"); err == nil {
		t.Fatal("ambiguous version accepted")
	}
}
func TestNativeNodeWindows(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	for _, id := range []string{"npm", "pnpm"} {
		if err := os.WriteFile(filepath.Join(root, id+".cmd"), []byte("@echo {\"dependencies\":{\"demo\":{\"version\":\"1\"}}}\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
		rows, e := inventory(id, execute)
		if e != nil || len(rows) != 1 {
			t.Fatal(id, rows, e)
		}
	}
}
