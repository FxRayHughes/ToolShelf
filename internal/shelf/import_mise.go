package shelf

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func miseImportRoot() (string, error) { return miseInstalls(context.Background()) }

func miseInstalls(ctx context.Context) (string, error) {
	data := os.Getenv("MISE_DATA_DIR")
	if data == "" {
		out, err := (operation{ctx: ctx}).execute(15*time.Second, "mise", "doctor", "--json")
		if err != nil {
			return "", err
		}
		var result struct{ Dirs struct{ Data string } }
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			return "", err
		}
		data = result.Dirs.Data
	}
	data = filepath.Clean(data)
	if !filepath.IsAbs(data) || filepath.Dir(data) == data {
		return "", errors.New("无法确认 mise 数据目录")
	}
	return filepath.Join(resolved(data), "installs"), nil
}

var miseComponent = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+-]*$`)

func miseUnsafeDir(dir string) bool {
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir || filepath.Dir(dir) == dir {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && contains(dir, home) {
		return true
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{"/dev", "/sys", "/proc", "/etc", "/boot", "/bin", "/sbin", "/usr/bin", "/usr/sbin"} {
			if contains(p, dir) {
				return true
			}
		}
		return false
	}
	if len(filepath.VolumeName(dir)) != 2 || contains(os.Getenv("SystemRoot"), dir) {
		return true
	}
	for _, part := range strings.Split(dir[3:], `\`) {
		if !filepath.IsLocal(part) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return true
		}
	}
	for _, key := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramData", "LOCALAPPDATA", "APPDATA"} {
		if contains(dir, os.Getenv(key)) {
			return true
		}
	}
	return false
}

// Never create a directory through a junction (including a redirected installs
// or tool directory). A missing suffix is allowed only for the destination.
func miseDirectory(dir string, missingOK bool) error {
	for p := dir; ; p = filepath.Dir(p) {
		fi, err := os.Lstat(p)
		if err != nil && !(missingOK && os.IsNotExist(err)) {
			return err
		}
		if fi != nil && (!fi.IsDir() || portableRedirect(fi)) {
			return fmt.Errorf("拒绝链接或非目录：%s", p)
		}
		if p == filepath.Dir(p) {
			return nil
		}
	}
}

func miseDestination(ctx context.Context, tool, alias, source string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	for _, part := range []string{tool, alias} {
		if !miseComponent.MatchString(part) || !filepath.IsLocal(part) || strings.HasSuffix(part, ".") {
			return "", errors.New("无效的 mise 工具名或版本")
		}
	}
	if miseUnsafeDir(source) {
		return "", errors.New("需要有效的原安装目录绝对路径")
	}
	if err := miseDirectory(source, false); err != nil {
		return "", err
	}
	root, err := miseInstalls(ctx)
	if err != nil {
		return "", err
	}
	parent := filepath.Join(root, tool)
	if miseUnsafeDir(parent) {
		return "", errors.New("不安全的 mise 安装目录")
	}
	if err := miseDirectory(parent, true); err != nil {
		return "", err
	}
	if contains(source, root) || contains(root, source) || contains(resolved(source), resolved(filepath.Dir(root))) || contains(resolved(root), resolved(source)) {
		return "", errors.New("原安装目录与 mise 安装目录重叠")
	}
	return filepath.Join(parent, alias), nil
}

type miseEntry struct {
	mode os.FileMode
	size int64
	hash [sha256.Size]byte
}

// Use the same walk for sizing, copying and verification, including empty
// directories and zero-byte files. No symlinks or special files are followed.
func miseTree(ctx context.Context, path string, dst *os.Root, sizeOnly bool) (map[string]miseEntry, uint64, error) {
	if err := miseDirectory(path, false); err != nil {
		return nil, 0, err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, 0, err
	}
	defer root.Close()
	entries := make(map[string]miseEntry)
	buf := make([]byte, 128<<10)
	var total uint64
	files := 0
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		// Scoop keeps optional 7-Zip plugins in persist. Never walk a junction:
		// only an empty, verified, canonical plugin directory can be skipped.
		if portableRedirect(fi) && emptyScoopPlugin(path, name) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if portableRedirect(fi) || (!fi.IsDir() && !fi.Mode().IsRegular()) || fi.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
			return fmt.Errorf("安装树包含链接或特殊文件：%s", name)
		}
		if fi.IsDir() {
			entries[name] = miseEntry{mode: os.ModeDir}
			if dst != nil {
				return dst.Mkdir(name, 0755)
			}
			return nil
		}
		files++
		total += uint64(fi.Size())
		if sizeOnly {
			return nil
		}
		in, err := root.Open(name)
		if err != nil {
			return err
		}
		defer in.Close()
		opened, err := in.Stat()
		if err != nil || !os.SameFile(fi, opened) || !miseSingle(in, opened) {
			return fmt.Errorf("文件已变化或存在硬链接：%s", name)
		}
		h := sha256.New()
		var writer io.Writer = h
		var out *os.File
		if dst != nil {
			out, err = dst.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
			if err != nil {
				return err
			}
			defer out.Close()
			writer = io.MultiWriter(out, h)
		}
		for left := fi.Size(); left > 0; {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, err := io.ReadFull(in, buf[:min(left, int64(len(buf)))])
			if err != nil {
				return err
			}
			if _, err := writer.Write(buf[:n]); err != nil {
				return err
			}
			left -= int64(n)
		}
		after, err := in.Stat()
		if err != nil || fi.Size() != after.Size() || !fi.ModTime().Equal(after.ModTime()) {
			return fmt.Errorf("校验时文件已变化：%s", name)
		}
		entries[name] = miseEntry{fi.Mode().Perm(), fi.Size(), [sha256.Size]byte(h.Sum(nil))}
		if out != nil {
			return out.Close()
		}
		return nil
	})
	if err == nil && files == 0 {
		err = errors.New("空安装目录，无法接管")
	}
	return entries, total, err
}

func emptyScoopPlugin(path, name string) bool {
	if runtime.GOOS != "windows" || (name != "Codecs" && name != "Formats") {
		return false
	}
	base := os.Getenv("SCOOP")
	if base == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return false
		}
		base = filepath.Join(home, "scoop")
	}
	if !sameFilePath(filepath.Dir(path), filepath.Join(base, "apps", "7zip")) {
		return false
	}
	data := filepath.Join(base, "persist", "7zip", name)
	if miseDirectory(data, false) != nil || !miseSourceLink(filepath.Join(path, name), data) {
		return false
	}
	items, e := os.ReadDir(data)
	return e == nil && len(items) == 0
}

// The Windows aqua recipe for 7zip looks under x64 rather than in the
// installation root. Keep the entire distribution together, DLLs included.
func miseLayout(tool string) string {
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && tool == "7zip" {
		return "x64"
	}
	return ""
}

func verifyMiseTree(ctx context.Context, target, layout string, expected map[string]miseEntry) error {
	if layout != "" {
		wrapped := map[string]miseEntry{layout: {mode: os.ModeDir}}
		for name, entry := range expected {
			wrapped[layout+"/"+name] = entry
		}
		expected = wrapped
	}
	got, _, err := miseTree(ctx, target, nil, false)
	if err != nil {
		return err
	}
	if !maps.Equal(expected, got) {
		return fmt.Errorf("安装目录与原文件不一致：%s", target)
	}
	return ctx.Err()
}

func verifyMiseImport(ctx context.Context, tool, alias, source string) error {
	target, err := miseDestination(ctx, tool, alias, source)
	if err != nil {
		return err
	}
	expected, _, err := miseTree(ctx, source, nil, false)
	if err != nil {
		return err
	}
	return verifyMiseTree(ctx, target, miseLayout(tool), expected)
}

func miseSourceLink(path, source string) bool {
	fi, err := os.Lstat(path)
	if err != nil || !portableRedirect(fi) {
		return false
	}
	if link, err := os.Readlink(path); err != nil || !filepath.IsAbs(link) {
		return false
	}
	a, err := os.Stat(path)
	b, e := os.Stat(source)
	return err == nil && e == nil && os.SameFile(a, b)
}

func importMise(ctx context.Context, tool, alias, source string) (string, error) {
	target, err := miseDestination(ctx, tool, alias, source)
	if err != nil {
		return "", err
	}
	old, err := os.Lstat(target)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if old != nil && !miseSourceLink(target, source) {
		if err := verifyMiseImport(ctx, tool, alias, source); err != nil {
			return "", fmt.Errorf("mise 目标已存在，拒绝覆盖：%w", err)
		}
		return target, nil
	}
	_, size, err := miseTree(ctx, source, nil, true)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return "", err
	}
	data := filepath.Dir(filepath.Dir(parent))
	free, err := miseAvailable(data)
	if err != nil {
		return "", err
	}
	if size > free {
		return "", fmt.Errorf("mise 磁盘空间不足：需要 %d 字节，可用 %d 字节", size, free)
	}
	// Keep staging and the old link outside installs so mise cannot enumerate
	// a partial installation or treat a backup as another installed version.
	stage, err := os.MkdirTemp(data, ".toolshelf-"+tool+"-"+alias+"-")
	if err != nil {
		return "", err
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(stage)
		}
	}()
	layout := miseLayout(tool)
	if layout != "" {
		if err := os.Mkdir(filepath.Join(stage, layout), 0755); err != nil {
			return "", err
		}
	}
	dst, err := os.OpenRoot(filepath.Join(stage, layout))
	if err != nil {
		return "", err
	}
	expected, _, err := miseTree(ctx, source, dst, false)
	dst.Close()
	if err != nil {
		return "", err
	}
	if err := verifyMiseTree(ctx, stage, layout, expected); err != nil {
		return "", err
	}
	if err := miseDirectory(parent, false); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	backup := stage + ".bak"
	if old != nil {
		if !miseSourceLink(target, source) {
			return "", errors.New("mise 链接已变化，拒绝替换")
		}
		if err := miseMove(target, backup); err != nil {
			return "", fmt.Errorf("备份 mise 链接失败：%w", err)
		}
	}
	if err := miseMove(stage, target); err != nil {
		if old != nil {
			if restore := miseMove(backup, target); restore != nil {
				return "", fmt.Errorf("接管失败：%w；恢复失败：%v，备份位于 %s", err, restore, backup)
			}
		}
		return "", err
	}
	published = true
	return target, nil
}
