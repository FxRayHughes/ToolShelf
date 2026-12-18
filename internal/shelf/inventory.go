package shelf

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"errors"
	"os/exec"
)

func inventory(manager string, cmd runner) ([]Item, error) {
	if isExtra(manager) {
		return extraList(manager)
	}
	var rows []Item
	var err error
	switch manager {
	case "go":
		return goTools(cmd)
	case "mise":
		rows, err = miseItems(cmd)
	case "npm", "pnpm":
		args := []string{"list", "-g", "--depth=0", "--json"}
		if manager == "npm" {
			args = append(args, "--long")
		}
		var raw string
		raw, err = cmd(time.Minute, manager, args...)
		if err == nil {
			rows, err = nodeItems(manager, raw)
		}
	default:
		rows, err = platformList(manager, cmd)
	}
	if err != nil {
		return nil, fmt.Errorf("%s 清单读取失败：%w", manager, err)
	}
	if manager != "mise" && len(rows) > 0 {
		refs, e := miseItems(cmd)
		if e != nil && !errors.Is(e, exec.ErrNotFound) {
			return nil, fmt.Errorf("无法检查 mise 链接：%w", e)
		}
		for i, item := range rows {
			rows[i] = markReferences(manager, item, refs)
		}
	}
	if rows == nil {
		rows = []Item{}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Name != b.Name {
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
		return a.Active && !b.Active
	})
	return rows, nil
}

// Referencing an installation through mise does not transfer ownership to
// mise. Block removal, but let the original Windows installer upgrade in place
// or let Scoop add a new version while retaining its previous directory.
func markReferences(manager string, item Item, refs []Item) Item {
	if manager == "npm" && (item.Name == "npm" || item.Name == "pnpm") {
		item.Linked = true
	}
	external := item.Linked
	for _, ref := range refs {
		if !ref.Linked {
			continue
		}
		direct := contains(item.Path, ref.Path)
		if !direct && !platformReference(manager, item, ref) {
			continue
		}
		item.Linked = true
		item.Referenced = true
		item.Pinned = item.Pinned || (direct && ref.Active)
		item.OwnerUpdate = !external && item.Active && (manager == "scoop" || manager == "winget")
	}
	return item
}

func link(path string) bool {
	f, err := os.Lstat(path)
	return err == nil && f.Mode()&os.ModeSymlink != 0
}

func miseItems(cmd runner) ([]Item, error) {
	raw, err := cmd(time.Minute, "mise", "ls", "--installed", "--json")
	if err != nil {
		return nil, err
	}
	var groups map[string][]struct {
		Version string `json:"version"`
		Path    string `json:"install_path"`
		Target  string `json:"symlinked_to"`
		Active  bool   `json:"active"`
	}
	if err = json.Unmarshal([]byte(raw), &groups); err != nil {
		return nil, err
	}
	result := []Item{}
	for name, versions := range groups {
		for _, v := range versions {
			path := v.Path
			if v.Target != "" && filepath.IsAbs(v.Target) {
				path = v.Target
			}
			result = append(result, Item{Name: name, Version: v.Version, Path: resolved(path), Active: v.Active, Linked: v.Target != "" || link(v.Path)})
		}
	}
	return result, nil
}

type nodeRoot struct {
	Path         string `json:"path"`
	Dependencies map[string]struct {
		Version string `json:"version"`
		Path    string `json:"path"`
		Link    bool   `json:"link"`
	} `json:"dependencies"`
}

func nodeItems(manager, raw string) ([]Item, error) {
	var roots []nodeRoot
	if strings.HasPrefix(strings.TrimSpace(raw), "{") {
		raw = "[" + raw + "]"
	}
	if err := json.Unmarshal([]byte(raw), &roots); err != nil {
		return nil, err
	}
	result := []Item{}
	for _, root := range roots {
		for name, dep := range root.Dependencies {
			path := dep.Path
			if path == "" {
				path = filepath.Join(root.Path, "node_modules", name)
			}
			// pnpm uses ordinary symlinks into its store for registry packages.
			// Explicit local links instead carry a link: or file: specifier.
			linked := dep.Link || strings.HasPrefix(dep.Version, "link:") || strings.HasPrefix(dep.Version, "file:") || (manager == "npm" && link(path))
			result = append(result, Item{Name: name, Version: dep.Version, Path: resolved(path), Active: true, Linked: linked})
		}
	}
	return result, nil
}
