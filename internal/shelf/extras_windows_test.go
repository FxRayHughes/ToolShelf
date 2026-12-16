package shelf

import (
	"strings"
	"testing"
)

func TestChocoExtra(t *testing.T) {
	items := parseChoco("chocolatey|2.6.0\r\nchocolatey-compatibility.extension|1.0.0\r\nffmpeg|8.0.1\n3 packages installed.\n..|3\n", `C:\ProgramData\chocolatey`)
	if len(items) != 3 || !items[0].Active || items[2].Version != "8.0.1" || items[2].Path != `C:\ProgramData\chocolatey\lib\ffmpeg` {
		t.Fatal(items)
	}
	if !chocoModern.MatchString("2.6.0") || chocoModern.MatchString("1.4.2") {
		t.Fatal("version detection")
	}
	for action, want := range map[string]string{"install": "install", "update": "upgrade", "remove": "uninstall"} {
		args, err := chocoArgs(action, "ffmpeg")
		if err != nil || strings.Join(args, " ") != want+" ffmpeg -y" {
			t.Fatal(args, err)
		}
	}
	for _, name := range []string{"--help", "ALL", "bad name", "x;y", "chocolatey", "a..b"} {
		if _, err := chocoArgs("remove", name); err == nil {
			t.Fatal(name)
		}
	}
}
