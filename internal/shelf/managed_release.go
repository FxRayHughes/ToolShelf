package shelf

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Only retain the selection rule. Every check/update obtains a fresh digest
// from GitHub, never from a mirror, the UI or a saved URL.
type ReleaseBinding struct {
	Pattern string `json:"pattern"`
}
type ReleaseAsset struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	Digest  string `json:"digest"`
	Matched bool   `json:"matched"`
}
type ReleasePlan struct {
	Path     string         `json:"path"`
	Repo     string         `json:"repo"`
	Pattern  string         `json:"pattern"`
	Mode     string         `json:"mode"`
	Version  string         `json:"version"`
	Assets   []ReleaseAsset `json:"assets"`
	Selected string         `json:"selected"`
	Warning  string         `json:"warning"`
}

var releaseRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)
var releaseDigest = regexp.MustCompile(`^sha256:[a-fA-F0-9]{64}$`)
var releaseTag = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+-]{0,127}$`)

func releaseRequest(file, repo, pattern, mode string) (ReleasePlan, error) {
	if !releaseRepo.MatchString(repo) || strings.Contains(repo, "..") || strings.HasSuffix(repo, "/.") {
		return ReleasePlan{}, errors.New("请输入 GitHub 仓库 owner/repo / Invalid repository")
	}
	if _, err := path.Match(pattern, ""); err != nil || len(pattern) > 255 || strings.ContainsAny(pattern, "/\\\x00\r\n") || (mode != "jar" && mode != "zip") {
		return ReleasePlan{}, errors.New("请输入文件名或通配符 / Invalid file pattern or mode")
	}
	return ReleasePlan{Path: file, Repo: repo, Pattern: pattern, Mode: mode, Assets: []ReleaseAsset{}}, nil
}

func (p *ReleasePlan) lookup(ctx context.Context, c *http.Client) (AppRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	res, err := appRequest(ctx, c, "https://api.github.com/repos/"+p.Repo+"/releases/latest")
	if err != nil {
		return AppRelease{}, err
	}
	defer res.Body.Close()
	var data struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []ReleaseAsset
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&data); err != nil {
		return AppRelease{}, err
	}
	if data.Draft || data.Prerelease || !releaseTag.MatchString(data.Tag) || strings.Contains(data.Tag, "..") || data.Tag == "Unknown" {
		return AppRelease{}, errors.New("无效的正式版本 / Invalid release tag")
	}
	p.Version = data.Tag
	var selected ReleaseAsset
	matches := 0
	for _, a := range data.Assets {
		if !strings.EqualFold(path.Ext(a.Name), "."+p.Mode) || strings.ContainsAny(a.Name, "/\\\x00\r\n") {
			continue
		}
		a.Matched, _ = path.Match(p.Pattern, a.Name)
		if a.Matched {
			matches++
			selected = a
		}
		p.Assets = append(p.Assets, a)
	}
	switch {
	case len(p.Assets) == 0:
		p.Warning = "此版本没有相应类型的文件 / No assets of this type"
	case p.Pattern == "":
		p.Warning = "请选择文件或输入通配符 / Select an asset or pattern"
	case matches != 1:
		p.Warning = fmt.Sprintf("需唯一匹配，当前匹配 %d 个文件 / Expected one matching asset", matches)
	case !releaseDigest.MatchString(selected.Digest) || selected.Size <= 0 || selected.Size > portableLimit:
		p.Warning = "缺少官方 SHA-256 或大小超出范围 / Invalid SHA-256 or size (max 512 MiB)"
	default:
		p.Selected = selected.Name
		return AppRelease{Latest: p.Version, Asset: p.Selected, Size: selected.Size, digest: strings.ToLower(strings.TrimPrefix(selected.Digest, "sha256:"))}, nil
	}
	return AppRelease{}, nil
}

func (Service) PreviewRelease(file, repo, pattern, mode string) (ReleasePlan, error) {
	p, err := releaseRequest(file, repo, pattern, mode)
	if err != nil {
		return p, err
	}
	if _, err = managedHash(context.Background(), file, mode); err != nil {
		return p, err
	}
	n, err := readNetwork("toolshelf", true)
	if err != nil {
		return p, err
	}
	c := appClient(n)
	defer c.CloseIdleConnections()
	_, err = p.lookup(context.Background(), c)
	return p, err
}

func releaseIndependent(file string, cmd runner) error {
	plans, err := nativePlans(file, cmd)
	if err != nil {
		return err
	}
	if len(plans) > 0 {
		return errors.New("检测到原生安装来源，请使用原管理器 / Native installation detected")
	}
	return nil
}

func (s Service) AdoptRelease(file, repo, pattern, mode string) (Adoption, error) {
	p, err := s.PreviewRelease(file, repo, pattern, mode)
	if err != nil {
		return Adoption{}, err
	}
	if p.Selected == "" {
		return Adoption{}, errors.New(p.Warning)
	}
	if err = releaseIndependent(file, execute); err != nil {
		return Adoption{}, err
	}
	sum, err := managedHash(context.Background(), file, mode)
	if err != nil {
		return Adoption{}, err
	}
	a := Adoption{ID: rand.Text(), Path: file, Manager: "toolshelf", Mode: mode, Name: repo, Version: "Unknown", Source: "https://github.com/" + repo + " · " + pattern}
	return a, addBinding(binding{Adoption: a, SHA: sum, Release: &ReleaseBinding{Pattern: pattern}})
}

func releaseLatest(r binding) (string, error) {
	return idle.managedRelease(&r, false)
}
func (op operation) applyManagedRelease(r *binding) (string, error) {
	return op.managedRelease(r, true)
}
func (op operation) managedRelease(r *binding, install bool) (string, error) {
	if r.Manager != "toolshelf" || r.Release == nil || r.Release.Pattern == "" {
		return "", errors.New("无效的接管记录 / Invalid release binding")
	}
	p, err := releaseRequest(r.Path, r.Name, r.Release.Pattern, r.Mode)
	if err != nil {
		return "", err
	}
	n, err := readNetwork("toolshelf", true)
	if err != nil {
		return "", err
	}
	c := appClient(n)
	defer c.CloseIdleConnections()
	asset, err := p.lookup(op.ctx, c)
	if err != nil {
		return "", err
	}
	if p.Selected == "" {
		return "", errors.New(p.Warning)
	}
	if p.Version == r.Version {
		return "", nil
	}
	if !install {
		return p.Version, nil
	}
	if err = releaseIndependent(r.Path, operation{ctx: op.ctx}.execute); err != nil {
		return "", err
	}
	if sum, e := managedHash(op.ctx, r.Path, r.Mode); e != nil || sum != r.SHA {
		return "", errPortableChanged
	}
	dir, err := os.MkdirTemp("", "toolshelf-release-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "asset")
	direct := "https://github.com/" + p.Repo + "/releases/download/" + url.PathEscape(p.Version) + "/" + url.PathEscape(p.Selected)
	host, err := op.fetchRelease(c, n, asset, file, direct)
	if err != nil {
		return "", err
	}
	backup, sum, err := installManaged(op.ctx, *r, file)
	if err != nil {
		return "", err
	}
	r.SHA, r.Version = sum, p.Version
	return fmt.Sprintf("%s · SHA-256 OK · %s %s\n%s\nBackup: %s", host, p.Version, p.Selected, r.Path, backup), nil
}
