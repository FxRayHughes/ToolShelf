package shelf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestEnvironmentReadOnly(t *testing.T) {
	calls := 0
	cmd := func(_ time.Duration, manager string, args ...string) (string, error) {
		if manager != "mise" {
			t.Fatal(manager)
		}
		switch strings.Join(args, " ") {
		case "ls --installed --json":
			return `{"node":[{"version":"22.0.0","active":false}]}`, nil
		case "exec node@22.0.0 -- npm list -g --depth=0 --json --long":
			calls++
			return `{"dependencies":{"old-cli":{"version":"2.0.1"}}}`, nil
		default:
			t.Fatal(args)
			return "", nil
		}
	}
	rows, err := environmentList("npm", "node", "22.0.0", cmd)
	if err != nil || len(rows) != 1 || rows[0].Active || rows[0].Name != "old-cli" {
		t.Fatal(rows, err)
	}
	for _, tc := range [][3]string{{"npm", "node", "20"}, {"npm", "node", "--help"}, {"bun", "node", "22.0.0"}, {"unknown", "node", "22.0.0"}} {
		if _, err := environmentList(tc[0], tc[1], tc[2], cmd); err == nil {
			t.Fatal(tc)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestGoToolInstall(t *testing.T) {
	dir := t.TempDir()
	pkg := "github.com/wailsapp/wails/v3/cmd/wails3"
	env := goEnvironment{GOBIN: dir, GOPATH: t.TempDir()}
	raw, _ := json.Marshal(env)
	installs := 0
	cmd := func(_ time.Duration, m string, args ...string) (string, error) {
		if m == "mise" {
			return `{}`, nil
		}
		if args[0] == "env" {
			return string(raw), nil
		}
		if m != "go" || strings.Join(args, " ") != "install "+pkg+"@v3.1.0" {
			t.Fatal(m, args)
		}
		installs++
		return "", nil
	}
	if _, err := runGoTool("install", pkg, "v3.1.0", cmd); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../wails3", "x.org/foo/../bin", "x.org/foo/go", "x.org/pkg@v1", "-x", "x.org/foo/gofmt"} {
		if goCommand(bad) != "" {
			t.Fatal(bad)
		}
	}
	if goCommand("example.org/tool/v3") != "tool" {
		t.Fatal("major suffix")
	}
	file := filepath.Join(dir, "wails3")
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(file, []byte("not a Go tool"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"remove", "install", "update"} {
		if _, err := runGoTool(action, pkg, "v3.1.0", cmd); err == nil {
			t.Fatal(action)
		}
	}
	if _, err := os.Stat(file); err != nil || installs != 1 {
		t.Fatal(err, installs)
	}
}

func TestGoUpdateModule(t *testing.T) {
	items := []Item{{Name: "cli", Active: true, Version: "v1.0.0", module: "example.org/tool"}, {Name: "old", Active: false, Version: "v1.0.0", module: "example.org/old"}}
	updates, err := goUpdates(items, func(_ time.Duration, m string, args ...string) (string, error) {
		if m != "go" || strings.Join(args, " ") != "list -m -u -e -json example.org/tool@v1.0.0" {
			t.Fatal(args)
		}
		return `{"Path":"example.org/tool","Version":"v1.0.0","Update":{"Version":"v1.1.0"}}`, nil
	})
	if err != nil || updates["cli"].Latest != "v1.1.0" {
		t.Fatal(err, updates)
	}
}

func TestEnvironmentLocal(t *testing.T) {
	if os.Getenv("SHELF_INTEGRATION") != "1" {
		t.Skip("local toolchains")
	}
	s := Service{}
	rows, err := s.List("go")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		t.Log(r.GoEnv, r.Name, r.Version, r.Command, r.Active)
	}
	refs, err := s.List("mise")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs {
		if r.Active || (r.Name != "node" && r.Name != "pnpm") {
			continue
		}
		m := "npm"
		if r.Name == "pnpm" {
			m = "pnpm"
		}
		pkgs, e := s.EnvironmentList(m, r.Name, r.Version)
		if e != nil {
			t.Error(e)
		}
		t.Log(m, r.Version, len(pkgs))
	}
}
