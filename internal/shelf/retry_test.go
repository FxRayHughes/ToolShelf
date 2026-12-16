package shelf

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFallbackOrder(t *testing.T) {
	opts := []networkAttempt{{label: "a"}, {label: "b"}, {label: "origin"}}
	for _, tc := range []struct {
		msg      string
		download bool
		want     int
	}{{"E404", false, 3}, {"script failed: E404", false, 1}, {"checksum mismatch", true, 1}, {"timeout", true, 3}, {"permission denied", true, 1}} {
		n := 0
		_, _ = idle.attempts(opts, tc.download, func(a networkAttempt) (string, error) { n++; return "", errors.New(tc.msg) })
		if n != tc.want {
			t.Error(tc, n)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := 0
	_, err := (operation{ctx: ctx}).attempts(opts, true, func(a networkAttempt) (string, error) { n++; cancel(); return "", errors.New("timeout") })
	if n != 1 || !errors.Is(err, context.Canceled) {
		t.Fatal(n, err)
	}
}

func TestQueueStopSubprocess(t *testing.T) {
	if os.Getenv("TOOLSHELF_TEST_CHILD") == "1" {
		fmt.Println("Downloading 36%")
		time.Sleep(20 * time.Second)
		return
	}
	t.Setenv("TOOLSHELF_TEST_CHILD", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan struct{}, 1)
	q := taskQueue{perform: func(ctx context.Context, task Task, report func(int)) (string, error) {
		if task.Name == "after" {
			return "ok", nil
		}
		return (operation{ctx: ctx, report: func(v int) {
			report(v)
			if v == 36 {
				select {
				case seen <- struct{}{}:
				default:
				}
			}
		}}).runExternal(25*time.Second, exe, "-test.run=^TestQueueStopSubprocess$")
	}}
	job, _ := q.submit("npm", "download", "before", "")
	next, _ := q.submit("npm", "download", "after", "")
	select {
	case <-seen:
	case <-time.After(5 * time.Second):
		t.Fatal("child did not report progress")
	}
	if q.snapshot()[0].Progress != 36 {
		t.Fatal(q.snapshot())
	}
	if e := q.cancel(job.task.ID, "running"); e != nil {
		t.Fatal(e)
	}
	select {
	case <-next.done:
	case <-time.After(8 * time.Second):
		t.Fatal("queue did not advance")
	}
	if !errors.Is(job.err, context.Canceled) || next.output != "ok" {
		t.Fatal(q.snapshot())
	}
}

func TestRealNpmFallback(t *testing.T) {
	if os.Getenv("SHELF_FALLBACK_TEST") != "1" {
		t.Skip("requires npm and internet access")
	}
	s := isolatedNetwork(t)
	t.Setenv("npm_config_fetch_retries", "0")
	t.Setenv("npm_config_cache", t.TempDir())
	t.Setenv("NO_PROXY", "localhost,127.0.0.1")
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); http.Error(w, "not found", 404) }))
	defer server.Close()
	if _, e := s.SaveMirrors("npm", "", []Mirror{{server.URL, true}, {server.URL + "/next", true}}); e != nil {
		t.Fatal(e)
	}
	plan, e := planDownload("npm", "is-number", "7.0.0")
	if e != nil {
		t.Fatal(e)
	}
	out, e := runDownload(t.TempDir(), plan)
	if e != nil || hits.Load() < 2 || !strings.Contains(out, "registry.npmjs.org") || !strings.Contains(out, "is-number-7.0.0.tgz") {
		t.Fatal(hits.Load(), out, e)
	}
}
