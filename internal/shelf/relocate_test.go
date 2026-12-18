package shelf

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func relocationCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func relocationFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "old")
	dst := filepath.Join(root, "new & 新")
	relocationCheck(t, os.MkdirAll(filepath.Join(src, "v1"), 0700))
	relocationCheck(t, os.WriteFile(filepath.Join(src, "v1", "bin"), []byte("abc"), 0755))
	return root, src, dst
}

func TestRelocateLinks(t *testing.T) {
	root, src, dst := relocationFixture(t)
	ext := filepath.Join(root, "external")
	relocationCheck(t, os.Mkdir(ext, 0700))
	relocationCheck(t, os.Mkdir(dst, 0700))
	for name, target := range map[string]string{"current": filepath.Join(src, "v1"), "ext": ext, "stale": filepath.Join(src, "gone"), "loop": src} {
		relocationCheck(t, relocationLink(target, filepath.Join(src, name), true))
	}
	size, count, err := inspectRelocation(t.Context(), src, dst)
	relocationCheck(t, err)
	if size != 3 || count != 1 {
		t.Fatal(size, count)
	}
	last := -1
	backup, err := relocateStorage(t.Context(), src, dst, func(n int) {
		if n <= last {
			t.Fatal(n)
		}
		last = n
	})
	relocationCheck(t, err)
	if last != 100 {
		t.Fatal(last)
	}
	for link, want := range map[string]string{src: dst, filepath.Join(dst, "ext"): ext, filepath.Join(dst, "current"): filepath.Join(dst, "v1"), filepath.Join(dst, "loop"): dst, filepath.Join(dst, "stale"): filepath.Join(dst, "gone")} {
		got, err := os.Readlink(link)
		relocationCheck(t, err)
		if got != want {
			t.Errorf("%s -> %s want %s", link, got, want)
		}
	}
	relocationCheck(t, os.WriteFile(filepath.Join(src, "current", "bin"), []byte("def"), 0755))
	for path, want := range map[string]string{dst: "def", backup: "abc"} {
		data, err := os.ReadFile(filepath.Join(path, "v1", "bin"))
		relocationCheck(t, err)
		if string(data) != want {
			t.Error(path, string(data))
		}
	}
}

func TestRelocateReject(t *testing.T) {
	root, src, dst := relocationFixture(t)
	link := filepath.Join(root, "alias")
	relocationCheck(t, relocationLink(src, link, true))
	for _, target := range []string{"relative", src, root, filepath.Join(src, "new"), link, filepath.Join(link, "child"), filepath.VolumeName(root) + string(filepath.Separator), root + string(filepath.Separator) + ".." + string(filepath.Separator) + "other"} {
		if _, _, err := inspectRelocation(t.Context(), src, target); err == nil {
			t.Error(target)
		}
	}
	relocationCheck(t, os.Mkdir(dst, 0700))
	relocationCheck(t, os.WriteFile(filepath.Join(dst, "x"), nil, 0600))
	if _, err := relocateStorage(t.Context(), src, dst, nil); err == nil {
		t.Fatal("nonempty destination")
	}
	relocationCheck(t, os.Link(filepath.Join(src, "v1", "bin"), filepath.Join(root, "hard")))
	if _, _, err := inspectRelocation(t.Context(), src, filepath.Join(root, "other")); err == nil {
		t.Fatal("hard link")
	}
}

func TestRelocateRollbackAfterRename(t *testing.T) {
	root, src, dst := relocationFixture(t)
	relocationCheck(t, os.Mkdir(dst, 0700))
	orig, err := os.Stat(dst)
	relocationCheck(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	backup, err := relocateStorage(ctx, src, dst, func(n int) {
		if n == 95 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || backup != "" {
		t.Fatal(backup, err)
	}
	restored, err := os.Stat(dst)
	relocationCheck(t, err)
	if !os.SameFile(orig, restored) {
		t.Fatal("did not restore original empty directory")
	}
	items, err := os.ReadDir(root)
	relocationCheck(t, err)
	if len(items) != 2 {
		t.Fatal(items)
	}
	data, err := os.ReadFile(filepath.Join(src, "v1", "bin"))
	relocationCheck(t, err)
	if string(data) != "abc" {
		t.Fatal(string(data))
	}
}

func TestRelocateAbort(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		_, src, dst := relocationFixture(t)
		file := filepath.Join(src, "v1", "bin")
		fi, err := os.Stat(file)
		relocationCheck(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		_, err = relocateStorage(ctx, src, dst, func(n int) {
			if n == 80 {
				if cancelled {
					cancel()
					return
				}
				relocationCheck(t, os.WriteFile(file, []byte("xyz"), 0755))
				relocationCheck(t, os.Chtimes(file, fi.ModTime(), fi.ModTime()))
			}
		})
		cancel()
		if err == nil || cancelled && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if _, err = os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		fi, err = os.Lstat(src)
		relocationCheck(t, err)
		if !fi.IsDir() {
			t.Fatal("lost source")
		}
	}
}
