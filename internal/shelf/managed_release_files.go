package shelf

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var errReleasePath = errors.New("请选择独立工具目录中的主程序或 JAR，不支持系统目录、共享目录和链接 / Unsafe installation path")
var errReleaseArchive = errors.New("压缩包不安全、不完整或无唯一同名入口 / Unsafe archive or missing unique entry point")

func managedRoot(file, mode string) (*os.Root, error) {
	if !filepath.IsAbs(file) || filepath.Clean(file) != file || strings.ContainsAny(file, "\r\n\x00") || !filepath.IsLocal(filepath.Base(file)) {
		return nil, errReleasePath
	}
	if mode == "jar" {
		if !strings.EqualFold(filepath.Ext(file), ".jar") || strings.Contains(filepath.Base(file), ":") {
			return nil, errReleasePath
		}
		// portableRoot checks an .exe suffix on Windows. Pin the same parent,
		// validating the actual JAR name and file separately.
		root, err := portableRoot(file + ".exe")
		if err != nil {
			return nil, err
		}
		if protectedPortable(filepath.Join(resolved(filepath.Dir(file)), filepath.Base(file)+".exe")) {
			root.Close()
			return nil, errReleasePath
		}
		return root, nil
	}
	if mode != "zip" || protectedPortable(file) {
		return nil, errReleasePath
	}
	if err := checkSelected(file); err != nil {
		return nil, err
	}
	dir := resolved(filepath.Dir(file))
	home, _ := os.UserHomeDir()
	conf, _ := os.UserConfigDir()
	cache, _ := os.UserCacheDir()
	for _, shared := range []string{home, conf, cache, os.TempDir(), os.Getenv("LOCALAPPDATA")} {
		if shared != "" && (sameFilePath(dir, shared) || sameFilePath(dir, resolved(shared))) {
			return nil, errReleasePath
		}
	}
	switch strings.ToLower(filepath.Base(dir)) {
	case "desktop", "downloads", "documents", "users", "home", "bin", "sbin", "tools", "apps", "opt", "tmp", "temp", "programs", "appdata", "桌面", "下载", "文档":
		return nil, errReleasePath
	}
	return portableRoot(file)
}

func managedInfo(root *os.Root, name string) (os.FileInfo, error) {
	fi, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if portableRedirect(fi) || !fi.Mode().IsRegular() || fi.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
		return nil, errReleasePath
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(fi, opened) || !managedSingle(f, opened) {
		return nil, errReleasePath
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	app, err := os.Stat(self)
	if err != nil || os.SameFile(app, fi) {
		return nil, errReleasePath
	}
	return fi, nil
}

func managedHash(ctx context.Context, file, mode string) (string, error) {
	root, err := managedRoot(file, mode)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return entryHash(ctx, root, filepath.Base(file), mode)
}
func entryHash(ctx context.Context, root *os.Root, name, mode string) (string, error) {
	fi, err := managedInfo(root, name)
	if err != nil {
		return "", err
	}
	if fi.Size() <= 0 || fi.Size() > portableLimit {
		return "", errReleasePath
	}
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if mode == "jar" {
		z, err := zip.NewReader(f, fi.Size())
		if err != nil {
			return "", err
		}
		valid := false
		for _, item := range z.File {
			if item.Mode().IsRegular() && (strings.HasSuffix(item.Name, ".class") || strings.EqualFold(item.Name, "META-INF/MANIFEST.MF")) {
				valid = true
				break
			}
		}
		if !valid {
			return "", errors.New("无效的 JAR / Invalid JAR")
		}
	} else if !nativePortable(f, fi) {
		return "", errReleasePath
	}
	h := sha256.New()
	if _, err = io.Copy(h, managedReader{ctx, io.NewSectionReader(f, 0, fi.Size())}); err != nil {
		return "", err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(fi, after) || after.Size() != fi.Size() || !after.ModTime().Equal(fi.ModTime()) || !managedSingle(f, after) {
		return "", errPortableChanged
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type managedReader struct {
	ctx context.Context
	src io.Reader
}

func (r managedReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(b)
}

// No extraction until the whole central directory is checked. Allow either
// a flat package or one common wrapper directory, never a guessed subtree.
func managedEntries(z *zip.Reader, entry string) ([]managedFile, error) {
	if len(z.File) > 10000 {
		return nil, errReleaseArchive
	}
	var files []managedFile
	var total uint64
	seen := map[string]bool{}
	prefix := ""
	found := false
	for _, item := range z.File {
		name := strings.TrimSuffix(item.Name, "/")
		if len(name) > 1024 || !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) || strings.ContainsAny(name, "\\:\x00\r\n~") || item.NonUTF8 {
			return nil, errReleaseArchive
		}
		// ZIP may encode a link as a Unix mode or a Windows reparse point.
		if item.Mode()&os.ModeSymlink != 0 || (!item.Mode().IsRegular() && !item.Mode().IsDir()) || item.ExternalAttrs&0x400 != 0 {
			return nil, errReleaseArchive
		}
		for _, part := range strings.Split(name, "/") {
			if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
				return nil, errReleaseArchive
			}
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, errReleaseArchive
		}
		seen[key] = true
		if item.Mode().IsDir() {
			continue
		}
		if item.UncompressedSize64 > portableLimit {
			return nil, errReleaseArchive
		}
		total += item.UncompressedSize64
		if total > 2<<30 {
			return nil, errReleaseArchive
		}
		if path.Base(name) == entry {
			if found || strings.Count(name, "/") > 1 {
				return nil, errReleaseArchive
			}
			found = true
			prefix = strings.TrimSuffix(name, entry)
		}
		files = append(files, managedFile{name: name, item: item})
	}
	if !found {
		return nil, errReleaseArchive
	}
	for i, f := range files {
		if !strings.HasPrefix(f.name, prefix) {
			return nil, errReleaseArchive
		}
		files[i].name = filepath.FromSlash(strings.TrimPrefix(f.name, prefix))
	}
	return files, nil
}

// Existing user files are preserved by default, including unknown extensions.
// Replace only the entry, binaries and shipped runtime resources.
func managedReplace(name string) bool {
	parts := strings.Split(strings.ToLower(filepath.ToSlash(name)), "/")
	for _, p := range parts {
		switch p {
		case "config", "configs", "conf", "settings", "data", "userdata", "user data", "profiles", "profile", "logs", "plugins", "extensions", "saves", "keys", "preferences":
			return false
		}
	}
	switch filepath.Ext(parts[len(parts)-1]) {
	case ".exe", ".dll", ".so", ".dylib", ".jar", ".pak", ".asar", ".wasm", ".node", ".pyd", ".class":
		return true
	}
	return false
}

type managedFile struct {
	name string
	item *zip.File
	old  os.FileInfo
}

// Reject redirects even when they stay inside the root. os.Root also keeps
// traversal confined if a parent is swapped during the operation.
func managedParents(root *os.Root, name string, created *[]string) error {
	dir := "."
	parts := strings.Split(name, string(filepath.Separator))
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		fi, err := root.Lstat(dir)
		if os.IsNotExist(err) {
			if created == nil {
				return nil
			}
			if err = root.Mkdir(dir, 0755); err != nil {
				return err
			}
			*created = append(*created, dir)
			continue
		}
		if err != nil {
			return err
		}
		if !fi.IsDir() || portableRedirect(fi) {
			return errReleasePath
		}
	}
	return nil
}

func stageManaged(ctx context.Context, root *os.Root, dest string, src io.ReadCloser, perm os.FileMode, size int64) error {
	defer src.Close()
	if err := root.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	f, err := root.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, managedReader{ctx, io.LimitReader(src, size+1)})
	if err != nil {
		return err
	}
	if n != size {
		return errReleaseArchive
	}
	if err = f.Chmod(perm); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

func installManaged(ctx context.Context, r binding, file string) (string, string, error) {
	root, err := managedRoot(r.Path, r.Mode)
	if err != nil {
		return "", "", err
	}
	defer root.Close()
	entry := filepath.Base(r.Path)
	files := []managedFile{{name: entry}}
	if r.Mode == "zip" {
		z, e := zip.OpenReader(file)
		if e != nil {
			return "", "", e
		}
		defer z.Close()
		if files, err = managedEntries(&z.Reader, entry); err != nil {
			return "", "", err
		}
	}
	stage := ".toolshelf-" + rand.Text()
	if err = root.Mkdir(stage, 0700); err != nil {
		return "", "", err
	}
	defer root.RemoveAll(stage)
	var changes []managedFile
	for _, f := range files {
		if err = ctx.Err(); err != nil {
			return "", "", err
		}
		if err = managedParents(root, f.name, nil); err != nil {
			return "", "", err
		}
		f.old, err = managedInfo(root, f.name)
		if err != nil && (!os.IsNotExist(err) || f.name == entry) {
			return "", "", err
		}
		if f.old != nil && f.name != entry && !managedReplace(f.name) {
			continue
		}
		var src io.ReadCloser
		var size int64
		perm := os.FileMode(0644)
		if f.item != nil {
			size = int64(f.item.UncompressedSize64)
			perm |= f.item.Mode().Perm() & 0111
			src, err = f.item.Open()
		} else {
			fi, e := os.Stat(file)
			if e != nil {
				return "", "", e
			}
			size = fi.Size()
			src, err = os.Open(file)
		}
		if err != nil {
			return "", "", err
		}
		if f.old != nil {
			perm = f.old.Mode().Perm()
		}
		if err = stageManaged(ctx, root, filepath.Join(stage, f.name), src, perm, size); err != nil {
			return "", "", err
		}
		changes = append(changes, f)
	}
	sum, err := entryHash(ctx, root, filepath.Join(stage, entry), r.Mode)
	if err != nil {
		return "", "", err
	}
	if got, e := entryHash(ctx, root, entry, r.Mode); e != nil || got != r.SHA {
		return "", "", errPortableChanged
	}
	backup := stage + ".bak"
	if err = root.Mkdir(backup, 0700); err != nil {
		return "", "", err
	}
	backupPath := filepath.Join(filepath.Dir(r.Path), backup)
	if err = commitManaged(ctx, root, stage, backup, changes); err != nil {
		return "", "", fmt.Errorf("%w · Backup: %s", err, backupPath)
	}
	return backupPath, sum, nil
}

// Link each old file into a private backup before replacing it atomically.
// A failed update restores replaced files in reverse order and unlinks only
// files it actually introduced. Never delete the backup on rollback failure.
func commitManaged(ctx context.Context, root *os.Root, stage, backup string, changes []managedFile) (err error) {
	var created []string
	var applied []managedFile
	defer func() {
		if err == nil {
			return
		}
		for i := len(applied) - 1; i >= 0; i-- {
			f := applied[i]
			var e error
			if f.old != nil {
				e = root.Rename(filepath.Join(backup, f.name), f.name)
			} else {
				e = root.Remove(f.name)
			}
			if e != nil {
				err = errors.Join(err, fmt.Errorf("回滚失败 / Rollback failed: %w", e))
			}
		}
		for i := len(created) - 1; i >= 0; i-- {
			_ = root.Remove(created[i])
		}
	}()
	for _, f := range changes {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = managedParents(root, f.name, &created); err != nil {
			return err
		}
		src := filepath.Join(stage, f.name)
		if f.old == nil {
			// Link, not Rename, so a concurrently created user file is never replaced.
			if err = root.Link(src, f.name); err != nil {
				return err
			}
		} else {
			old := filepath.Join(backup, f.name)
			if err = root.MkdirAll(filepath.Dir(old), 0700); err != nil {
				return err
			}
			fi, e := managedInfo(root, f.name)
			if e != nil || !os.SameFile(fi, f.old) || fi.Size() != f.old.Size() || !fi.ModTime().Equal(f.old.ModTime()) {
				return errPortableChanged
			}
			if err = root.Link(f.name, old); err != nil {
				return err
			}
			linked, e := root.Lstat(old)
			if e != nil || portableRedirect(linked) || !os.SameFile(fi, linked) {
				_ = root.Remove(old)
				return errPortableChanged
			}
			if err = root.Rename(src, f.name); err != nil {
				_ = root.Remove(old)
				return err
			}
		}
		applied = append(applied, f)
	}
	return ctx.Err()
}
