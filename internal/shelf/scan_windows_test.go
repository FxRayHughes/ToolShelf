package shelf

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScanExactIdentity(t *testing.T) {
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "7z.exe"), []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	rows := arpIndex{{display: "7-Zip 26.06 (x64)", version: "26.06", location: dir}}
	if !sameFilePath(rows.location("7zip.7zip", "26.06"), resolved(dir)) {
		t.Fatal(rows)
	}
	for _, id := range []string{"7zip.7zip.beta", "Git.Git", "GitHub.cli"} {
		if rows.location(id, "26.06") != "" {
			t.Fatal(id)
		}
	}
	if rows.location("7zip.7zip", "26.02") != "" {
		t.Fatal("wrong version")
	}
	rows[0].display = "7-Zip Extra"
	if rows.location("7zip.7zip", "26.06") != "" {
		t.Fatal("prefix match")
	}
}

func TestScanJDKIdentity(t *testing.T) {
	dir := t.TempDir()
	for _, test := range []struct{ name, release, vendor, version string }{
		{"jdk-21", "IMPLEMENTOR=\"Oracle Corporation\"\nJAVA_RUNTIME_VERSION=\"21+35-2513\"\nJAVA_VERSION=\"21\"", "Oracle Corporation", "21+35-2513"},
		{"zulu9", "IMPLEMENTOR=\"N/A\"\nJAVA_VERSION=\"9.0.7.1\"", "Azul Systems, Inc.", "9.0.7.1"},
		{"java-se-8u44-ri", "JAVA_VERSION=\"1.8.0_44\"", "OpenJDK RI", "1.8.0_44"},
	} {
		path := filepath.Join(dir, test.name)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "release"), []byte(test.release), 0600); err != nil {
			t.Fatal(err)
		}
		if vendor, v := jdkRelease(path); vendor != test.vendor || v != test.version {
			t.Fatal(test.name, vendor, v)
		}
	}
}

func TestScanLocalInventory(t *testing.T) {
	if os.Getenv("TOOLSHELF_SCAN_TEST") != "1" {
		t.Skip("opt-in read-only local inventory")
	}
	rows, err := scanInstalls(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, r := range rows {
		counts[r.Manager]++
		if r.Tool == "java" {
			counts["jdk:"+r.Vendor]++
		}
		if r.File != "" {
			if !validEntry(r.Path, r.File) {
				t.Fatal(r)
			}
			counts["files"]++
		}
		if r.Manager == "winget" || r.Manager == "scoop" {
			t.Log(r.Name, r.Version, r.File)
		}
	}
	t.Log(counts)
}
