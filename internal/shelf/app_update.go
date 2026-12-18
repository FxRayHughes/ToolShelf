package shelf

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const repoPath = "FxRayHughes/ToolShelf"
const releaseEndpoint = "https://api.github.com/repos/" + repoPath + "/releases/latest"

var appVersion = "v0.6.0" // set by build-toolshelf.py for release builds
var afterUpdate func()

func OnAppUpdated(f func()) { afterUpdate = f }

type AppRelease struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Notes     string `json:"notes"`
	Size      int64  `json:"size"`
	Asset     string `json:"asset"`
	digest    string
}

var stableTag = regexp.MustCompile(`^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

func newer(tag, current string) bool {
	a, b := stableTag.FindStringSubmatch(tag), stableTag.FindStringSubmatch(current)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}
func appClient(n NetworkView) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if n.Proxy != "" {
		p, _ := url.Parse(n.Proxy)
		tr.Proxy = http.ProxyURL(p)
	}
	tr.ResponseHeaderTimeout = 20 * time.Second
	return &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 6 || req.URL.Scheme != "https" || req.URL.User != nil || via[0].URL.Host == "api.github.com" {
			return errors.New("不允许此更新重定向 / Invalid redirect")
		}
		return nil
	}}
}
func appRequest(ctx context.Context, c *http.Client, addr string) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "ToolShelf/"+appVersion)
	res, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s HTTP %d", req.URL.Host, res.StatusCode)
	}
	return res, nil
}
func appLatest(ctx context.Context, c *http.Client) (AppRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	res, e := appRequest(ctx, c, releaseEndpoint)
	if e != nil {
		return AppRelease{}, e
	}
	defer res.Body.Close()
	var r struct {
		Tag               string `json:"tag_name"`
		Body              string
		Draft, Prerelease bool
		Assets            []struct {
			Name, Digest string
			Size         int64
		}
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&r); e != nil {
		return AppRelease{}, e
	}
	if !stableTag.MatchString(r.Tag) || r.Draft || r.Prerelease {
		return AppRelease{}, errors.New("无效版本 / Invalid release")
	}
	name := "ToolShelf-" + runtime.GOOS + "-" + runtime.GOARCH + ".zip"
	for _, a := range r.Assets {
		if a.Name == name {
			b, err := hex.DecodeString(strings.TrimPrefix(a.Digest, "sha256:"))
			if !strings.HasPrefix(a.Digest, "sha256:") || err != nil || len(b) != sha256.Size || a.Size <= 0 || a.Size > 256<<20 {
				return AppRelease{}, errors.New("缺少有效的官方校验值或文件大小 / Invalid release metadata")
			}
			return AppRelease{appVersion, r.Tag, newer(r.Tag, appVersion), r.Body, a.Size, name, hex.EncodeToString(b)}, nil
		}
	}
	return AppRelease{}, fmt.Errorf("发行版缺少 / Missing %s", name)
}
func (Service) CheckAppUpdate() (AppRelease, error) {
	n, e := readNetwork("toolshelf", true)
	if e != nil {
		return AppRelease{}, e
	}
	c := appClient(n)
	defer c.CloseIdleConnections()
	return appLatest(context.Background(), c)
}
func (Service) QueueAppUpdate(tag string, install bool) (int, error) {
	if !stableTag.MatchString(tag) || install && !newer(tag, appVersion) {
		return 0, errors.New("不能安装相同或更旧的版本 / Invalid update target")
	}
	action := "download"
	if install {
		action = "update"
	}
	return (Service{}).Enqueue("toolshelf", action, "ToolShelf", tag)
}
func (op operation) updateApp(tag string, install bool) (string, error) {
	n, e := readNetwork("toolshelf", true)
	if e != nil {
		return "", e
	}
	c := appClient(n)
	defer c.CloseIdleConnections()
	r, e := appLatest(op.ctx, c)
	if e != nil {
		return "", e
	}
	if r.Latest != tag || install && !r.Available {
		return "", errors.New("请重新检查版本 / Check the release again")
	}
	base := ""
	if !install {
		home, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		base = filepath.Join(home, "Downloads")
		if e = os.MkdirAll(base, 0700); e != nil {
			return "", e
		}
	}
	dir, e := os.MkdirTemp(base, "ToolShelf-"+tag+"-")
	if e != nil {
		return "", e
	}
	defer os.Remove(dir)
	file := filepath.Join(dir, r.Asset)
	used, e := op.fetchApp(c, n, r, file)
	if e != nil {
		return "", e
	}
	if !install {
		return used + " · SHA-256 OK\n" + file, nil
	}
	defer os.Remove(file)
	backup, e := stageAppUpdate(op.ctx, file)
	if e != nil {
		return "", e
	}
	if afterUpdate != nil {
		afterUpdate()
	}
	return "Installed " + tag + " · Backup: " + backup, nil
}
func (op operation) fetchApp(c *http.Client, n NetworkView, r AppRelease, file string) (string, error) {
	direct := "https://github.com/" + repoPath + "/releases/download/" + r.Latest + "/" + r.Asset
	return op.fetchRelease(c, n, r, file, direct)
}
func (op operation) fetchRelease(c *http.Client, n NetworkView, r AppRelease, file, direct string) (string, error) {
	var addresses []string
	for _, m := range n.Mirrors {
		if m.Enabled {
			addresses = append(addresses, strings.TrimRight(m.URL, "/")+"/"+direct)
		}
	}
	addresses = append(addresses, direct)
	var failures []error
	for _, addr := range addresses {
		if e := op.ctx.Err(); e != nil {
			return "", e
		}
		if op.report != nil {
			op.report(0)
		}
		ctx, cancel := context.WithTimeout(op.ctx, 2*time.Minute)
		e := op.fetchOne(ctx, c, addr, r, file)
		cancel()
		if op.ctx.Err() != nil {
			if e == nil {
				os.Remove(file)
			}
			return "", op.ctx.Err()
		}
		u, _ := url.Parse(addr)
		if e == nil {
			return u.Host, nil
		}
		failures = append(failures, fmt.Errorf("%s: %w", u.Host, e))
	}
	return "", errors.Join(failures...)
}
func (op operation) fetchOne(ctx context.Context, c *http.Client, addr string, r AppRelease, file string) error {
	res, e := appRequest(ctx, c, addr)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.ContentLength >= 0 && res.ContentLength != r.Size {
		return errors.New("文件大小不符 / Size mismatch")
	}
	f, e := os.CreateTemp(filepath.Dir(file), "partial-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	dst := io.MultiWriter(f, hash)
	src := io.LimitReader(res.Body, r.Size+1)
	buf := make([]byte, 64<<10)
	var total int64
	for {
		count, err := src.Read(buf)
		if count > 0 {
			if _, e = dst.Write(buf[:count]); e != nil {
				return e
			}
			total += int64(count)
			if op.report != nil {
				op.report(int(99 * total / r.Size))
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if total != r.Size || hex.EncodeToString(hash.Sum(nil)) != r.digest {
		return errors.New("校验失败 / SHA-256 mismatch")
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), file)
}
