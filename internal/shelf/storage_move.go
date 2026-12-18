package shelf

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Only the destination comes from the user. A short-lived, single-use ticket
// binds the preview to a particular physical directory, not just its name.
type StoragePreview struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Bytes       int64  `json:"bytes"`
	Files       int    `json:"files"`
	Token       string `json:"token"`
}
type storageRequest struct {
	manager, key string
	preview      StoragePreview
	identity     os.FileInfo
	expires      time.Time
}

var folderPicker func() (string, error)

func SetStoragePicker(p func() (string, error)) { folderPicker = p }
func (Service) PickStorageFolder() (string, error) {
	if folderPicker == nil {
		return "", errors.New("文件夹选择器不可用 / Folder picker unavailable")
	}
	return folderPicker()
}

var tickets = struct {
	sync.Mutex
	pending map[string]storageRequest
}{pending: map[string]storageRequest{}}

func storageSource(manager, key string) (string, error) {
	if key == "" || len(key) > 120 || !simple.MatchString(manager) {
		return "", errors.New("无效来源 / Invalid source")
	}
	locations, e := (Service{}).StorageLocations(manager)
	if e != nil {
		return "", e
	}
	for _, loc := range locations {
		if loc.Key != key {
			continue
		}
		if loc.Issue != "" {
			return "", errors.New(loc.Issue)
		}
		if !filepath.IsAbs(loc.Path) || !sameFilePath(loc.Path, resolved(loc.Logical)) || miseUnsafeDir(loc.Path) {
			break
		}
		return loc.Path, nil
	}
	return "", errors.New("找不到可迁移的数据目录 / No movable directory")
}
func storagePreview(ctx context.Context, source, destination string) (StoragePreview, os.FileInfo, error) {
	var p StoragePreview
	destination = strings.TrimSpace(destination)
	if !filepath.IsAbs(destination) || filepath.Clean(destination) != destination || strings.ContainsAny(destination, "\r\n\x00") || miseUnsafeDir(destination) || sameFilePath(source, destination) || contains(source, destination) || contains(destination, source) {
		return p, nil, errors.New("目标须为独立的本地空目录 / Choose a separate empty local folder")
	}
	exe, err := os.Executable()
	if err != nil {
		return p, nil, err
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return p, nil, err
	}
	for _, keep := range []string{resolved(exe), resolved(filepath.Join(cfg, "ToolShelf"))} {
		if contains(source, keep) || contains(destination, keep) {
			return p, nil, errors.New("不能迁移 ToolShelf 自身或配置 / Protected ToolShelf directory")
		}
	}
	identity, err := os.Lstat(source)
	if err != nil {
		return p, nil, err
	}
	if !identity.IsDir() || spaceLink(identity) {
		return p, nil, errors.New("存储目录已变化 / Source changed")
	}
	bytes, files, e := inspectRelocation(ctx, source, destination)
	if e != nil {
		return p, nil, e
	}
	return StoragePreview{source, destination, bytes, files, rand.Text()}, identity, nil
}
func (Service) PreviewStorage(manager, key, destination string) (StoragePreview, error) {
	source, e := storageSource(manager, key)
	if e != nil {
		return StoragePreview{}, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	p, identity, e := storagePreview(ctx, source, destination)
	if e != nil {
		return StoragePreview{}, e
	}
	tickets.Lock()
	defer tickets.Unlock()
	for k, r := range tickets.pending {
		if time.Now().After(r.expires) || r.manager == manager && r.key == key {
			delete(tickets.pending, k)
		}
	}
	tickets.pending[p.Token] = storageRequest{manager, key, p, identity, time.Now().Add(15 * time.Minute)}
	return p, nil
}
func (Service) QueueStorage(manager, key, destination, token string) (int, error) {
	tickets.Lock()
	r, ok := tickets.pending[token]
	delete(tickets.pending, token)
	tickets.Unlock()
	if !ok || time.Now().After(r.expires) || manager != r.manager || key != r.key || !sameFilePath(strings.TrimSpace(destination), r.preview.Destination) {
		return 0, errors.New("请重新预览 / Preview expired")
	}
	j, e := jobs.submitRequest(manager, "relocate", key, "", nil, "", nil, &r)
	if e != nil {
		return 0, e
	}
	return j.task.ID, nil
}
func (op operation) moveStorage(r storageRequest) (string, error) {
	if !migrationGuard.TryLock() {
		return "", errors.New("已有迁移任务 / Migration in progress")
	}
	defer migrationGuard.Unlock()
	source, e := storageSource(r.manager, r.key)
	if e != nil {
		return "", e
	}
	return op.relocateVerified(r, source)
}
func (op operation) relocateVerified(r storageRequest, source string) (string, error) {
	p := r.preview
	if !sameFilePath(source, p.Source) {
		return "", errors.New("源目录已改变 / Source changed")
	}
	next, identity, e := storagePreview(op.ctx, source, p.Destination)
	if e != nil {
		return "", e
	}
	if !os.SameFile(identity, r.identity) || p.Files != next.Files || p.Bytes != next.Bytes {
		return "", errors.New("预览后目录内容发生变化，请重新扫描 / Storage changed; preview again")
	}
	backup, e := relocateStorage(op.ctx, source, p.Destination, op.report)
	if e != nil {
		return "", e
	}
	return fmt.Sprintf("%s → %s\n备份 / Backup: %s\n请重新启动相关终端 / Restart related terminals", source, p.Destination, backup), nil
}
