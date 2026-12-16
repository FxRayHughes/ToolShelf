package shelf

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDownloadPlans(t *testing.T) {
	for _, id := range []string{"npm", "pnpm"} {
		p, e := planDownload(id, "@scope/pkg", "1.0.0")
		if e != nil {
			t.Fatal(e)
		}
		if !slices.Contains(p.args, "@scope/pkg@1.0.0") || !strings.Contains(strings.Join(p.args, " "), "ignore-scripts") || slices.Contains(p.args, "install") {
			t.Fatal(p)
		}
	}
	for id := range downloadSources {
		for _, bad := range []string{"--help", "./p", "x;whoami", "https://x.co/y", "x\r\ny", "a&b", "a..b", "c:\\file"} {
			if _, err := planDownload(id, bad, ""); err == nil {
				t.Errorf("%s allowed %q", id, bad)
			}
		}
		if _, err := planDownload(id, "abc.pkg", "1|exit"); err == nil {
			t.Fatal(id)
		}
	}
	if _, err := planDownload("missing", "example", ""); err == nil {
		t.Fatal("unregistered source")
	}
}

func TestDownloadDirectory(t *testing.T) {
	root := t.TempDir()
	seen := map[string]bool{}
	p, _ := planDownload("npm", "@scope/package", "")
	for range 2 {
		out, e := performDownload(root, "npm", p, func(dir string, plan downloadPlan) (string, error) {
			if seen[dir] || filepath.Dir(dir) != filepath.Join(root, "Downloads") {
				t.Fatal(dir)
			}
			seen[dir] = true
			return "", os.WriteFile(filepath.Join(dir, "test.tgz"), []byte("package"), 0600)
		})
		if e != nil || !strings.Contains(out, root) {
			t.Fatal(out, e)
		}
	}
	if _, e := performDownload(root, "npm", p, func(string, downloadPlan) (string, error) { return "", nil }); e == nil {
		t.Fatal("empty download")
	}
}

func TestDownloadIntegration(t *testing.T) {
	if os.Getenv("SHELF_DOWNLOAD_TEST") != "1" {
		t.Skip("optional, downloads a registry package and populates cache")
	}
	t.Log((Service{}).Downloads())
	for _, id := range []string{"npm", "pnpm"} {
		t.Run(id, func(t *testing.T) {
			p, e := planDownload(id, "is-number", "7.0.0")
			if e != nil {
				t.Fatal(e)
			}
			out, e := performDownload(t.TempDir(), id, p, func(dir string, plan downloadPlan) (string, error) {
				output, err := runDownload(dir, plan)
				files, e := os.ReadDir(dir)
				if e != nil {
					t.Fatal(e)
				}
				for _, f := range files {
					if f.Name() != "is-number-7.0.0.tgz" {
						t.Fatalf("unexpected output %q", f.Name())
					}
				}
				return output, err
			})
			if e != nil {
				t.Fatal(e)
			}
			t.Log(out)
		})
	}
}
