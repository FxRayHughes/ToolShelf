package shelf

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
)

func resolved(path string) string {
	// Junctions created by mise and Scoop are mount points. EvalSymlinks
	// can preserve them, so ask Windows for the opened directory's final path.
	f, err := os.Open(path)
	if err != nil {
		return path
	}
	defer f.Close()
	buf := make([]uint16, 1024)
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(f.Fd()), &buf[0], uint32(len(buf)), 0)
	if err != nil || n >= uint32(len(buf)) {
		return path
	}
	p := windows.UTF16ToString(buf[:n])
	if strings.HasPrefix(p, `\\?\UNC\`) {
		return `\\` + p[8:]
	}
	return strings.TrimPrefix(p, `\\?\`)
}

// The user Scoop tree keeps a manifest per version and a current junction.
// Reading it directly also exposes old versions omitted by `scoop list`.
func scoopItems(root string) ([]Item, error) {
	apps, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	rows := []Item{}
	for _, app := range apps {
		if !app.IsDir() || app.Name() == "scoop" {
			continue
		}
		base := filepath.Join(root, app.Name())
		versions, e := os.ReadDir(base)
		if e != nil {
			return nil, e
		}
		current := resolved(filepath.Join(base, "current"))
		for _, v := range versions {
			if v.Name() == "current" || !v.IsDir() {
				continue
			}
			dir := filepath.Join(base, v.Name())
			if _, e = os.Stat(filepath.Join(dir, "manifest.json")); e != nil {
				if _, e = os.Stat(filepath.Join(dir, "scoop-manifest.json")); e != nil {
					continue
				}
			}
			path := resolved(dir)
			rows = append(rows, Item{Name: app.Name(), Version: v.Name(), Path: path, Active: strings.EqualFold(path, current), Linked: link(dir)})
		}
	}
	return rows, nil
}
