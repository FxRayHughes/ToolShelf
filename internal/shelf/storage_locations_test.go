package shelf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func storageFixture(t *testing.T) func(string) string {
	t.Helper()
	root := resolved(t.TempDir())
	mkdir := func(path string) string {
		t.Helper()
		p := filepath.Join(root, path)
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	home := mkdir("home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, key := range []string{"MISE_DATA_DIR", "MISE_CACHE_DIR", "SCOOP", "SCOOP_CACHE", "XDG_CONFIG_HOME", "CARGO_HOME", "CARGO_INSTALL_ROOT", "BUN_INSTALL", "BUN_INSTALL_GLOBAL_DIR", "BUN_INSTALL_CACHE_DIR", "DOTNET_CLI_HOME"} {
		t.Setenv(key, "")
	}
	return mkdir
}

func TestStorageLocationsMiseNested(t *testing.T) {
	mkdir := storageFixture(t)
	data := mkdir("disks/mise")
	mkdir("disks/mise/installs")
	cache := mkdir("disks/mise/cache")
	cmd := func(_ time.Duration, m string, args ...string) (string, error) {
		if m != "mise" || strings.Join(args, " ") != "doctor --json" {
			t.Fatal(m, args)
		}
		doc, _ := json.Marshal(map[string]any{"dirs": map[string]string{"data": data, "cache": cache}})
		return string(doc), nil
	}
	rows, err := discoverStorage("mise", cmd)
	if err != nil || len(rows) != 2 || rows[0].Key != "mise-data" || rows[1].Key != "mise-cache" || rows[0].Path != data || rows[1].Path != cache || rows[0].Issue+rows[1].Issue != "" {
		t.Fatal(rows, err)
	}
	other := mkdir("newdisk/chosen name")
	mkdir("newdisk/chosen name/installs")
	link := filepath.Join(mkdir("links"), "mise")
	second := filepath.Join(mkdir("home"), "mise")
	if err := os.Symlink(other, link); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(link, second); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MISE_DATA_DIR", second)
	t.Setenv("MISE_CACHE_DIR", cache)
	rows, err = discoverStorage("mise", nil)
	if err != nil || len(rows) != 2 || rows[0].Issue != "" || rows[0].Path != other || rows[0].Logical != second || rows[0].Key != "mise-data" {
		t.Fatal(rows, err)
	}
}

func TestStorageLocationsUnsafe(t *testing.T) {
	mkdir := storageFixture(t)
	t.Setenv("ProgramFiles", mkdir("shared"))
	mkdir("home/Documents/installs")
	mkdir("shared/mise/installs")
	mkdir("project/mise/installs")
	mkdir("project/mise/.git")
	for _, p := range []string{mkdir("home"), mkdir("home/Documents"), mkdir("shared/mise"), mkdir("project/mise"), mkdir("other"), "relative", "//remote/share", "bad\npath"} {
		t.Setenv("MISE_DATA_DIR", p)
		t.Setenv("MISE_CACHE_DIR", p)
		rows, _ := discoverStorage("mise", nil)
		for _, r := range rows {
			if r.Issue == "" {
				t.Fatalf("unsafe source: %+v", r)
			}
		}
	}
	if _, err := discoverStorage("winget", nil); err == nil {
		t.Fatal("system manager accepted")
	}
}

func TestStorageLocationsManagers(t *testing.T) {
	mkdir := storageFixture(t)
	sdk := mkdir("sdk/bin")
	mkdir("sdk/bin/go.exe")
	g, _ := json.Marshal(map[string]string{"GOBIN": sdk, "GOPATH": mkdir("home/go"), "GOCACHE": mkdir("go-build"), "GOMODCACHE": mkdir("home/go/pkg/mod")})
	for _, path := range []string{"home/go/bin", "home/scoop/apps", "home/scoop/cache", "home/.cargo/bin", "home/.cargo/registry", "home/.bun/install/global/node_modules", "home/.bun/install/cache", "home/.dotnet/tools", "home/.npm/_cacache"} {
		mkdir(path)
	}
	responses := map[string]string{
		"npm root -g": mkdir("node/node_modules"), "npm config get cache": mkdir("home/.npm"),
		"go env -json GOBIN GOPATH GOCACHE GOMODCACHE": string(g),
		"pnpm root -g": mkdir("pnpm/global/v11"), "pnpm store path": mkdir("pnpm/store/v11"),
		"uv tool dir": mkdir("uv/tools"), "uv cache dir": mkdir("uv/cache"),
		"pipx environment --value PIPX_LOCAL_VENVS": mkdir("pipx/venvs"), "pipx environment --value PIPX_VENV_CACHEDIR": mkdir(".cache/pipx"),
		"brew --cache": mkdir("Library/Caches/Homebrew"),
		"dotnet nuget locals http-cache --list --force-english-output": "http-cache: " + mkdir("NuGet/v3-cache"),
	}
	cmd := func(_ time.Duration, m string, args ...string) (string, error) {
		k := m + " " + strings.Join(args, " ")
		v, ok := responses[k]
		if !ok {
			t.Fatal(k)
		}
		return v, nil
	}
	for m, n := range map[string]int{"go": 3, "npm": 2, "pnpm": 2, "scoop": 2, "cargo": 2, "bun": 2, "uv": 2, "pipx": 2, "dotnet": 2, "brew": 1} {
		rows, err := discoverStorage(m, cmd)
		if err != nil || len(rows) != n {
			t.Fatal(m, rows, err)
		}
		for _, row := range rows {
			if row.Issue != "" || row.Path == sdk || row.Path == mkdir("node") || row.Path == mkdir("home/.npm") {
				t.Fatal(row)
			}
		}
	}
	for _, path := range []string{mkdir("node"), mkdir("project/node_modules")} {
		mkdir("project/package.json")
		responses["npm root -g"] = path
		rows, _ := discoverStorage("npm", cmd)
		for _, row := range rows {
			if row.Kind == "modules" && row.Issue == "" {
				t.Fatal(row)
			}
		}
	}
}

func TestStorageLocationsReadOnlyProbe(t *testing.T) {
	if os.Getenv("TOOLSHELF_STORAGE_PROBE") != "1" {
		t.Skip("opt-in local path queries")
	}
	for _, m := range []string{"mise", "scoop", "npm", "pnpm", "go", "cargo", "bun", "dotnet"} {
		rows, err := (Service{}).StorageLocations(m)
		t.Log(m, rows, err)
	}
}
