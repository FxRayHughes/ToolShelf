package shelf

import (
	"strings"
	"testing"
	"time"
)

func TestUpdateTargets(t *testing.T) {
	for _, tc := range []struct{ manager, args, raw, name, target string }{
		{"mise", "outdated --global --bump --json", `{"npm:@anthropic-ai/claude-code":{"current":"2.1.347","latest":"2.1.348","bump":"2"}}`, "npm:@anthropic-ai/claude-code", "2.1.348"},
		{"npm", "outdated -g --json", `{"pkg":{"current":"1.0","wanted":"1.1","latest":"2.0"}}`, "pkg", "1.1"},
		{"pnpm", "outdated -g --json", `{"pkg":{"current":"1.0","wanted":"1.1","latest":"2.0"}}`, "pkg", "2.0"},
		{"brew", "outdated --json=v2", `{"formulae":[{"name":"foo","pinned":true,"current_version":"2"}],"casks":[{"name":"bar","current_version":"3"}]}`, "bar", "3"},
	} {
		t.Run(tc.manager, func(t *testing.T) {
			got, err := checkUpdates(tc.manager, func(_ time.Duration, m string, args ...string) (string, error) {
				if m != tc.manager || strings.Join(args, " ") != tc.args {
					t.Fatalf("unexpected command %s %v", m, args)
				}
				return tc.raw, nil
			})
			if err != nil || len(got) != 1 || got[tc.name].Latest != tc.target {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}

func TestUpdateCheckFailure(t *testing.T) {
	for _, raw := range []string{`{"error":{"code":"E404"}}`, `invalid`} {
		if _, err := checkUpdates("npm", func(time.Duration, string, ...string) (string, error) { return raw, nil }); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
