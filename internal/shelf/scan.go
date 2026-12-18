package shelf

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Paths identify physical installs; manager + name + version identify records.
// In particular, a mise link and its native owner are not two copies.
type Detected struct {
	Tool    string `json:"tool"`
	Manager string `json:"manager"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Path    string `json:"path"`
	File    string `json:"file"`
	Vendor  string `json:"vendor"`
	Active  bool   `json:"active"`
	Linked  bool   `json:"linked"`
	Bytes   int64  `json:"bytes"`
}

func installDir(path string) string {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) {
		return ""
	}
	path = resolved(filepath.Clean(path))
	if filepath.Dir(path) == path || strings.HasPrefix(path, `\\`) {
		return ""
	}
	home, _ := os.UserHomeDir()
	for _, base := range []string{home, os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramData"), os.Getenv("SystemRoot"), os.TempDir()} {
		if base != "" && contains(path, base) {
			return ""
		}
	}
	if f, e := os.Lstat(path); e != nil || !f.IsDir() || spaceLink(f) {
		return ""
	}
	return path
}

// Read metadata rather than running a potentially untrusted JDK.
func jdkRelease(path string) (vendor, version string) {
	f, e := os.Open(filepath.Join(path, "release"))
	if e != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(io.LimitReader(f, 256<<10))
	for s.Scan() {
		k, v, _ := strings.Cut(s.Text(), "=")
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch k {
		case "IMPLEMENTOR":
			vendor = v
		case "JAVA_RUNTIME_VERSION":
			if v != "" {
				version = v
			}
		case "JAVA_VERSION":
			if version == "" {
				version = v
			}
		}
	}
	if vendor == "" || vendor == "N/A" {
		name := strings.ToLower(filepath.Base(path))
		switch {
		case strings.HasPrefix(name, "zulu"), strings.HasPrefix(name, "azul-"):
			vendor = "Azul Systems, Inc."
		case strings.HasPrefix(name, "java-se-") && strings.HasSuffix(name, "-ri"):
			vendor = "OpenJDK RI"
		case strings.HasPrefix(name, "temurin"):
			vendor = "Eclipse Adoptium"
		default:
			vendor = ""
		}
	}
	return
}

func scanInstalls(ctx context.Context) ([]Detected, error) {
	cmd := operation{ctx: ctx}.execute
	managers := []string{}
	if hasProgram("mise") {
		managers = append(managers, "mise")
	}
	for _, m := range platformManagers() {
		if m == "scoop" || m == "winget" || m == "brew" {
			managers = append(managers, m)
		}
	}
	out := []Detected{}
	var failures []error
	nativeJava := map[string]bool{}
	for _, m := range managers {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var items []Item
		var err error
		if m == "mise" {
			items, err = miseItems(cmd)
		} else {
			items, err = platformList(m, cmd)
		}
		if err != nil {
			failures = append(failures, err)
			continue
		}
		for _, item := range items {
			path := installDir(item.Path)
			if path == "" {
				continue
			}
			d := Detected{Tool: strings.ToLower(item.Name), Manager: m, Name: item.Name, Version: item.Version, Path: path, Active: item.Active, Linked: item.Linked}
			if m == "winget" && item.Group != "" {
				d.Tool = item.Group
			}
			switch d.Tool {
			case "github:git-for-windows/git":
				d.Tool = "git"
			case "graphviz.graphviz":
				d.Tool = "graphviz"
			case "microsoft.powershell":
				d.Tool = "powershell"
			}
			if strings.HasPrefix(d.Tool, "python.python.") {
				d.Tool = "python"
			}
			if strings.HasPrefix(d.Tool, "microsoft.dotnet.sdk.") {
				d.Tool = "dotnet"
			}
			if vendor, v := jdkRelease(path); v != "" && (d.Tool == "java" || jdkFiles(path)) {
				d.Tool = "java"
				d.Vendor = vendor
				if m != "mise" {
					d.Version = v
					nativeJava[strings.ToLower(path)] = true
				}
			}
			if (m == "scoop" || m == "winget") && item.Active && item.Version != "Unknown" && platformName(m, item.Name) {
				d.File = scanEntry(d)
			}
			out = append(out, d)
		}
	}
	if runtime.GOOS == "windows" {
		for _, base := range []string{`D:\Java`, filepath.Join(os.Getenv("ProgramFiles"), "Java"), filepath.Join(os.Getenv("ProgramFiles"), "Eclipse Adoptium"), filepath.Join(os.Getenv("ProgramFiles"), "Zulu")} {
			if !filepath.IsAbs(base) {
				continue
			}
			entries, _ := os.ReadDir(base)
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				path := installDir(filepath.Join(base, entry.Name()))
				key := strings.ToLower(path)
				if path == "" || nativeJava[key] || !jdkFiles(path) {
					continue
				}
				vendor, v := jdkRelease(path)
				if v == "" {
					continue
				}
				nativeJava[key] = true
				out = append(out, Detected{Manager: "local", Tool: "java", Name: "java", Path: path, Vendor: vendor, Version: v, Active: sameFilePath(path, resolved(os.Getenv("JAVA_HOME")))})
			}
		}
	}
	sizes := map[string]int64{}
	for i, d := range out {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		key := d.Path
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if _, ok := sizes[key]; !ok {
			deadline := time.Now().Add(3 * time.Second)
			if t, ok := ctx.Deadline(); ok && t.Before(deadline) {
				deadline = t
			}
			sizes[key], _, _ = scanSpace(d.Path, 200000, deadline)
		}
		out[i].Bytes = sizes[key]
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Tool != b.Tool {
			return a.Tool < b.Tool
		}
		if a.Manager != b.Manager {
			return a.Manager < b.Manager
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Version < b.Version
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, errors.Join(failures...)
}

func validEntry(root, path string) bool {
	return checkSelected(path) == nil && contains(root, resolved(path))
}

func scanEntry(d Detected) string {
	root := d.Path
	if d.Manager == "scoop" {
		root = filepath.Join(filepath.Dir(root), "current")
		if !sameFilePath(resolved(root), d.Path) {
			return ""
		}
	}
	if d.Manager == "winget" {
		if exe := productEntry(d.Name); exe != "" {
			file := filepath.Join(root, exe)
			if validEntry(d.Path, file) {
				return file
			}
			return ""
		}
	}
	base := map[string]string{"7zip": "7z", "ripgrep": "rg", "android-cli": "android", "vscode-cli": "Code", "graphviz": "dot", "powershell": "pwsh"}[d.Tool]
	if base == "" {
		base = d.Tool
	}
	if !simple.MatchString(base) {
		return ""
	}
	for _, prefix := range []string{"", "bin", "cmd"} {
		file := filepath.Join(root, prefix, base+".exe")
		if validEntry(d.Path, file) {
			return file
		}
	}
	var match string
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		var file string
		if e.IsDir() {
			file = filepath.Join(root, e.Name(), base+".exe")
		} else if d.Tool == "godot" && strings.HasPrefix(e.Name(), "Godot_v") && strings.HasSuffix(e.Name(), "_win64.exe") {
			file = filepath.Join(root, e.Name())
		}
		if file != "" && validEntry(d.Path, file) {
			if match != "" {
				return ""
			}
			match = file
		}
	}
	return match
}

func jdkFiles(path string) bool {
	for _, name := range []string{"java", "javac"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if checkSelected(filepath.Join(path, "bin", name)) != nil {
			return false
		}
	}
	return true
}
