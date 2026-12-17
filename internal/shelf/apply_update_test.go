package shelf

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func makeReleaseFixture(t *testing.T, names []string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	for _, name := range names {
		h := &zip.FileHeader{Name: name}
		h.SetMode(mode)
		w, e := z.CreateHeader(h)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte("bad")); e != nil {
			t.Fatal(e)
		}
	}
	if e := errors.Join(z.Close(), f.Close()); e != nil {
		t.Fatal(e)
	}
	return path
}

func TestReleaseRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "ToolShelf.exe")
	if e := os.WriteFile(exe, []byte("original"), 0755); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"../ToolShelf.exe", "/ToolShelf.exe", `..\ToolShelf.exe`, "ToolShelf.exe:stream", "ToolShelf.exe"} {
		z := makeReleaseFixture(t, []string{name}, 0755)
		if _, e := applyRelease(t.Context(), z, exe, "windows", "amd64", commitRelease); e == nil {
			t.Fatal(name)
		}
	}
	for _, z := range []string{makeReleaseFixture(t, []string{"ToolShelf.exe"}, os.ModeSymlink|0777), makeReleaseFixture(t, []string{"ToolShelf.exe", "ToolShelf.exe"}, 0755)} {
		if _, e := applyRelease(t.Context(), z, exe, "windows", "amd64", commitRelease); e == nil {
			t.Fatal(z)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := applyRelease(ctx, "", exe, "windows", "amd64", commitRelease); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	data, e := os.ReadFile(exe)
	if e != nil || string(data) != "original" {
		t.Fatal(e)
	}
	if files, e := os.ReadDir(dir); e != nil || len(files) != 1 {
		t.Fatal(files, e)
	}
}

func TestReleaseRollback(t *testing.T) {
	for _, fail := range []int{0, 1, 2, 3} {
		dir := t.TempDir()
		target := filepath.Join(dir, "ToolShelf.exe")
		staged := filepath.Join(dir, "new")
		if e := os.WriteFile(target, []byte("old"), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(staged, []byte("new"), 0755); e != nil {
			t.Fatal(e)
		}
		calls := 0
		backup, err := renameRelease(target, staged, dir, func(from, to string) error {
			calls++
			if calls == fail || fail == 3 && calls == 2 {
				return os.ErrPermission
			}
			return os.Rename(from, to)
		})
		if (err != nil) != (fail != 0) {
			t.Fatalf("%d: %v", fail, err)
		}
		if fail == 0 {
			if got, e := os.ReadFile(target); e != nil || string(got) != "new" {
				t.Fatal(e)
			}
		}
		if fail == 1 || fail == 2 {
			if backup != "" {
				t.Fatal(backup)
			}
			backup = target
		}
		if got, e := os.ReadFile(backup); e != nil || string(got) != "old" {
			t.Fatal(e)
		}
	}
}

// Run against an existing build without touching the original executable.
func TestReleaseLocalArchive(t *testing.T) {
	archive := os.Getenv("SHELF_TEST_RELEASE_ZIP")
	if archive == "" {
		t.Skip("optional release fixture")
	}
	binary, _ := releaseLayout(runtime.GOOS)
	exe := filepath.Join(t.TempDir(), filepath.FromSlash(binary))
	if e := os.MkdirAll(filepath.Dir(exe), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(exe, []byte("old"), 0755); e != nil {
		t.Fatal(e)
	}
	if _, e := applyRelease(t.Context(), archive, exe, runtime.GOOS, "wrong-arch", commitRelease); e == nil {
		t.Fatal("wrong architecture accepted")
	}
	backup, e := applyRelease(t.Context(), archive, exe, runtime.GOOS, runtime.GOARCH, commitRelease)
	if e != nil {
		t.Fatal(e)
	}
	if runtime.GOOS == "darwin" {
		backup = filepath.Join(backup, "Contents", "MacOS", "ToolShelf")
	}
	if data, e := os.ReadFile(backup); e != nil || string(data) != "old" {
		t.Fatal(e)
	}
	if f, e := os.Stat(exe); e != nil || f.Size() < 1024 {
		t.Fatal(e)
	}
}
