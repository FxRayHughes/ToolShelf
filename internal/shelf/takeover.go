package shelf

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var migrationGuard sync.Mutex
var takeoverCommands = map[string]string{"7zip": "7z", "java": "java", "zig": "zig", "ripgrep": "rg"}

type TargetInstall struct {
	Detected
	Alias   string `json:"alias"`
	Cleanup bool   `json:"cleanup"`
	Reason  string `json:"reason"`
}
type TakeoverPlan struct {
	Tool    string          `json:"tool"`
	Token   string          `json:"token"`
	Items   []TargetInstall `json:"items"`
	Primary string          `json:"primary"`
	Issue   string          `json:"issue"`
}
type takeoverRequest struct {
	Tool, Token string
	Cleanup     []string
}

func (Service) ScanInstalls() ([]Detected, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return scanInstalls(ctx)
}
func (Service) PlanTakeover(tool string) (TakeoverPlan, error) {
	return planMigration(context.Background(), tool)
}
func planMigration(ctx context.Context, tool string) (TakeoverPlan, error) {
	if takeoverCommands[tool] == "" || !hasProgram("mise") {
		return TakeoverPlan{}, errors.New("此工具尚不支持迁移或未安装 mise / Unsupported tool or missing mise")
	}
	rows, e := scanInstalls(ctx)
	if e != nil {
		return TakeoverPlan{}, e
	}
	p := groupMigration(tool, rows)
	// Re-running after a partial migration must reuse existing verified copies.
	// The original ID can differ from the release string (notably JDK builds).
	for i, r := range p.Items {
		if r.Manager == "mise" || r.Alias == "" {
			continue
		}
		for _, existing := range p.Items {
			if existing.Manager != "mise" || existing.Linked || existing.Bytes != r.Bytes || existing.Alias == "" {
				continue
			}
			if tool == "java" {
				_, old := jdkRelease(existing.Path)
				_, ver := jdkRelease(r.Path)
				if old == "" || ver != old {
					continue
				}
			}
			if verifyMiseImport(ctx, tool, existing.Alias, r.Path) == nil {
				if p.Primary == r.Alias {
					p.Primary = existing.Alias
				}
				p.Items[i].Alias = existing.Alias
				p.Items[i].Reason = "已验证副本 / Verified existing copy"
				break
			}
		}
	}
	if tool == "7zip" {
		mergeSevenZip(ctx, &p)
	}
	if err := ctx.Err(); err != nil {
		return p, err
	}
	bindings, e := readBindings()
	if e != nil {
		return p, e
	}
	for _, b := range bindings {
		for _, item := range p.Items {
			if contains(item.Path, resolved(b.Path)) || b.Manager == item.Manager && strings.EqualFold(item.Name, b.Name) {
				p.Issue = "请先解除原文件接管 / Release existing binding: " + b.Path
			}
		}
	}
	if p.Issue == "" {
		raw, _ := json.Marshal(p)
		p.Token = fmt.Sprintf("%x", sha256.Sum256(raw))
	}
	return p, nil
}
func groupMigration(tool string, rows []Detected) TakeoverPlan {
	p := TakeoverPlan{Tool: tool, Items: []TargetInstall{}}
	for _, r := range rows {
		if r.Tool == tool {
			p.Items = append(p.Items, TargetInstall{Detected: r})
		}
	}
	// Keep existing version IDs, then allocate one slot per physical tree. Never
	// collapse JDKs by major version, vendor or an imprecise display string.
	sort.SliceStable(p.Items, func(i, j int) bool {
		rank := func(d TargetInstall) int {
			if d.Manager == "mise" && d.Active {
				return 0
			}
			if d.Manager == "mise" {
				return 1
			}
			if d.Manager == "winget" {
				return 2
			}
			if d.Active {
				return 3
			}
			return 4
		}
		return rank(p.Items[i]) < rank(p.Items[j])
	})
	byPath := map[string]string{}
	used := map[string]bool{}
	best := 100
	outside := false
	for i := range p.Items {
		r := &p.Items[i]
		key := r.Path
		if !filepath.IsAbs(r.Path) || r.Version == "" || r.Version == "Unknown" {
			p.Issue = "无法确定全部安装 / Incomplete installation: " + r.Name
			continue
		}
		alias := r.Version
		if r.Manager == "mise" && r.Linked && alias == "local-win" {
			for _, o := range p.Items {
				if o.Manager == "winget" && sameFilePath(o.Path, r.Path) {
					alias = o.Version
					break
				}
			}
		}
		if r.Manager != "mise" && byPath[key] != "" {
			alias = byPath[key]
		} else {
			if !miseComponent.MatchString(alias) || strings.Contains(alias, "..") || !filepath.IsLocal(alias) {
				p.Issue = "无法安全命名版本 / Invalid version: " + alias
				continue
			}
			if used[strings.ToLower(alias)] {
				if r.Manager == "mise" {
					p.Issue = "版本 ID 冲突 / Conflicting mise ID"
					continue
				}
				digest := sha256.Sum256([]byte(key))
				alias = fmt.Sprintf("%s-%s-%x", alias, r.Manager, digest[:5])
				if used[strings.ToLower(alias)] {
					p.Issue = "版本冲突 / Version conflict"
					continue
				}
			}
			used[strings.ToLower(alias)] = true
			byPath[key] = alias
		}
		r.Alias = alias
		if r.Manager != "mise" || r.Linked {
			outside = true
		}
		if r.Manager == "mise" && !r.Linked {
			r.Reason = "已在 mise 中，原样保留 / Already independent"
		}
		if tool == "java" {
			r.Reason = "保留版本和原目录 / Preserve JDK and original"
		}
		if tool != "java" && approvedOwner(tool, r.Manager, r.Name) {
			r.Cleanup = true
		}
		rank := 10
		if r.Active {
			rank = 4
			if r.Manager == "mise" {
				rank = 0
			} else if r.Manager == "winget" {
				rank = 1
			} else if r.Manager == "scoop" {
				rank = 2
			}
		}
		if rank < best {
			best = rank
			p.Primary = alias
		}
	}
	if !outside || p.Primary == "" {
		p.Issue = "没有可迁移的外部版本 / No external installations"
	}
	return p
}
func approvedOwner(tool, m, name string) bool {
	if m == "scoop" {
		return name == tool && (tool == "7zip" || tool == "zig" || tool == "ripgrep")
	}
	return m == "winget" && name != "" && strings.EqualFold(name, map[string]string{"7zip": "7zip.7zip", "zig": "zig.zig", "ripgrep": "BurntSushi.ripgrep.MSVC"}[tool])
}

// A native 7-Zip installer and Scoop ship the same payload with different
// uninstall/manifest files. Never discard a differing executable or user file.
func sevenZipEqual(ctx context.Context, a, b string) bool {
	left, _, e := miseTree(ctx, a, nil, false)
	if e != nil {
		return false
	}
	right, _, e := miseTree(ctx, b, nil, false)
	if e != nil {
		return false
	}
	for _, f := range []string{"Uninstall.exe", "install-context.reg", "uninstall-context.reg", "scoop-manifest.json", "scoop-install.json"} {
		delete(left, f)
		delete(right, f)
	}
	return left["7z.exe"].size > 0 && left["7z.dll"].size > 0 && maps.Equal(left, right)
}
func mergeSevenZip(ctx context.Context, p *TakeoverPlan) {
	for i, r := range p.Items {
		if (r.Manager != "scoop" && r.Manager != "winget") || r.Alias == r.Version {
			continue
		}
		for _, other := range p.Items[:i] {
			if other.Alias != r.Version {
				continue
			}
			path := other.Path
			if other.Manager == "mise" && !other.Linked {
				path = filepath.Join(path, miseLayout("7zip"))
			}
			if sevenZipEqual(ctx, path, r.Path) {
				if p.Primary == r.Alias {
					p.Primary = other.Alias
				}
				p.Items[i].Alias = other.Alias
				p.Items[i].Reason = "程序内容一致，共用副本 / Identical payload"
				break
			}
		}
	}
}
func validateMigration(p TakeoverPlan, req takeoverRequest) error {
	if req.Tool != p.Tool || p.Issue != "" || req.Token == "" || p.Token != req.Token {
		return errors.New("安装已改变，请重新预览 / Preview expired")
	}
	seen := map[string]bool{}
	for _, m := range req.Cleanup {
		if seen[m] || p.Tool == "java" || m != "scoop" && m != "winget" {
			return errors.New("非法清退选项 / Invalid removal choice")
		}
		seen[m] = true
		active := 0
		for _, r := range p.Items {
			if r.Manager != m {
				continue
			}
			if !r.Cleanup || !approvedOwner(p.Tool, m, r.Name) || r.Linked {
				return errors.New("不能清退此来源 / Unverified source")
			}
			if r.Active {
				active++
			}
		}
		if active != 1 {
			return errors.New("缺少唯一的当前安装 / Ambiguous installation")
		}
	}
	return nil
}
func (Service) QueueTakeover(tool, token string, cleanup []string) (int, error) {
	if len(token) != 64 || takeoverCommands[tool] == "" || len(cleanup) > 2 {
		return 0, errors.New("请先预览 / Preview required")
	}
	req := &takeoverRequest{tool, token, cleanup}
	j, e := jobs.submitManaged("mise", "takeover", tool, "", nil, "", req)
	if e != nil {
		return 0, e
	}
	return j.task.ID, nil
}
func (op operation) takeOver(req takeoverRequest) (string, error) {
	if !migrationGuard.TryLock() {
		return "", errors.New("迁移中 / Migration in progress")
	}
	defer migrationGuard.Unlock()
	p, e := planMigration(op.ctx, req.Tool)
	if e != nil {
		return "", e
	}
	if e = validateMigration(p, req); e != nil {
		return "", e
	}
	return op.executeMigration(p, req.Cleanup)
}

func (op operation) executeMigration(p TakeoverPlan, cleanup []string) (string, error) {
	root, e := miseInstalls(op.ctx)
	if e != nil {
		return "", e
	}
	target := filepath.Join(root, p.Tool)
	progress := func(i int) {
		if op.report != nil {
			op.report(i)
		}
	}
	check := operation{ctx: op.ctx}
	seen := map[string]bool{}
	for i, r := range p.Items {
		progress(i * 60 / len(p.Items))
		if seen[r.Alias] {
			continue
		}
		seen[r.Alias] = true
		if r.Manager == "mise" && !r.Linked {
			if !sameFilePath(r.Path, filepath.Join(target, r.Alias)) {
				return "", errors.New("mise 安装目录不匹配")
			}
			continue
		}
		if _, e = importMise(op.ctx, p.Tool, r.Alias, r.Path); e != nil {
			return "", fmt.Errorf("%s: %w", r.Path, e)
		}
	}
	progress(61)
	if _, e = check.execute(time.Minute, "mise", "use", "-g", "--pin", p.Tool+"@"+p.Primary); e != nil {
		return "", e
	}
	if _, e = check.execute(time.Minute, "mise", "reshim"); e != nil {
		return "", e
	}
	if e = check.verifyAliases(p, target); e != nil {
		return "", e
	}
	// Only retire an alias after its new, independent default was verified.
	for _, r := range p.Items {
		if r.Manager == "mise" && r.Linked && r.Alias != r.Version {
			old := filepath.Join(target, r.Version)
			if r.Version != "local-win" || !miseSourceLink(old, r.Path) {
				return "", errors.New("旧链接已变化 / Link changed")
			}
			backup, e := os.MkdirTemp(filepath.Dir(root), ".toolshelf-link-")
			if e != nil {
				return "", e
			}
			saved := filepath.Join(backup, "original")
			if e = miseMove(old, saved); e != nil {
				return "", e
			}
			if _, e = check.execute(time.Minute, "mise", "alias", "set", p.Tool, r.Version, r.Alias); e != nil {
				_ = miseMove(saved, old)
				return "", e
			}
		}
	}
	if _, e = check.execute(time.Minute, "mise", "reshim"); e != nil {
		return "", e
	}
	progress(75)
	for _, m := range cleanup {
		if e = check.validateRemoval(p, m, target); e != nil {
			return "", e
		}
	}
	out := fmt.Sprintf("mise · %s@%s · %d versions", p.Tool, p.Primary, len(seen))
	for i, m := range cleanup {
		if e = check.validateRemoval(p, m, target); e != nil {
			return "", fmt.Errorf("%s: %w", out, e)
		}
		for _, r := range p.Items {
			if r.Manager != m || !r.Active {
				continue
			}
			args, err := platformArgs(m, "remove", r.Name, r.Version)
			if err != nil {
				return "", err
			}
			if _, err = check.execute(10*time.Minute, m, args...); err != nil {
				return "", fmt.Errorf("%s · %s: %w", out, m, err)
			}
			out += "\nRemoved: " + m + " / " + r.Name
			remaining, err := platformList(m, check.execute)
			if err != nil {
				return "", fmt.Errorf("%s: %w", out, err)
			}
			for _, it := range remaining {
				if strings.EqualFold(it.Name, r.Name) {
					return "", fmt.Errorf("%s 仍有安装记录 / Removal incomplete", m)
				}
			}
		}
		progress(75 + (i+1)*20/len(cleanup))
	}
	if e = check.verifyAliases(p, target); e != nil {
		return "", fmt.Errorf("%s: %w", out, e)
	}
	return out, nil
}
func (op operation) verifyAliases(p TakeoverPlan, target string) error {
	rows, e := miseItems(op.execute)
	if e != nil {
		return e
	}
	byAlias := map[string]Item{}
	for _, r := range rows {
		if r.Name == p.Tool {
			byAlias[r.Version] = r
		}
	}
	for _, item := range p.Items {
		r, ok := byAlias[item.Alias]
		if !ok || r.Linked || !sameFilePath(r.Path, filepath.Join(target, item.Alias)) || item.Alias == p.Primary && !r.Active {
			return fmt.Errorf("mise 未识别独立版本 / Not independent: %s@%s", p.Tool, item.Alias)
		}
		if p.Tool == "java" && !jdkFiles(r.Path) {
			return fmt.Errorf("JDK 不完整: %s", r.Path)
		}
	}
	command := takeoverCommands[p.Tool]
	path, e := op.execute(20*time.Second, "mise", "which", command)
	if e != nil {
		return e
	}
	if !contains(filepath.Join(target, p.Primary), resolved(path)) || checkSelected(path) != nil {
		return fmt.Errorf("入口仍依赖外部安装 / External command: %s", path)
	}
	return nil
}
func (op operation) validateRemoval(p TakeoverPlan, m, target string) error {
	if p.Tool == "java" {
		return errors.New("JDK 清退已禁用")
	}
	if e := op.verifyAliases(p, target); e != nil {
		return e
	}
	rows, e := platformList(m, op.execute)
	if e != nil {
		return e
	}
	refs, e := miseItems(op.execute)
	if e != nil {
		return e
	}
	expected := map[string]TargetInstall{}
	name := ""
	for _, r := range p.Items {
		if r.Manager == m {
			expected[r.Version] = r
			name = r.Name
		}
	}
	for _, row := range rows {
		if !strings.EqualFold(row.Name, name) {
			continue
		}
		r, ok := expected[row.Version]
		if !ok || row.Linked || row.Active != r.Active || !sameFilePath(row.Path, r.Path) || !approvedOwner(p.Tool, m, row.Name) {
			return errors.New("旧安装已变化 / Installation changed")
		}
		delete(expected, row.Version)
		for _, ref := range refs {
			if contains(row.Path, ref.Path) || m == "scoop" && contains(filepath.Dir(row.Path), ref.Path) {
				return errors.New("仍有引用，拒绝卸载 / Remaining references")
			}
		}
		if e = verifyMiseImport(op.ctx, p.Tool, r.Alias, r.Path); e != nil && !(p.Tool == "7zip" && sevenZipEqual(op.ctx, filepath.Join(target, r.Alias, miseLayout(p.Tool)), r.Path)) {
			return e
		}
	}
	if len(expected) != 0 || name == "" {
		return errors.New("原安装已改变，请重新预览")
	}
	return op.ctx.Err()
}
