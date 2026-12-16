package shelf

import (
	"slices"
	"strings"
	"testing"
)

func TestLinuxInventories(t *testing.T) {
	for _, tc := range []struct {
		manager string
		parse   func(string) ([]Item, error)
		raw     string
		want    []Item
	}{
		{"snap", parseSnap, "Name Version Rev Tracking Publisher Notes\nhello-world 6.4 29 latest/stable canonical -\n", []Item{{Name: "hello-world", Version: "6.4", Active: true}}},
		{"flatpak", parseFlatpak, "org.demo.App\tx86_64\tstable\t3.1\taabbcc\norg.demo.App\tx86_64\tbeta\t\tdeadbeef", []Item{
			{Name: "org.demo.App/x86_64/stable", Version: "3.1", Active: true},
			{Name: "org.demo.App/x86_64/beta", Version: "deadbeef", Active: true},
		}},
		{"zypper", parseZypper, `<stream><search-result><solvable-list>
		<solvable status="installed" name="gzip" kind="package" edition="1.14-3.1"/>
		<solvable status="installed" name="gzip" kind="package" edition="1.14-3.1"/>
		<solvable status="other-version" name="gzip" kind="package" edition="1.13-3.1"/>
		</solvable-list></search-result></stream>`, []Item{{Name: "gzip", Version: "1.14-3.1", Active: true}}},
		{"apk", parseAPK, "lib-abc-2-1.2.3_git20250101-r12 x86_64 {abc} (MIT) [installed]", []Item{{Name: "lib-abc-2", Version: "1.2.3_git20250101-r12", Active: true}}},
	} {
		got, err := tc.parse(tc.raw)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v %v", tc.manager, got, err)
		}
		if !isExtra(tc.manager) {
			t.Errorf("missing %s", tc.manager)
		}
	}
	for _, parse := range []func(string) ([]Item, error){parseFlatpak, parseZypper, parseAPK, parseSnap} {
		if _, err := parse("invalid\nrow"); err == nil {
			t.Error("expected parse error")
		}
	}
}

func TestLinuxMutationScope(t *testing.T) {
	for _, tc := range []struct{ manager, name, install, update, remove string }{
		{"snap", "hello-world", "install", "refresh", "remove"},
		{"flatpak", "org.demo.App/x86_64/stable", "install --user --app --noninteractive", "update --user --app --noninteractive", "uninstall --user --app --noninteractive --no-related"},
		{"zypper", "libstdc++6", "--non-interactive install --name", "--non-interactive update", "--non-interactive remove --no-clean-deps --no-force-resolution"},
		{"apk", "libpng-dev", "add", "upgrade", "del"},
	} {
		a := extraSources[tc.manager]
		for action, want := range map[string]string{"install": tc.install, "update": tc.update, "remove": tc.remove} {
			args, err := a.args(action, tc.name)
			if err != nil || strings.Join(args, " ") != want+" "+tc.name {
				t.Errorf("%s %s: %v %v", tc.manager, action, args, err)
			}
			for _, bad := range []string{"", "--all", "*", "a b", "../test", "abc&def", "abc\n", "a[0]", "a=1"} {
				if _, err := a.args(action, bad); err == nil {
					t.Errorf("%s %s accepted %q", tc.manager, action, bad)
				}
			}
		}
		if _, err := a.args("purge", tc.name); err == nil {
			t.Errorf("%s accepted purge", tc.manager)
		}
	}
	if _, err := flatpakArgs("remove", "org.demo.App"); err == nil {
		t.Error("ambiguous Flatpak removal")
	}
}
