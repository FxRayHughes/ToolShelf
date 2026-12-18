package shelf

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedReleaseSelection(t *testing.T) {
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("good")))
	body := fmt.Sprintf(`{"tag_name":"release-2.1","assets":[{"name":"tool-x64.zip","size":4,"digest":%q},{"name":"tool-arm.zip","size":4},{"name":"other.jar","size":4}]}`, digest)
	client := &http.Client{Transport: appTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != "https://api.github.com/repos/org/repo/releases/latest" {
			t.Fatal(req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for _, pattern := range []string{"", "*.zip", "*arm*", "missing.zip", "*-x64.zip"} {
		p, err := releaseRequest("", "org/repo", pattern, "zip")
		if err != nil {
			t.Fatal(err)
		}
		a, err := p.lookup(t.Context(), client)
		if err != nil || len(p.Assets) != 2 || (a.Asset != "") != (pattern == "*-x64.zip") || (p.Warning == "") != (p.Selected != "") {
			t.Fatal(p, a, err)
		}
		if p.Selected != "" && (a.Asset != "tool-x64.zip" || a.digest != digest[7:]) {
			t.Fatal(a)
		}
	}
	for _, repo := range []string{"org/..", "//evil", "org/repo?x", "https://github.com/org/repo"} {
		if _, err := releaseRequest("", repo, "*", "jar"); err == nil {
			t.Fatal(repo)
		}
	}
}

func managedFixture(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
func managedWrite(t *testing.T, file string, data []byte) {
	t.Helper()
	if err := os.WriteFile(file, data, 0755); err != nil {
		t.Fatal(err)
	}
}
func managedCheck(t *testing.T, file string, data []byte) {
	t.Helper()
	got, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal(file, "unexpected contents", err)
	}
}
func TestManagedReleaseInstall(t *testing.T) {
	for _, mode := range []string{"jar", "zip"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			asset := filepath.Join(t.TempDir(), "asset")
			name := "tool.jar"
			old := managedFixture(t, map[string][]byte{"Main.class": []byte("old")})
			next := managedFixture(t, map[string][]byte{"Main.class": []byte("new")})
			if mode == "zip" {
				name = "tool.exe"
				self, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				old, err = os.ReadFile(self)
				if err != nil {
					t.Fatal(err)
				}
				next = append(old, '!')
				managedWrite(t, asset, managedFixture(t, map[string][]byte{"v2/" + name: next, "v2/tool.dll": []byte("new lib"), "v2/config.json": []byte("defaults"), "v2/lib/new.dll": []byte("new")}))
			} else {
				managedWrite(t, asset, next)
			}
			entry := filepath.Join(dir, name)
			managedWrite(t, entry, old)
			managedWrite(t, filepath.Join(dir, "tool.dll"), []byte("old lib"))
			managedWrite(t, filepath.Join(dir, "config.json"), []byte("mine"))
			r := binding{Adoption: Adoption{Path: entry, Mode: mode}, SHA: "wrong"}
			if _, _, err := installManaged(t.Context(), r, asset); err == nil {
				t.Fatal("accepted changed file")
			}
			managedCheck(t, entry, old)
			sum, err := managedHash(t.Context(), entry, mode)
			if err != nil {
				t.Fatal(err)
			}
			r.SHA = sum
			backup, got, err := installManaged(t.Context(), r, asset)
			if err != nil || got != fmt.Sprintf("%x", sha256.Sum256(next)) {
				t.Fatal(backup, got, err)
			}
			managedCheck(t, entry, next)
			managedCheck(t, filepath.Join(backup, name), old)
			managedCheck(t, filepath.Join(dir, "config.json"), []byte("mine"))
			if mode == "zip" {
				managedCheck(t, filepath.Join(dir, "tool.dll"), []byte("new lib"))
				managedCheck(t, filepath.Join(backup, "tool.dll"), []byte("old lib"))
				managedCheck(t, filepath.Join(dir, "lib", "new.dll"), []byte("new"))
			}
			if err = os.Link(entry, entry+".linked"); err != nil {
				t.Fatal(err)
			}
			if _, err = managedHash(t.Context(), entry, mode); err == nil {
				t.Fatal("accepted hardlink")
			}
		})
	}
}
func TestManagedReleaseTraversal(t *testing.T) {
	for _, bad := range []string{"../bad", "/bad", "drive:ads", "C:/a", "a\\bad", "a/../bad", ".ssh/id", "dir./abc", "Tool.exe", "nested/tool.exe", "link"} {
		z := &zip.Reader{File: []*zip.File{{FileHeader: zip.FileHeader{Name: "tool.exe"}}, {FileHeader: zip.FileHeader{Name: bad}}}}
		if bad == "link" {
			z.File[1].SetMode(os.ModeSymlink | 0777)
		}
		if _, err := managedEntries(z, "tool.exe"); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestManagedReleaseRollback(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, sub := range []string{"stage", "backup"} {
		if err = root.Mkdir(sub, 0700); err != nil {
			t.Fatal(err)
		}
	}
	managedWrite(t, filepath.Join(dir, "app"), []byte("old"))
	managedWrite(t, filepath.Join(dir, "stage", "app"), []byte("new"))
	managedWrite(t, filepath.Join(dir, "stage", "added"), []byte("added"))
	fi, err := root.Stat("app")
	if err != nil {
		t.Fatal(err)
	}
	changes := []managedFile{{name: "app", old: fi}, {name: "added"}, {name: "missing"}}
	if err = commitManaged(context.Background(), root, "stage", "backup", changes); err == nil {
		t.Fatal("unexpected success")
	}
	managedCheck(t, filepath.Join(dir, "app"), []byte("old"))
	if _, err = root.Stat("added"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
