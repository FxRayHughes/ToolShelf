package shelf

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type appTestTransport func(*http.Request) (*http.Response, error)

func (f appTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestAppUpdateFallback(t *testing.T) {
	for _, pair := range [][2]string{{"v0.10.0", "v0.9.9"}, {"v1.0.0", "v0.99.99"}} {
		if !newer(pair[0], pair[1]) || newer(pair[1], pair[0]) || newer(pair[0], pair[0]) {
			t.Fatal(pair)
		}
	}
	if newer("v3.1.1-beta", "v1.1.1") {
		t.Fatal("prerelease")
	}
	var hosts []string
	c := &http.Client{Transport: appTestTransport(func(req *http.Request) (*http.Response, error) {
		hosts = append(hosts, req.URL.Host)
		data := "bad!"
		if req.URL.Host == "github.com" {
			data = "good"
		}
		return &http.Response{StatusCode: 200, ContentLength: 4, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}
	n := NetworkView{NetworkConfig: NetworkConfig{Mirrors: []Mirror{{"https://a.invalid/", true}, {"https://b.invalid", false}, {"https://c.invalid", true}}}}
	file := filepath.Join(t.TempDir(), "update.zip")
	r := AppRelease{Latest: "v1.2.3", Size: 4, digest: fmt.Sprintf("%x", sha256.Sum256([]byte("good"))), Asset: "update.zip"}
	_, err := idle.fetchApp(c, n, r, file)
	data, _ := os.ReadFile(file)
	if err != nil || string(data) != "good" || strings.Join(hosts, ",") != "a.invalid,c.invalid,github.com" {
		t.Fatal(err, hosts)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = (operation{ctx: ctx}).fetchApp(c, n, r, file)
	if err == nil || len(hosts) != 3 {
		t.Fatal(err, hosts)
	}
}
func TestAppUpdateProxy(t *testing.T) {
	s := isolatedNetwork(t)
	hits := make(chan string, 2)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits <- r.Host; w.WriteHeader(502) }))
	defer proxy.Close()
	if _, e := s.SaveNetwork("default", proxy.URL, ""); e != nil {
		t.Fatal(e)
	}
	n, e := readNetwork("toolshelf", true)
	if e != nil || n.Proxy != proxy.URL {
		t.Fatal(n, e)
	}
	c := appClient(n)
	defer c.CloseIdleConnections()
	for _, target := range []string{releaseEndpoint, "https://gh-proxy.com/https://github.com/example"} {
		if _, e := appRequest(context.Background(), c, target); e == nil {
			t.Fatal("unexpected success")
		}
	}
	if len(hits) != 2 || <-hits != "api.github.com:443" || <-hits != "gh-proxy.com:443" {
		t.Fatal("proxy bypass")
	}
	if _, e = s.SaveNetwork("toolshelf", "http://127.0.0.1:8888", ""); e != nil {
		t.Fatal(e)
	}
	if v, e := readNetwork("toolshelf", true); e != nil || v.Proxy != "http://127.0.0.1:8888" {
		t.Fatal(v, e)
	}
}
func TestAppUpdateLive(t *testing.T) {
	if os.Getenv("SHELF_APP_TEST") != "1" {
		t.Skip("network test")
	}
	n, e := readNetwork("toolshelf", true)
	if e != nil {
		t.Fatal(e)
	}
	c := appClient(n)
	defer c.CloseIdleConnections()
	r, e := appLatest(context.Background(), c)
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), r.Asset)
	source, e := idle.fetchApp(c, n, r, file)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(r.Latest, r.Asset, r.Size, source)
}
