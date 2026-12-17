package shelf

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLocalReadOnly(t *testing.T) {
	if os.Getenv("SHELF_INTEGRATION") != "1" {
		t.Skip("set SHELF_INTEGRATION=1 to inspect local installations")
	}
	for _, manager := range (Service{}).Managers() {
		if isExtra(manager) {
			continue
		}
		t.Run(manager, func(t *testing.T) {
			rows, err := (Service{}).List(manager)
			if err != nil {
				t.Fatal(err)
			}
			active, linked := 0, 0
			for _, r := range rows {
				if r.Active {
					active++
				}
				if r.Linked {
					linked++
				}
				if r.Name == "" || r.Version == "" || (r.Path == "" && (manager == "mise" || manager == "npm" || manager == "pnpm" || manager == "scoop")) {
					t.Errorf("invalid item %+v", r)
				}
				if r.Name == "zig" || r.Name == "pnpm" {
					t.Logf("%+v", r)
				}
			}
			t.Logf("%d versions, %d active, %d linked", len(rows), active, linked)
		})
	}
}
func TestCommands(t *testing.T) {
	for _, tc := range []struct{ manager, action, name, version, want string }{
		{"mise", "install", "npm:@openai/codex", "", "use -g --pin npm:@openai/codex"},
		{"mise", "install", "go:github.com/wailsapp/wails/v3/cmd/wails3", "3.1.0", "use -g --pin go:github.com/wailsapp/wails/v3/cmd/wails3@3.1.0"},
		{"mise", "use", "java", "17.0.1+2", "use -g --pin java@17.0.1+2"},
		{"mise", "update", "java", "21", "upgrade --global --bump --no-prune java"},
		{"mise", "remove", "java", "17.0.1+2", "uninstall java@17.0.1+2"},
		{"npm", "install", "@foo/cli", "1.2.0", "install -g @foo/cli@1.2.0"},
		{"pnpm", "remove", "@foo/cli", "21", "remove -g @foo/cli"},
		{"scoop", "install", "main/rg", "14.0", ""},
		{"scoop", "install", "main/rg", "", "install main/rg"},
		{"winget", "install", "Git.Git", "2.52.0", "install --id Git.Git --exact --source winget --disable-interactivity --version 2.52.0"},
		{"winget", "remove", "Git.Git", "21", "uninstall --id Git.Git --exact --source winget --disable-interactivity --version 21"},
		{"winget", "update", "Git.Git", "21", "upgrade --id Git.Git --exact --source winget --disable-interactivity"},
		{"scoop", "update", "rg", "21", "update rg"},
		{"mise", "remove", "java", "21", ""}, {"mise", "remove", "java", "18", ""}, {"mise", "remove", "java", "17", ""},
		{"mise", "update", "rust", "21", ""}, {"npm", "remove", "pnpm", "21", ""}, {"npm", "remove", "npm", "21", ""},
		{"mise", "use", "java", "20", ""}, {"npm", "use", "foo", "21", ""}, {"npm", "remove", "foo", "18", ""},
		{"scoop", "remove", "foo", "17.0.1+2", ""}, {"scoop", "remove", "mise", "21", ""},
		{"scoop", "install", "../foo", "", ""}, {"mise", "install", "npm:--help", "", ""},
		{"npm", "install", "pkg&whoami", "", ""}, {"pnpm", "install", "xyz", "1.0.0|foo", ""},
		{"mise", "install", "http://example.invalid", "", ""}, {"mise", "install", "x", "%PATH%", ""},
	} {
		var got string
		if runtime.GOOS != "windows" && (tc.manager == "scoop" || tc.manager == "winget") {
			tc.want = ""
		}
		ls := func(string) ([]Item, error) {
			if tc.action == "install" {
				return nil, nil
			}
			return []Item{{Name: tc.name, Version: "21", Active: true, Linked: tc.name == "rust"}, {Name: tc.name, Version: "17.0.1+2"}, {Name: tc.name, Version: "18", Linked: true}}, nil
		}
		fake := func(_ time.Duration, m string, args ...string) (string, error) {
			if m != tc.manager {
				t.Fatal(m)
			}
			got = strings.Join(args, " ")
			return "ok", nil
		}
		_, err := run(tc.manager, tc.action, tc.name, tc.version, ls, fake)
		if got != tc.want || (err != nil) != (tc.want == "") {
			t.Errorf("%+v: %q %v", tc, got, err)
		}
	}
}
func TestNodeLists(t *testing.T) {
	for _, raw := range []string{`{"dependencies":{"@a/b":{"version":"1.2.3","path":"C:/example/cli"}}}`, `[{"dependencies":{"@a/b":{"version":"1.2.3","path":"C:/example/cli"}}}]`} {
		items, e := nodeItems("npm", raw)
		if e != nil || len(items) != 1 || items[0].Name != "@a/b" || items[0].Version != "1.2.3" {
			t.Fatal(items, e)
		}
	}
}

func TestReferences(t *testing.T) {
	root := filepath.ToSlash(t.TempDir())
	cmd := func(_ time.Duration, m string, args ...string) (string, error) {
		if m == "mise" {
			return `{"bun":[{"version":"1.0","install_path":"` + root + `/example-tools/bun","symlinked_to":"` + root + `/example-node/bun/bin"}]}`, nil
		}
		return `{"dependencies":{"bun":{"version":"1.0","path":"` + root + `/example-node/bun"},"bu":{"version":"1.0","path":"` + root + `/example-node/bu"}}}`, nil
	}
	rows, err := inventory("npm", cmd)
	if err != nil || len(rows) != 2 || rows[0].Linked || !rows[1].Linked {
		t.Fatal(rows, err)
	}
}

func TestInventoryWithoutMise(t *testing.T) {
	for _, id := range []string{"npm", "pnpm"} {
		rows, err := inventory(id, func(_ time.Duration, m string, args ...string) (string, error) {
			if m == "mise" {
				return "", &exec.Error{Name: "mise", Err: exec.ErrNotFound}
			}
			return `{"dependencies":{"hello":{"version":"1.0"}}}`, nil
		})
		if err != nil || len(rows) != 1 || rows[0].Linked {
			t.Fatal(id, rows, err)
		}
	}
}
