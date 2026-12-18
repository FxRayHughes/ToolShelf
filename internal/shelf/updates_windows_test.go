package shelf

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWindowsUpdatePreview(t *testing.T) {
	for _, tc := range []struct{ id, args, raw, name, current, latest string }{
		{"scoop", "status --local", `[{"Name":"a","Installed Version":"1","Latest Version":"2"},{"Name":"b","Installed Version":"1","Latest Version":"2","Info":"Held package"}]`, "a", "1", "2"},
		{"winget", "list --upgrade-available --source winget --details --output-locale en-US --disable-interactivity", "\r(1/1) 名称 [example] [Foo.Bar]\r\nVersion: < 1.0\nPublisher: X\nAvailable Upgrades:\n  winget [1.1]\n1 upgrades available.\n", "Foo.Bar", "< 1.0", "1.1"},
	} {
		got, err := checkUpdates(tc.id, func(_ time.Duration, m string, args ...string) (string, error) {
			if m != tc.id || strings.Join(args, " ") != tc.args {
				t.Fatal(m, args)
			}
			return tc.raw, nil
		})
		if err != nil || len(got) != 1 || got[tc.name] != (Update{tc.current, tc.latest}) {
			t.Fatal(got, err)
		}
	}
}
func TestWindowsUpdateStates(t *testing.T) {
	for _, tc := range []struct {
		m, raw string
		ok     bool
	}{
		{"scoop", "[]", true}, {"scoop", "null", false}, {"scoop", "[{}]", false}, {"scoop", "", false},
		{"winget", "No installed package found matching input criteria.", true}, {"winget", "0 upgrades available.", true}, {"winget", "", false}, {"winget", "Failed when opening source", false}, {"winget", "2 upgrades available.", false},
	} {
		rows, err := checkUpdates(tc.m, func(time.Duration, string, ...string) (string, error) { return tc.raw, nil })
		if (err == nil) != tc.ok || len(rows) > 0 {
			t.Fatal(tc, rows, err)
		}
	}
	for _, id := range []string{"winget", "scoop"} {
		_, err := checkUpdates(id, func(time.Duration, string, ...string) (string, error) { return "", errors.New("offline") })
		if err == nil {
			t.Fatal(id)
		}
	}
}
func TestWindowsUpdateReadOnly(t *testing.T) {
	if os.Getenv("SHELF_INTEGRATION") != "1" {
		t.Skip("requires local Windows managers")
	}
	for _, m := range []string{"scoop", "winget"} {
		t.Run(m, func(t *testing.T) {
			rows, e := (Service{}).Updates(m)
			if e != nil {
				t.Fatal(e)
			}
			t.Log(m, len(rows), rows["Git.Git"], rows["7zip"])
		})
	}
}
