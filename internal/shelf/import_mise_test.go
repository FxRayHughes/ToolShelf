package shelf

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func miseFixture(t *testing.T) (string, string) {
	t.Helper()
	base := resolved(t.TempDir())
	data, src := filepath.Join(base, "mise"), filepath.Join(base, "原安装")
	t.Setenv("MISE_DATA_DIR", data)
	if err := os.MkdirAll(filepath.Join(src, "bin", "empty"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"bin/java.exe": "java", "release": "123", ".empty": ""} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	return data, src
}

func miseTestLink(t *testing.T, path, target string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", path, target).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	} else if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func TestImportMiseFullTree(t *testing.T) {
	data, src := miseFixture(t)
	ctx := t.Context()
	for _, alias := range []string{"8.0.472", "temurin-17.0.20+101", "21.0.0"} {
		for range 2 {
			dst, err := importMise(ctx, "java", alias, src)
			if err != nil || dst != filepath.Join(data, "installs", "java", alias) {
				t.Fatal(dst, err)
			}
			if err := verifyMiseImport(ctx, "java", alias, src); err != nil {
				t.Fatal(err)
			}
		}
	}
	dst := filepath.Join(data, "installs", "java", "8.0.472")
	for _, path := range []string{"bin/empty", ".empty", "bin/java.exe"} {
		if _, err := os.Stat(filepath.Join(dst, path)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dst, "release"), []byte("321"), 0644); err != nil {
		t.Fatal(err)
	}
	if verifyMiseImport(ctx, "java", "8.0.472", src) == nil {
		t.Fatal("missed same-size non-executable change")
	}
	if _, err := importMise(ctx, "java", "8.0.472", src); err == nil {
		t.Fatal("overwrote conflicting install")
	}
	if err := verifyMiseImport(ctx, "java", "21.0.0", src); err != nil {
		t.Fatal(err)
	}
}

func TestImportMiseJunction(t *testing.T) {
	data, src := miseFixture(t)
	if err := os.WriteFile(filepath.Join(src, "7z.exe"), []byte("7zip"), 0755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(data, "installs", "7zip", "local-win")
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatal(err)
	}
	miseTestLink(t, dst, src)
	ctx := t.Context()
	if verifyMiseImport(ctx, "7zip", "local-win", src) == nil {
		t.Fatal("accepted junction as a real install")
	}
	if _, err := importMise(ctx, "7zip", "local-win", src); err != nil {
		t.Fatal(err)
	}
	if err := verifyMiseImport(ctx, "7zip", "local-win", src); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		if _, err := os.Stat(filepath.Join(dst, "x64", "7z.exe")); err != nil {
			t.Fatal(err)
		}
	}
	backups, err := filepath.Glob(filepath.Join(data, "*.bak"))
	if err != nil || len(backups) != 1 || !miseSourceLink(backups[0], src) {
		t.Fatal(backups, err)
	}
}

func TestImportMiseRejectUnsafe(t *testing.T) {
	data, src := miseFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := importMise(ctx, "java", "8", src); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	reject := func(alias string) {
		t.Helper()
		if _, err := importMise(t.Context(), "java", alias, src); err == nil {
			t.Fatalf("unexpected success: %s", alias)
		}
	}
	for _, alias := range []string{"../other", "..", "x:y", "a/b", `a\b`} {
		reject(alias)
	}
	parent := filepath.Join(data, "installs", "java")
	if err := os.MkdirAll(parent, 0755); err != nil {
		t.Fatal(err)
	}
	other := resolved(t.TempDir())
	miseTestLink(t, filepath.Join(parent, "9"), other)
	reject("9")
	miseTestLink(t, filepath.Join(src, "persist"), other)
	reject("10")
	if !miseSourceLink(filepath.Join(parent, "9"), other) {
		t.Fatal("unrelated junction was changed")
	}
}
