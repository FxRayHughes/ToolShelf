package shelf

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestDevToolLocalInventory(t *testing.T) {
	if os.Getenv("SHELF_INTEGRATION") != "1" {
		t.Skip("local read-only test")
	}
	for _, id := range []string{"cargo", "dotnet", "pipx", "uv", "bun"} {
		t.Run(id, func(t *testing.T) {
			if !hasProgram(id) {
				t.Skip("not installed")
			}
			rows, err := extraList(id)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%d direct installs", len(rows))
		})
	}
}

func TestDevToolSamples(t *testing.T) {
	for _, s := range []struct{ id, call, sample, item, version string }{
		{"cargo", "install --list", "cargo-zigbuild v0.24.0:\r\n    cargo-zigbuild.exe\r\n", "cargo-zigbuild", "0.24.0"},
		{"dotnet", "tool list --global", "包 ID    版本   命令\r\n----------------\r\ndotnet-ef  9.1.0-preview.1   dotnet-ef\r\n", "dotnet-ef", "9.1.0-preview.1"},
		{"pipx", "list --json", `{"venvs":{"black-test":{"metadata":{"main_package":{"package":"black","package_version":"25.1.0","app_paths":[{"__Path__":"/venvs/black-test/bin/black"}]},"injected_packages":{"pytest":{"package_version":"8"}}}}}}`, "black-test", "25.1.0"},
		{"uv", "tool list", "ruff v0.16.0\n- ruff.exe\n- ruff-lsp.exe\n", "ruff", "0.16.0"},
		{"bun", "pm ls --global", "/home/dev/.bun/install/global node_modules (5)\n└── @org/my-cli@1.0.0\n    └── internal@2.0.0\n", "@org/my-cli", "1.0.0"},
	} {
		t.Run(s.id, func(t *testing.T) {
			rows, err := listDevTools(s.id, func(binary string, args ...string) (string, error) {
				if binary == "uv" && strings.Join(args, " ") == "tool dir" {
					return t.TempDir(), nil
				}
				if binary != s.id || strings.Join(args, " ") != s.call {
					t.Fatalf("unexpected command %s %v", binary, args)
				}
				return s.sample, nil
			})
			if err != nil || len(rows) != 1 || rows[0].Name != s.item || rows[0].Version != s.version || !rows[0].Active {
				t.Fatalf("%+v %v", rows, err)
			}
		})
	}
}

func TestDevToolArgs(t *testing.T) {
	for _, s := range []struct{ id, name, install, update, remove string }{
		{"cargo", "ripgrep", "install", "install", "uninstall"},
		{"dotnet", "dotnet-ef", "tool install --global", "tool update --global", "tool uninstall --global"},
		{"pipx", "black", "install", "upgrade", "uninstall"},
		{"uv", "ruff", "tool install", "tool upgrade", "tool uninstall"},
		{"bun", "@org/my-cli", "add --global", "update --global --latest", "remove --global"},
	} {
		for action, prefix := range map[string]string{"install": s.install, "update": s.update, "remove": s.remove} {
			args, err := devToolArgs(s.id, action, s.name)
			if err != nil || strings.Join(args, " ") != prefix+" "+s.name {
				t.Fatalf("%s %s: %v %v", s.id, action, args, err)
			}
		}
		for _, bad := range []string{"", "--all", "../a", "a b", "a;echo", "foo@1.0", "https://example.org", "@org/../test"} {
			if _, err := devToolArgs(s.id, "remove", bad); err == nil {
				t.Errorf("%s accepted %q", s.id, bad)
			}
		}
		if _, err := devToolArgs(s.id, "use", s.name); err == nil {
			t.Errorf("%s accepted use", s.id)
		}
	}
}

func TestDevEmptyAndLinked(t *testing.T) {
	rows, err := listDevTools("bun", func(string, ...string) (string, error) {
		return "", errors.New("error: No package.json was found for directory /home/user/.bun/install/global")
	})
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	if _, err = listDevTools("bun", func(string, ...string) (string, error) { return "", errors.New("denied") }); err == nil {
		t.Fatal("lost bun error")
	}
	rows, err = listDevTools("cargo", func(string, ...string) (string, error) {
		return "git-app v0.2.0 (https://example.org/repo#12):\n   git-app", nil
	})
	if err != nil || len(rows) != 1 || !rows[0].Linked {
		t.Fatal(rows, err)
	}
}
