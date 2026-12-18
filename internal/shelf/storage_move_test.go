package shelf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoragePreviewTicket(t *testing.T) {
	base := resolved(t.TempDir())
	src := filepath.Join(base, "store")
	dst := filepath.Join(base, "new store")
	if e := os.Mkdir(src, 0700); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(src, "sample")
	if e := os.WriteFile(file, []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{src, filepath.Join(src, "child"), base, "relative"} {
		if _, _, e := storagePreview(t.Context(), src, bad); e == nil {
			t.Fatal("accepted destination:", bad)
		}
	}
	p, id, e := storagePreview(t.Context(), src, dst)
	if e != nil || p.Files != 1 || p.Bytes != 3 {
		t.Fatal(p, e)
	}
	r := storageRequest{"mise", "data", p, id, time.Now().Add(time.Minute)}
	tickets.Lock()
	tickets.pending[p.Token] = r
	tickets.Unlock()
	s := Service{}
	if _, e = s.QueueStorage("mise", "data", dst+"changed", p.Token); e == nil {
		t.Fatal("changed destination accepted")
	}
	if _, e = s.QueueStorage("mise", "data", dst, p.Token); e == nil {
		t.Fatal("replayed ticket")
	}
	if _, e = s.Enqueue("mise", "relocate", "data", ""); e == nil {
		t.Fatal("generic queue bypass")
	}
	if e = os.WriteFile(file, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = idle.relocateVerified(r, src); e == nil {
		t.Fatal("stale plan accepted")
	}
	r.preview, r.identity, e = storagePreview(t.Context(), src, dst)
	if e != nil {
		t.Fatal(e)
	}
	result, e := idle.relocateVerified(r, src)
	if e != nil || !strings.Contains(result, "Backup:") {
		t.Fatal(result, e)
	}
	bytes, e := os.ReadFile(file)
	if e != nil || string(bytes) != "changed" || !sameFilePath(resolved(src), dst) {
		t.Fatal(string(bytes), e)
	}
}

func TestStorageMiseReadOnly(t *testing.T) {
	if os.Getenv("TOOLSHELF_PREVIEW_TEST") != "1" {
		t.Skip("opt-in read-only mise preview")
	}
	s := Service{}
	locations, err := s.StorageLocations("mise")
	if err != nil {
		t.Fatal(err)
	}
	for _, loc := range locations {
		if loc.Issue != "" {
			t.Fatal(loc.Issue)
		}
		p, err := s.PreviewStorage("mise", loc.Key, filepath.Join(resolved(t.TempDir()), "preview"))
		if err != nil {
			t.Fatal(loc.Key, err)
		}
		t.Log(loc.Key, p.Source, p.Files, p.Bytes)
		if _, err := os.Stat(p.Destination); !os.IsNotExist(err) {
			t.Fatal("unexpected write during preview")
		}
	}
}
