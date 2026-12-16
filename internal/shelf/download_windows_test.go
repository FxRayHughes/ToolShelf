package shelf

import (
	"os"
	"slices"
	"testing"
)

func TestDownloadWindows(t *testing.T) {
	p, err := planDownload("winget", "7zip.7zip", "25.01")
	if err != nil || !slices.Equal(p.args, []string{"download", "--id", "7zip.7zip", "--exact", "--source", "winget", "--download-directory", ".", "--skip-dependencies", "--disable-interactivity", "--version", "25.01"}) {
		t.Fatal(p, err)
	}
	if _, e := planDownload("scoop", "main/package.json", ""); e == nil {
		t.Fatal("manifest bypass")
	}
	if os.Getenv("SHELF_DOWNLOAD_WINDOWS_TEST") != "1" {
		return
	}
	for _, id := range []string{"winget", "scoop"} {
		t.Run(id, func(t *testing.T) {
			name := map[string]string{"winget": "7zip.7zip", "scoop": "7zip"}[id]
			plan, e := planDownload(id, name, "")
			if e != nil {
				t.Fatal(e)
			}
			msg, e := performDownload(t.TempDir(), id, plan, runDownload)
			if e != nil {
				t.Fatal(e)
			}
			t.Log(msg)
		})
	}
}
