package shelf

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func isolatedBindings(t *testing.T) {
	root := t.TempDir()
	old := adoptionDir
	adoptionDir = func() (string, error) { return root, nil }
	t.Cleanup(func() { adoptionDir = old })
}
func TestAdoptionLifecycle(t *testing.T) {
	isolatedBindings(t)
	s := Service{}
	file := filepath.Join(t.TempDir(), "demo.exe")
	if e := os.WriteFile(file, []byte("unchanged"), 0700); e != nil {
		t.Fatal(e)
	}
	row := binding{Adoption: Adoption{Path: file, ID: "abc", Manager: "winget", Name: "Vendor.Demo", Mode: "native"}}
	if err := addBinding(row); err != nil {
		t.Fatal(err)
	}
	duplicate := row
	duplicate.Manager = "mise"
	duplicate.ID = "def"
	if addBinding(duplicate) == nil {
		t.Fatal("duplicate owner")
	}
	if rows, e := s.Adoptions(); e != nil || len(rows) != 1 || rows[0].Path != file {
		t.Fatal(rows, e)
	}
	if checkBoundPackage(Task{Manager: "winget", Name: row.Name, Action: "remove"}) == nil {
		t.Fatal("unprotected")
	}
	if e := s.ReleaseAdoption("abc"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.QueueAdoption("abc"); e == nil {
		t.Fatal("stale record accepted")
	}
	if _, e := idle.updateAdopted(Task{adoption: "abc"}); e == nil {
		t.Fatal("released queued task accepted")
	}
	if data, e := os.ReadFile(file); e != nil || string(data) != "unchanged" {
		t.Fatal(e)
	}
}
func TestPortableBindingUpdate(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root := t.TempDir()
	name := "rg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(t.TempDir(), name)
	src := filepath.Join(root, name)
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(target, data, 0755); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(src, append(data, byte(1)), 0755); e != nil {
		t.Fatal(e)
	}
	hash, e := portableHash(target)
	if e != nil {
		t.Fatal(e)
	}
	r := binding{Adoption: Adoption{Path: target, Manager: "mise", Name: "ripgrep", Mode: "portable"}, SHA: hash}
	fake := func(_ time.Duration, m string, args ...string) (string, error) {
		if m != "mise" {
			t.Fatal(m)
		}
		switch args[0] {
		case "registry":
			return "aqua:BurntSushi/ripgrep", nil
		case "latest":
			return "1.2.3", nil
		case "install":
			if args[1] != "ripgrep@1.2.3" {
				t.Fatal(args)
			}
			return "ok", nil
		case "where":
			return root, nil
		case "which":
			return src, nil
		}
		t.Fatal(args)
		return "", nil
	}
	if _, e = (operation{ctx: context.Background()}).applyBinding(&r, fake); e != nil || r.SHA == hash || r.Version != "1.2.3" {
		t.Fatal(r, e)
	}
	r.SHA = hash
	if _, e = idle.applyBinding(&r, fake); e == nil {
		t.Fatal("accepted externally changed target")
	}
}
func TestAdoption7zipLocal(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("SHELF_ADOPTION_TEST") != "1" {
		t.Skip("local 7-Zip installation")
	}
	isolatedBindings(t)
	s := Service{}
	path := `D:\7-Zip\7z.exe`
	plans, e := s.PreviewAdoption(path)
	if e != nil || len(plans) != 1 || plans[0].Name != "7zip.7zip" || plans[0].Manager != "winget" {
		t.Fatal(plans, e)
	}
	if rows, _ := s.Adoptions(); len(rows) != 0 {
		t.Fatal("preview mutated settings")
	}
	t.Log(plans)
	r, e := s.Adopt(path, "winget", "7zip.7zip", "native")
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.AdoptionLatest(r.ID)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("upgrade available:", v)
	if e = s.ReleaseAdoption(r.ID); e != nil {
		t.Fatal(e)
	}
}
