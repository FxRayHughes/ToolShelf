package shelf

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

type relocationEntry struct {
	name string
	info os.FileInfo
	link string
	sum  [sha256.Size]byte
}

type relocationPlan struct {
	entries []relocationEntry
	bytes   int64
	files   int
	empty   os.FileInfo
}

var errRelocationPath = errors.New("请使用独立的本机绝对目录，不能是根目录、系统目录、链接或嵌套路径")

func relocationPath(path string) (string, error) {
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) || filepath.Dir(path) == path || filepath.Clean(path) != path || relocationProtected(path) {
		return "", errRelocationPath
	}
	// Resolve short names on Windows; reject redirects even for a missing leaf.
	for p := path; ; p = filepath.Dir(p) {
		fi, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) && p != filepath.Dir(p) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !fi.IsDir() || portableRedirect(fi) {
			return "", errRelocationPath
		}
		for parent := filepath.Dir(p); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			f, e := os.Lstat(parent)
			if e != nil {
				return "", e
			}
			if portableRedirect(f) {
				return "", errRelocationPath
			}
		}
		tail, _ := filepath.Rel(p, path)
		physical := filepath.Join(resolved(p), tail)
		if relocationProtected(physical) {
			return "", errRelocationPath
		}
		return physical, nil
	}
}

func relocationPaths(src, dst string) (os.FileInfo, error) {
	a, err := relocationPath(src)
	if err != nil {
		return nil, err
	}
	b, err := relocationPath(dst)
	if err != nil {
		return nil, err
	}
	if contains(a, b) || contains(b, a) || contains(src, dst) || contains(dst, src) {
		return nil, errRelocationPath
	}
	if _, err = os.Lstat(src); err != nil {
		return nil, err
	}
	fi, err := os.Lstat(dst)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dst)
	if err != nil {
		return nil, err
	}
	if len(entries) > 0 {
		return nil, errors.New("目标目录必须为空或不存在")
	}
	// Windows FileInfo loads its file ID lazily by path. Pin it before a
	// directory can be renamed or replaced. The scan below does this too.
	if !os.SameFile(fi, fi) {
		return nil, errRelocationPath
	}
	return fi, nil
}

func inspectRelocation(ctx context.Context, src, dst string) (int64, int, error) {
	p, err := planRelocation(ctx, src, dst)
	return p.bytes, p.files, err
}

func planRelocation(ctx context.Context, src, dst string) (relocationPlan, error) {
	src, dst = filepath.FromSlash(src), filepath.FromSlash(dst)
	var p relocationPlan
	if err := ctx.Err(); err != nil {
		return p, err
	}
	empty, err := relocationPaths(src, dst)
	if err != nil {
		return p, err
	}
	p.empty = empty
	err = walkRelocation(ctx, src, func(e relocationEntry) error {
		if e.info.Mode().IsRegular() && e.link == "" {
			f, err := e.open(filepath.Join(src, e.name))
			if err != nil {
				return err
			}
			f.Close()
			p.bytes += e.info.Size()
			p.files++
		}
		p.entries = append(p.entries, e)
		return nil
	})
	return p, err
}

func walkRelocation(ctx context.Context, root string, visit func(relocationEntry) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		fi, err := os.Lstat(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		e := relocationEntry{name: name, info: fi}
		switch {
		case portableRedirect(fi):
			if d.IsDir() || name == "." {
				return errRelocationPath
			}
			e.link, err = os.Readlink(path)
			if err != nil {
				return err
			}
		case !fi.IsDir() && !fi.Mode().IsRegular():
			return fmt.Errorf("无法迁移特殊文件：%s", path)
		case d.IsDir() != fi.IsDir() || !os.SameFile(fi, fi):
			return fmt.Errorf("目录已变化：%s", path)
		}
		return visit(e)
	})
}

func (e relocationEntry) open(path string) (*os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil || !os.SameFile(fi, e.info) || !fi.Mode().IsRegular() || !relocationSingle(f, fi) {
		f.Close()
		return nil, fmt.Errorf("文件已变化或存在硬链接，不能安全迁移：%s", path)
	}
	return f, nil
}

func (e relocationEntry) target(src, dst string) string {
	target := e.link
	if !filepath.IsAbs(target) {
		target = filepath.Join(src, filepath.Dir(e.name), target)
	}
	if contains(src, target) {
		if !filepath.IsAbs(e.link) {
			return e.link
		}
		rel, _ := filepath.Rel(src, target)
		return filepath.Join(dst, rel)
	}
	return target
}

func (e relocationEntry) stream(ctx context.Context, root string, out io.Writer, buf []byte) ([32]byte, error) {
	var sum [32]byte
	f, err := e.open(filepath.Join(root, e.name))
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	w := io.MultiWriter(out, h)
	for left := e.info.Size(); left > 0; {
		if err = ctx.Err(); err != nil {
			return sum, err
		}
		n, err := io.ReadFull(f, buf[:min(int64(len(buf)), left)])
		if err != nil {
			return sum, err
		}
		if _, err = w.Write(buf[:n]); err != nil {
			return sum, err
		}
		left -= int64(n)
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func (p *relocationPlan) copy(ctx context.Context, src, dst, stage string, buf []byte, report func(int)) error {
	for i := range p.entries {
		e := &p.entries[i]
		if err := ctx.Err(); err != nil {
			return err
		}
		path := filepath.Join(stage, e.name)
		switch {
		case e.link != "":
			if err := relocationLink(e.target(src, dst), path, relocationDirectoryLink(e.info)); err != nil {
				return err
			}
		case e.info.IsDir():
			if i != 0 {
				if err := os.Mkdir(path, 0700); err != nil {
					return err
				}
			}
		default:
			out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			e.sum, err = e.stream(ctx, src, out, buf)
			if err == nil {
				err = out.Chmod(e.info.Mode().Perm())
			}
			if closeErr := out.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return err
			}
			if err = os.Chtimes(path, e.info.ModTime(), e.info.ModTime()); err != nil {
				return err
			}
		}
		report(5 + 60*(i+1)/len(p.entries))
	}
	return nil
}

// Re-enumerate both trees: missing, added and replaced entries must all fail,
// even if someone preserves the file length and timestamp while editing it.
func (p *relocationPlan) verify(ctx context.Context, root, src, dst string, copied bool, buf []byte) error {
	i := 0
	err := walkRelocation(ctx, root, func(actual relocationEntry) error {
		changed := fmt.Errorf("迁移校验失败，文件已变化：%s", filepath.Join(root, actual.name))
		if i >= len(p.entries) {
			return changed
		}
		want := p.entries[i]
		i++
		if actual.name != want.name || actual.info.IsDir() != want.info.IsDir() {
			return changed
		}
		if want.link != "" {
			link := want.link
			if copied {
				link = want.target(src, dst)
			}
			if actual.link != link || relocationDirectoryLink(actual.info) != relocationDirectoryLink(want.info) {
				return changed
			}
			return nil
		}
		if actual.link != "" {
			return changed
		}
		if !copied && (!os.SameFile(want.info, actual.info) || want.info.Mode() != actual.info.Mode() || !want.info.ModTime().Equal(actual.info.ModTime())) {
			return changed
		}
		if !want.info.IsDir() {
			if actual.info.Size() != want.info.Size() {
				return changed
			}
			if buf != nil {
				sum, err := actual.stream(ctx, root, io.Discard, buf)
				if err != nil {
					return err
				}
				if sum != want.sum {
					return changed
				}
			}
		}
		return nil
	})
	if err == nil && i != len(p.entries) {
		return errors.New("迁移校验失败，目录内容已变化")
	}
	return err
}

func relocateStorage(ctx context.Context, src, dst string, report func(int)) (backup string, err error) {
	src = filepath.FromSlash(src)
	dst = filepath.FromSlash(dst)
	last := -1
	progress := func(n int) {
		if n > last && report != nil {
			last = n
			report(n)
		}
	}
	progress(0)
	p, err := planRelocation(ctx, src, dst)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(dst)
	var missing []string
	for dir := parent; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, e := os.Lstat(dir); !errors.Is(e, os.ErrNotExist) {
			break
		}
		missing = append(missing, dir)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		dir := missing[i]
		if err = relocationMkdir(dir); err != nil {
			return "", err
		}
		defer func() {
			if err != nil {
				os.Remove(dir)
			}
		}()
	}
	stage := filepath.Join(parent, ".toolshelf-move-"+rand.Text())
	if err = relocationMkdir(stage); err != nil {
		return "", err
	}
	stageInfo, err := os.Lstat(stage)
	if err != nil || !os.SameFile(stageInfo, stageInfo) || !stageInfo.IsDir() {
		return "", errRelocationPath
	}
	owned := func(path string) bool { fi, e := os.Lstat(path); return e == nil && os.SameFile(stageInfo, fi) }
	defer func() {
		if stage != "" && owned(stage) {
			err = errors.Join(err, os.RemoveAll(stage))
		}
	}()
	buf := make([]byte, 256<<10)
	if err = p.copy(ctx, src, dst, stage, buf, progress); err != nil {
		return "", err
	}
	if err = p.verify(ctx, stage, src, dst, true, buf); err != nil {
		return "", err
	}
	progress(80)
	if err = p.verify(ctx, src, src, dst, false, buf); err != nil {
		return "", err
	}
	for i := len(p.entries) - 1; i >= 0; i-- {
		e := p.entries[i]
		if e.info.IsDir() {
			if err = os.Chmod(filepath.Join(stage, e.name), e.info.Mode().Perm()); err != nil {
				return "", err
			}
		}
	}
	empty, err := relocationPaths(src, dst)
	if err != nil {
		return "", err
	}
	if (empty == nil) != (p.empty == nil) || empty != nil && !os.SameFile(empty, p.empty) {
		return "", errors.New("目标目录已变化")
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if !owned(stage) {
		return "", errRelocationPath
	}
	if empty != nil {
		saved := filepath.Join(parent, ".toolshelf-empty-"+rand.Text())
		if err = os.Rename(dst, saved); err != nil {
			return "", err
		}
		defer func() {
			if err != nil {
				err = errors.Join(err, os.Rename(saved, dst))
			} else {
				os.Remove(saved)
			}
		}()
		if items, e := os.ReadDir(saved); e != nil || len(items) != 0 {
			return "", errors.New("目标目录已变化")
		}
	}
	if err = os.Rename(stage, dst); err != nil {
		return "", err
	}
	staged := stage
	stage = ""
	defer func() {
		if err != nil && owned(dst) {
			if e := os.Rename(dst, staged); e != nil {
				err = errors.Join(err, e)
			} else {
				stage = staged
			}
		}
	}()
	backup = src + ".toolshelf-backup-" + rand.Text()
	if err = os.Rename(src, backup); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			if e := os.Rename(backup, src); e != nil {
				err = errors.Join(err, fmt.Errorf("无法恢复原目录，备份保留在 %s：%w", backup, e))
			} else {
				backup = ""
			}
		}
	}()
	progress(95)
	if err = p.verify(ctx, backup, src, dst, false, nil); err != nil {
		return backup, err
	}
	if err = ctx.Err(); err != nil {
		return backup, err
	}
	if !owned(dst) {
		return backup, errRelocationPath
	}
	if err = relocationLink(dst, src, true); err != nil {
		return backup, err
	}
	progress(100)
	return backup, nil
}
