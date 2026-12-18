package shelf

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const portableLimit = 512 << 20

var errPortable = errors.New("仅支持本机架构的独立可执行文件，不允许系统目录、链接或多文件应用")
var errPortableChanged = errors.New("文件已变化，请重新确认接管")

// Pin the directory and perform subsequent operations relative to it. Refuse
// redirects even if they resolve to a location under the same directory.
func portableRoot(path string) (*os.Root, error) {
	if !filepath.IsAbs(path) || path != filepath.Clean(path) || !filepath.IsLocal(filepath.Base(path)) {
		return nil, errPortable
	}
	dir := filepath.Dir(path)
	if dir == filepath.Dir(dir) || protectedPortable(path) {
		return nil, errPortable
	}
	for p := dir; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() || portableRedirect(info) {
			return nil, errPortable
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	parent, err := root.Stat(".")
	current, e := os.Stat(dir)
	if err != nil || e != nil || !os.SameFile(parent, current) || protectedPortable(resolved(path)) {
		root.Close()
		return nil, errPortable
	}
	return root, nil
}

func portableOpen(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || portableRedirect(info) || info.Size() <= 0 || info.Size() > portableLimit || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
		return nil, nil, errPortable
	}
	self, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	app, err := os.Stat(self)
	if err != nil {
		return nil, nil, err
	}
	if os.SameFile(info, app) {
		return nil, nil, errPortable
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(opened, info) || !portableSingle(f, opened) || !nativePortable(f, opened) {
		f.Close()
		return nil, nil, errPortable
	}
	return f, opened, nil
}

func portableStream(ctx context.Context, src *os.File, info os.FileInfo, dst io.Writer) (string, error) {
	h := sha256.New()
	sink := io.MultiWriter(dst, h)
	reader := io.NewSectionReader(src, 0, info.Size())
	buf := make([]byte, 128<<10)
	for left := info.Size(); left > 0; {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := io.ReadFull(reader, buf[:min(left, int64(len(buf)))])
		if err != nil {
			return "", err
		}
		if _, err = sink.Write(buf[:n]); err != nil {
			return "", err
		}
		left -= int64(n)
	}
	after, err := src.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) || !portableSingle(src, after) {
		return "", errPortableChanged
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func portableHash(path string) (string, error) {
	root, err := portableRoot(path)
	if err != nil {
		return "", err
	}
	defer root.Close()
	f, info, err := portableOpen(root, filepath.Base(path))
	if err != nil {
		return "", err
	}
	defer f.Close()
	return portableStream(context.Background(), f, info, io.Discard)
}

func replacePortable(ctx context.Context, target, source, expectedSHA string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	name := filepath.Base(target)
	if !strings.EqualFold(name, filepath.Base(source)) || len(expectedSHA) != 64 {
		return "", errPortable
	}
	root, err := portableRoot(target)
	if err != nil {
		return "", err
	}
	defer root.Close()
	from, err := portableRoot(source)
	if err != nil {
		return "", err
	}
	defer from.Close()
	src, sInfo, err := portableOpen(from, filepath.Base(source))
	if err != nil {
		return "", err
	}
	defer src.Close()
	old, oInfo, err := portableOpen(root, name)
	if err != nil {
		return "", err
	}
	defer old.Close()
	if os.SameFile(sInfo, oInfo) {
		return "", errPortable
	}
	id := ".toolshelf-" + rand.Text()
	stage, backup := id+".tmp", id+".bak"
	tmp, err := root.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	defer root.Remove(stage)
	defer tmp.Close()
	if _, err = portableStream(ctx, src, sInfo, tmp); err != nil {
		return "", err
	}
	if err = tmp.Chmod(oInfo.Mode().Perm()); err != nil {
		return "", err
	}
	if err = tmp.Sync(); err != nil {
		return "", err
	}
	staged, err := tmp.Stat()
	if err != nil {
		return "", err
	}
	if err = tmp.Close(); err != nil {
		return "", err
	}
	got, err := portableStream(ctx, old, oInfo, io.Discard)
	if err != nil {
		return "", err
	}
	if got != expectedSHA {
		return "", errPortableChanged
	}
	if err = old.Close(); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	// Same-directory link + rename keeps the original in place if commit fails.
	// No in-place truncation and no gap during which the target would be absent.
	if err = root.Link(name, backup); err != nil {
		return "", fmt.Errorf("备份失败：%w", err)
	}
	keep := false
	defer func() {
		if !keep {
			_ = root.Remove(backup)
		}
	}()
	for p, expected := range map[string]os.FileInfo{stage: staged, backup: oInfo, name: oInfo} {
		current, e := root.Lstat(p)
		if e != nil || portableRedirect(current) || !os.SameFile(expected, current) || current.Size() != expected.Size() || !current.ModTime().Equal(expected.ModTime()) {
			return "", errPortableChanged
		}
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = root.Rename(stage, name); err != nil {
		return "", fmt.Errorf("替换失败，原文件未改动：%w", err)
	}
	keep = true
	return filepath.Join(filepath.Dir(target), backup), nil
}
