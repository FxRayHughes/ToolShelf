package shelf

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPortableCopy(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, e := portableHash(exe); e == nil {
		t.Fatal("accepted self")
	}
	data, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal(e)
	}
	target, source := filepath.Join(t.TempDir(), "portable.exe"), filepath.Join(t.TempDir(), "portable.exe")
	if err = os.WriteFile(target, data, 0755); err != nil {
		t.Fatal(err)
	}
	old, e := portableHash(target)
	if e != nil {
		t.Fatal(e)
	}
	if old != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal("wrong original hash")
	}
	if err = os.WriteFile(source, []byte("not an executable"), 0755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, e = replacePortable(ctx, target, source, old); e == nil {
		t.Fatal("accepted malformed executable")
	}
	if err = os.WriteFile(source, append(data, '!'), 0755); err != nil {
		t.Fatal(err)
	}
	next, e := portableHash(source)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = replacePortable(ctx, target, source, next); e == nil {
		t.Fatal("accepted stale hash")
	}
	stop, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = replacePortable(stop, target, source, old); e == nil {
		t.Fatal("ignored cancellation")
	}
	if _, e = replacePortable(ctx, target, target, old); e == nil {
		t.Fatal("accepted same file")
	}
	if files, e := os.ReadDir(filepath.Dir(target)); e != nil || len(files) != 1 {
		t.Fatal("staging files left behind", files, e)
	}
	backup, e := replacePortable(ctx, target, source, old)
	if e != nil {
		t.Fatal(e)
	}
	if filepath.Dir(backup) != filepath.Dir(target) {
		t.Fatal("backup outside destination directory")
	}
	original, e := os.ReadFile(backup)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(original)) != old {
		t.Fatal("backup mismatch", e)
	}
	if got, e := portableHash(target); e != nil || got != next {
		t.Fatal("updated file mismatch", got, e)
	}
	if e := os.Link(target, target+".second.exe"); e != nil {
		t.Fatal(e)
	}
	if _, e := portableHash(target); e == nil {
		t.Fatal("accepted hard link")
	}
}

func TestPortableLinkRejection(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "file.exe")
	if e := os.WriteFile(src, []byte("fixture"), 0755); e != nil {
		t.Fatal(e)
	}
	linked := filepath.Join(t.TempDir(), "via-link")
	if e := os.Symlink(dir, linked); e != nil {
		t.Skip(e)
	}
	if r, e := portableRoot(filepath.Join(linked, "file.exe")); e == nil {
		r.Close()
		t.Fatal("accepted linked directory")
	}
}
