package shelf

import (
	"strings"
	"testing"
)

func TestPortExtra(t *testing.T) {
	items := parsePorts("The following ports are currently installed:\n  python312 @3.12.0_0\n  python312 @3.12.2_0+optimizations (active)\n")
	if len(items) != 2 || items[0].Active || !items[1].Active || items[1].Version != "3.12.2_0+optimizations" {
		t.Fatal(items)
	}
	for action, want := range map[string]string{"install": "install", "update": "upgrade", "remove": "uninstall"} {
		args, err := portArgs(action, "python312")
		if err != nil || strings.Join(args, " ") != "-N "+want+" python312" {
			t.Fatal(args, err)
		}
	}
	for _, name := range []string{"--help", "all", "installed", "outdated", "a;ls", "../evil", "python @2"} {
		if _, err := portArgs("remove", name); err == nil {
			t.Fatal(name)
		}
	}
}
func TestMASExtra(t *testing.T) {
	items := parseMAS("  497799835   Xcode (16.0)\n123456789    测试 应用 (Pro)   (2.3)\n10101010  Example Name  1.2\n")
	if len(items) != 3 || items[0].Version != "16.0" || items[1].Name != "测试 应用 (Pro) (123456789)" || !items[2].Active {
		t.Fatal(items)
	}
	args, err := masArgs("update", items[1].Name)
	if err != nil || strings.Join(args, " ") != "upgrade 123456789" {
		t.Fatal(args, err)
	}
	args, err = masArgs("install", "497799835")
	if err != nil || strings.Join(args, " ") != "install 497799835" {
		t.Fatal(args, err)
	}
	for _, name := range []string{"-1", "0", "Xcode", "1;ls", "3 4"} {
		if _, err := masArgs("update", name); err == nil {
			t.Fatal(name)
		}
	}
	if _, err := masArgs("remove", "497799835"); err == nil {
		t.Fatal("mas remove accepted")
	}
}
