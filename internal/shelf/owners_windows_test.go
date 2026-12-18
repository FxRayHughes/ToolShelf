package shelf

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestOwnerReferences(t *testing.T) {
	refs := []Item{{Name: "7zip", Version: "local-win", Path: `D:\7-Zip`, Active: true, Linked: true}, {Name: "7zip", Version: "26.02", Path: `C:\Scoop\apps\7zip\26.02`, Linked: true}}
	for _, m := range []string{"winget", "scoop"} {
		name, path, version := "7zip.7zip", refs[0].Path, "26.06"
		if m == "scoop" {
			name, path, version = "7zip", refs[1].Path, "26.02"
		}
		row := markReferences(m, Item{Name: name, Path: path, Version: version, Active: true}, refs)
		if !row.Referenced || !row.OwnerUpdate || row.Pinned != (m == "winget") {
			t.Fatal(row)
		}
		ls := func(string) ([]Item, error) { return []Item{row}, nil }
		calls := 0
		fake := func(_ time.Duration, id string, args ...string) (string, error) {
			calls++
			if id != m || !strings.Contains(strings.Join(args, " "), name) {
				t.Fatal(id, args)
			}
			return "ok", nil
		}
		if _, e := run(m, "update", name, version, ls, fake); e != nil {
			t.Fatal(e)
		}
		if _, e := run(m, "remove", name, version, ls, fake); e == nil || calls != 1 {
			t.Fatal("unsafe removal")
		}
	}
	separate := markReferences("winget", Item{Name: "7zip.7zip", Path: `D:\Other`, Active: true}, refs)
	if separate.Linked || separate.Referenced {
		t.Fatal(separate)
	}
}

func TestOwnerInventoryLive(t *testing.T) {
	if os.Getenv("SHELF_INTEGRATION") != "1" {
		t.Skip("requires Windows inventory")
	}
	for _, m := range []string{"mise", "scoop", "winget"} {
		rows, e := (Service{}).List(m)
		if e != nil {
			t.Fatal(e)
		}
		for _, r := range rows {
			if r.Name == "7zip" || r.Group == "7zip" {
				t.Logf("%s: %+v", m, r)
			}
		}
	}
}
