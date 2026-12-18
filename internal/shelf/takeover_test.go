package shelf

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTakeoverVersions(t *testing.T) {
	a, b, c := t.TempDir(), t.TempDir(), t.TempDir()
	p := groupMigration("java", []Detected{{Tool: "java", Manager: "mise", Version: "21.0.0", Path: a, Active: true, Linked: true}, {Tool: "java", Manager: "local", Version: "21+35", Path: a}, {Tool: "java", Manager: "local", Version: "21.0.0", Path: b, Vendor: "Zulu"}, {Tool: "java", Manager: "local", Version: "21.0.0", Path: c, Vendor: "Oracle"}})
	aliases := map[string]bool{}
	for _, r := range p.Items {
		aliases[r.Alias] = true
		if r.Cleanup {
			t.Fatal(r)
		}
	}
	if p.Issue != "" || p.Primary != "21.0.0" || len(aliases) != 3 {
		t.Fatal(p)
	}
	p.Token = "preview"
	if validateMigration(p, takeoverRequest{"java", p.Token, []string{"winget"}}) == nil {
		t.Fatal("java cleanup allowed")
	}
	if validateMigration(p, takeoverRequest{"java", "old", nil}) == nil {
		t.Fatal("stale preview allowed")
	}
}
func TestTakeoverLocalPreview(t *testing.T) {
	if os.Getenv("TOOLSHELF_SCAN_TEST") != "1" {
		t.Skip("local read-only preview")
	}
	rows, e := scanInstalls(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	for _, tool := range []string{"java", "7zip", "zig", "ripgrep"} {
		p := groupMigration(tool, rows)
		if tool == "7zip" {
			mergeSevenZip(t.Context(), &p)
		}
		unique := map[string]bool{}
		for _, r := range p.Items {
			unique[r.Alias] = true
			if tool != "java" {
				t.Log(r.Manager, r.Name, r.Version, r.Path, r.Alias, r.Cleanup)
			}
		}
		t.Log(tool, p.Primary, len(unique), p.Issue)
	}
}
func TestTakeoverIsolated(t *testing.T) {
	if os.Getenv("TOOLSHELF_IMPORT_TEST") != "1" || runtime.GOOS != "windows" {
		t.Skip("requires mise and local 7zip")
	}
	home := resolved(t.TempDir())
	for _, key := range []string{"MISE_CONFIG_DIR", "MISE_DATA_DIR", "MISE_CACHE_DIR", "MISE_STATE_DIR", "MISE_SHIMS_DIR", "MISE_INSTALLS_DIR"} {
		t.Setenv(key, filepath.Join(home, key))
	}
	t.Setenv("MISE_INSTALLS_DIR", filepath.Join(os.Getenv("MISE_DATA_DIR"), "installs"))
	t.Setenv("MISE_GLOBAL_CONFIG_FILE", filepath.Join(home, "config.toml"))
	t.Setenv("MISE_AUTO_INSTALL", "0")
	t.Setenv("MISE_OFFLINE", "1")
	t.Setenv("MISE_YES", "1")
	op := operation{ctx: t.Context()}
	src := `D:\7-Zip`
	if _, err := os.Stat(filepath.Join(src, "7z.exe")); err != nil {
		t.Skip(err)
	}
	user, _ := os.UserHomeDir()
	old := filepath.Join(user, "scoop", "apps", "7zip", "26.02")
	if _, e := os.Stat(filepath.Join(old, "7z.exe")); e != nil {
		t.Skip(e)
	}
	for _, args := range [][]string{{"link", "7zip@local-win", src}, {"link", "7zip@26.02", old}, {"use", "-g", "--pin", "7zip@local-win"}} {
		if _, err := op.execute(time.Minute, "mise", args...); err != nil {
			t.Fatal(err)
		}
	}
	p, e := planMigration(t.Context(), "7zip")
	if e != nil || p.Issue != "" {
		t.Fatal(e, p)
	}
	if e = validateMigration(p, takeoverRequest{"7zip", p.Token, []string{"scoop", "winget"}}); e != nil {
		t.Fatal(e)
	}
	if _, err := op.executeMigration(p, nil); err != nil {
		t.Fatal(err)
	}
	cmd, e := op.execute(time.Minute, "mise", "which", "7z")
	if e != nil || !contains(home, resolved(cmd)) {
		t.Fatal(cmd, e)
	}
	out, e := op.execute(time.Minute, "mise", "exec", "--", "7z", "i")
	if e != nil || !strings.Contains(out, "7-Zip 26.06") {
		t.Fatal(e)
	}
	t.Log(cmd)
	retry, e := planMigration(t.Context(), "7zip")
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range retry.Items {
		if r.Alias != "26.02" && r.Alias != "26.06" {
			t.Fatalf("duplicate on retry: %+v", r)
		}
	}
	for _, m := range []string{"scoop", "winget"} {
		if e := op.validateRemoval(p, m, filepath.Join(os.Getenv("MISE_INSTALLS_DIR"), "7zip")); e != nil {
			t.Fatal(m, e)
		}
	}
	for _, v := range []string{"26.02", "26.06", "local-win"} {
		path, e := op.execute(time.Minute, "mise", "which", "7z", "--tool", "7zip@"+v)
		if e != nil || !contains(home, resolved(path)) {
			t.Fatal(v, path, e)
		}
	}
}

func TestTakeoverJavaIsolated(t *testing.T) {
	if os.Getenv("TOOLSHELF_JDK_TEST") != "1" {
		t.Skip("opt-in full JDK copy into isolated mise")
	}
	rows, e := miseItems(execute)
	if e != nil {
		t.Fatal(e)
	}
	home := resolved(t.TempDir())
	for _, key := range []string{"MISE_CONFIG_DIR", "MISE_DATA_DIR", "MISE_CACHE_DIR", "MISE_STATE_DIR", "MISE_SHIMS_DIR"} {
		t.Setenv(key, filepath.Join(home, key))
	}
	t.Setenv("MISE_GLOBAL_CONFIG_FILE", filepath.Join(home, "config.toml"))
	t.Setenv("MISE_INSTALLS_DIR", filepath.Join(os.Getenv("MISE_DATA_DIR"), "installs"))
	t.Setenv("MISE_AUTO_INSTALL", "0")
	t.Setenv("MISE_OFFLINE", "1")
	op := operation{ctx: t.Context()}
	var installs []Detected
	for _, r := range rows {
		if r.Name != "java" {
			continue
		}
		installs = append(installs, Detected{Tool: "java", Manager: "mise", Name: "java", Version: r.Version, Path: r.Path, Active: r.Active, Linked: true})
	}
	if len(installs) == 0 {
		t.Skip("no JDKs")
	}
	p := groupMigration("java", installs)
	if p.Issue != "" {
		t.Fatal(p.Issue)
	}
	if _, e = op.executeMigration(p, nil); e != nil {
		t.Fatal(e)
	}
	for _, r := range p.Items {
		path, e := op.execute(time.Minute, "mise", "which", "javac", "--tool", "java@"+r.Alias)
		if e != nil || !contains(home, resolved(path)) {
			t.Fatal(r.Alias, path, e)
		}
	}
	t.Log("independent JDKs:", len(installs), "default:", p.Primary)
}
