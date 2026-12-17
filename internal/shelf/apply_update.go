package shelf

import (
	"archive/zip"
	"context"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// The caller has verified the release digest. Only the current installation is
// replaceable. Neither the UI nor the archive may provide a destination path.
func stageAppUpdate(ctx context.Context, archive string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return applyRelease(ctx, archive, exe, runtime.GOOS, runtime.GOARCH, commitRelease)
}

const macReleaseRoot = "ToolShelf.app/Contents/"

// Keep this allowlist in sync with build-toolshelf.py. No directory records,
// extra entries, links, alternate spellings or duplicate members are accepted.
func releaseLayout(platform string) (string, map[string]uint64) {
	const binaryLimit = 256 << 20
	switch platform {
	case "darwin":
		binary := macReleaseRoot + "MacOS/ToolShelf"
		return binary, map[string]uint64{binary: binaryLimit, macReleaseRoot + "Info.plist": 1 << 20, macReleaseRoot + "Resources/ToolShelf.icns": 8 << 20}
	case "windows":
		return "ToolShelf.exe", map[string]uint64{"ToolShelf.exe": binaryLimit}
	case "linux":
		return "ToolShelf", map[string]uint64{"ToolShelf": binaryLimit}
	default:
		return "", nil
	}
}

type releaseCommit func(target, staged, work string) (backup string, err error)

func applyRelease(ctx context.Context, archive, exe, platform, arch string, commit releaseCommit) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	binary, expected := releaseLayout(platform)
	if binary == "" || !filepath.IsAbs(exe) || filepath.Clean(exe) != exe {
		return "", errors.New("无法确定应用安装位置")
	}
	target := exe
	if platform == "darwin" {
		target = filepath.Dir(filepath.Dir(filepath.Dir(exe)))
		if filepath.Ext(target) != ".app" || filepath.Join(target, "Contents", "MacOS", "ToolShelf") != exe {
			return "", errors.New("请从已安装的 ToolShelf.app 运行更新")
		}
	}
	for p := exe; ; p = filepath.Dir(p) {
		f, e := os.Lstat(p)
		if e != nil {
			return "", e
		}
		if (p == exe && !f.Mode().IsRegular()) || (p != exe && !f.IsDir()) || f.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("应用路径包含链接或无效文件")
		}
		if p == target {
			break
		}
	}
	fi, err := os.Lstat(archive)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 300<<20 {
		return "", errors.New("更新包无效")
	}
	z, err := zip.OpenReader(archive)
	if err != nil {
		return "", err
	}
	defer z.Close()
	if len(z.File) != len(expected) {
		return "", errors.New("发行包文件数量不符")
	}
	for _, f := range z.File {
		if !f.Mode().IsRegular() || f.UncompressedSize64 == 0 || f.UncompressedSize64 > expected[f.Name] {
			return "", fmt.Errorf("发行包包含异常条目 %q", f.Name)
		}
		delete(expected, f.Name)
	}
	work, err := os.MkdirTemp(filepath.Dir(target), ".toolshelf-update-")
	if err != nil {
		return "", err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(work)
		}
	}()
	for _, f := range z.File {
		mode := os.FileMode(0644)
		if f.Name == binary {
			mode = 0755
		}
		if err := extractReleaseMember(ctx, work, f, mode); err != nil {
			return "", err
		}
	}
	file := filepath.Join(work, filepath.FromSlash(binary))
	info, err := buildinfo.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("读取更新包程序信息: %w", err)
	}
	settings := map[string]string{}
	for _, v := range info.Settings {
		settings[v.Key] = v.Value
	}
	if info.Path != "foundation" || settings["GOOS"] != platform || settings["GOARCH"] != arch {
		return "", errors.New("更新包与当前应用或系统架构不匹配")
	}
	if platform == "darwin" {
		file = filepath.Join(work, "ToolShelf.app")
	}
	// No cancellation between the first rename and commit or rollback.
	if err := ctx.Err(); err != nil {
		return "", err
	}
	backup, err := commit(target, file, work)
	keep = backup != "" // This also protects the backup if rollback itself fails.
	return backup, err
}

func extractReleaseMember(ctx context.Context, dir string, f *zip.File, mode os.FileMode) error {
	path := filepath.Join(dir, filepath.FromSlash(f.Name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	// Read through EOF for ZIP CRC validation, checking cancellation per block.
	buf := make([]byte, 64<<10)
	for err == nil {
		if err = ctx.Err(); err != nil {
			break
		}
		n, e := in.Read(buf)
		if n > 0 {
			if _, err = out.Write(buf[:n]); err != nil {
				break
			}
		}
		if e == io.EOF {
			err = out.Sync()
			break
		}
		err = e
	}
	return errors.Join(err, out.Close())
}

// Used where replacing an open image directly isn't supported. Reserve the
// backup inside the private staging directory, never overwrite an older one.
func renameRelease(target, staged, work string, rename func(string, string) error) (string, error) {
	backup := filepath.Join(work, "previous-"+filepath.Base(target))
	if err := rename(target, backup); err != nil {
		return "", err
	}
	if err := rename(staged, target); err != nil {
		if rollback := rename(backup, target); rollback != nil {
			return backup, fmt.Errorf("替换失败 (%v)，恢复失败，备份位于 %s: %w", err, backup, rollback)
		}
		return "", fmt.Errorf("替换失败，已恢复原版本: %w", err)
	}
	return backup, nil
}
