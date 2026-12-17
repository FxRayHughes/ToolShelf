package shelf

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShareCopyNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "cli")
	bin := filepath.Join(dir, "shared", "bin")
	if err := os.WriteFile(src, []byte("first"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := copyGoTool(src, bin); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("second"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := copyGoTool(src, bin); err == nil {
		t.Fatal("overwrote a command")
	}
	data, err := os.ReadFile(filepath.Join(bin, "cli"))
	if err != nil || string(data) != "first" {
		t.Fatal(string(data), err)
	}
	files, err := os.ReadDir(bin)
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}
func TestShareNPM(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA"} {
		t.Setenv(key, dir)
	}
	req := ShareRequest{Manager: "npm", Name: "@scope/cli", Version: "1.0.2", Tool: "node", Environment: "20.1.0"}
	prefix, bin, _, err := npmSharedDirs()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	cmd := func(_ time.Duration, m string, args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "backends":
			return "go\ncargo", nil // No npm backend: use the npm shared prefix.
		case "ls --installed --json":
			return `{"node":[{"version":"20.1.0"}]}`, nil
		case "exec node@20.1.0 -- npm list -g --depth=0 --json --long":
			return `{"dependencies":{"@scope/cli":{"version":"1.0.2"}}}`, nil
		}
		t.Fatal(m, args)
		return "", nil
	}
	p, err := planShare(req, cmd)
	if err != nil || !p.OnPath || p.Shared || p.Target != bin || strings.Join(p.args, " ") != "install -g --prefix "+prefix+" @scope/cli@1.0.2" {
		t.Fatal(p, err)
	}
	req.Version = "2.0.1"
	if _, err := planShare(req, cmd); err == nil {
		t.Fatal("accepted stale version")
	}
}

func TestSharePrefersMise(t *testing.T) {
	for _, tc := range []struct{ manager, name, version, command, want string }{
		{"npm", "@scope/cli", "1.2.3", "", "npm:@scope/cli@1.2.3"},
		{"pnpm", "cli", "1.2.3", "", "npm:cli@1.2.3"},
		{"go", "wails3", "v3.1.0", "github.com/wailsapp/wails/v3/cmd/wails3", "go:github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0"},
		{"go", "local", "v1.0.0+dirty", "example.org/local", ""},
		{"cargo", "rg", "1.0.0", "", "cargo:rg@1.0.0"},
		{"uv", "ruff", "1.0.0", "", "pypi:ruff@1.0.0"},
		{"npm", "corepack", "1.2.3", "", ""},
	} {
		plan, err := planMiseShare(tc.manager, Item{Name: tc.name, Version: tc.version, Command: tc.command}, func(_ time.Duration, m string, args ...string) (string, error) {
			if m != "mise" {
				t.Fatal(m)
			}
			switch strings.Join(args, " ") {
			case "backends":
				return "go\nnpm\ncargo\npypi", nil
			case "ls --installed --json":
				return `{}`, nil
			}
			t.Fatal(args)
			return "", nil
		})
		if err != nil || plan.Target != tc.want || plan.Mise != (tc.want != "") {
			t.Fatal(tc, plan, err)
		}
	}
}
func TestShareLocalGo(t *testing.T) {
	if os.Getenv("SHELF_INTEGRATION") != "1" {
		t.Skip("local tools")
	}
	rows, err := goTools(execute)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range rows {
		if it.Name != "wails3" || it.GoEnv == "GOPATH" {
			continue
		}
		p, err := planShare(ShareRequest{Manager: "go", Name: it.Name, Version: it.Version, Environment: it.GoEnv}, execute)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(it.GoEnv, it.Name, it.Version, p.Target, p.OnPath, p.Shared)
		dir := t.TempDir()
		if err := copyGoTool(p.source, dir); err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(dir, filepath.Base(p.source))
		s, e := os.Stat(dst)
		if e != nil || !sameGoBuild(dst, s, it) {
			t.Fatal("metadata mismatch", e)
		}
		a, e := os.ReadFile(it.Path)
		if e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(dst)
		if e != nil || !bytes.Equal(a, b) {
			t.Fatal("binary mismatch", e)
		}
		return
	}
	t.Skip("no local wails3")
}
