package shelf

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// A binding controls only ToolShelf operations. It never writes to the system
// package database or transfers ownership by deleting another installation.
type Adoption struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Manager string `json:"manager"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Mode    string `json:"mode"`
	Source  string `json:"source"`
	Issue   string `json:"issue"`
}
type binding struct {
	Adoption
	SHA     string          `json:"sha256"`
	Release *ReleaseBinding `json:"release,omitempty"`
}

var adoptionDir = os.UserConfigDir
var adoptionLock sync.Mutex
var activeBinding string
var picker func() (string, error)

func SetAdoptionPicker(fn func() (string, error)) { picker = fn }
func (Service) PickAdoptionFile() (string, error) {
	if picker == nil {
		return "", errors.New("文件选择器不可用")
	}
	return picker()
}
func sameFilePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
func bindingPath() (string, error) {
	dir, e := adoptionDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(dir, "ToolShelf", "adoptions.json"), nil
}
func loadBindings() ([]binding, error) {
	path, e := bindingPath()
	if e != nil {
		return nil, e
	}
	data, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var rows []binding
	if json.Unmarshal(data, &rows) != nil {
		return nil, errors.New("接管记录损坏，未执行操作 / Invalid file bindings")
	}
	return rows, nil
}
func saveBindings(rows []binding) error {
	path, e := bindingPath()
	if e != nil {
		return e
	}
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".adoptions-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(rows)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func readBindings() ([]binding, error) {
	adoptionLock.Lock()
	defer adoptionLock.Unlock()
	return loadBindings()
}
func (Service) Adoptions() ([]Adoption, error) {
	rows, e := readBindings()
	if e != nil {
		return nil, e
	}
	out := make([]Adoption, 0, len(rows))
	for _, r := range rows {
		a := r.Adoption
		if _, err := os.Stat(a.Path); err != nil {
			a.Issue = err.Error()
		}
		out = append(out, a)
	}
	return out, nil
}
func checkSelected(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsAny(path, "\x00\n\r") {
		return errors.New("请选择本机文件的绝对路径")
	}
	f, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if !f.Mode().IsRegular() || runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") || runtime.GOOS != "windows" && f.Mode().Perm()&0111 == 0 {
		return errors.New("请选择可执行文件 / Select an executable")
	}
	return nil
}
func nativePlans(path string, cmd runner) ([]Adoption, error) {
	plans := []Adoption{}
	if runtime.GOOS != "windows" {
		return plans, nil
	}
	target := resolved(path)
	for _, m := range platformManagers() {
		if m != "winget" && m != "scoop" {
			continue
		}
		rows, e := platformList(m, cmd)
		if e != nil {
			return nil, e
		}
		for _, row := range rows {
			if !row.Active || row.Path == "" || !contains(row.Path, target) || !platformName(m, row.Name) {
				continue
			}
			issue := ""
			if m == "scoop" {
				current := filepath.Join(filepath.Dir(row.Path), "current")
				if !contains(current, path) {
					issue = "请选择 Scoop 的 current 目录内文件 / Select the file under Scoop current"
				}
			}
			if row.Version == "Unknown" {
				issue = "安装版本不明确 / Unknown version"
			}
			plans = append(plans, Adoption{Path: path, Name: row.Name, Manager: m, Mode: "native", Version: row.Version, Source: row.Path, Issue: issue})
		}
	}
	return plans, nil
}
func portablePlan(path, name string, cmd runner) (Adoption, error) {
	if !simple.MatchString(name) || len(name) > 100 || strings.Contains(name, "..") || strings.EqualFold(name, "mise") {
		return Adoption{}, errors.New("请输入 mise 注册表中的工具短名称")
	}
	if _, err := portableHash(path); err != nil {
		return Adoption{}, err
	}
	if _, err := cmd(10*time.Second, "mise", "registry", name); err != nil {
		return Adoption{}, err
	}
	return Adoption{Path: path, Manager: "mise", Mode: "portable", Name: name, Source: "mise:" + name + "@latest", Version: "Unknown"}, nil
}
func (Service) PreviewAdoption(path string) ([]Adoption, error) {
	if e := checkSelected(path); e != nil {
		return nil, e
	}
	plans, e := nativePlans(path, execute)
	if e != nil || len(plans) > 0 {
		return plans, e
	}
	if !hasProgram("mise") {
		return plans, nil
	}
	name := filepath.Base(path)
	if runtime.GOOS == "windows" {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	if name == "rg" {
		name = "ripgrep"
	}
	if p, e := portablePlan(path, name, execute); e == nil {
		plans = append(plans, p)
	}
	return plans, nil
}
func (Service) PreviewPortable(path, name string) (Adoption, error) {
	if err := checkSelected(path); err != nil {
		return Adoption{}, err
	}
	plans, err := nativePlans(path, execute)
	if err != nil {
		return Adoption{}, err
	}
	if len(plans) > 0 {
		return Adoption{}, errors.New("此文件已有原生安装来源，请清空工具名重新预览 / Use the original package manager")
	}
	return portablePlan(path, name, execute)
}
func (Service) Adopt(path, manager, name, mode string) (Adoption, error) {
	if e := checkSelected(path); e != nil {
		return Adoption{}, e
	}
	plans, e := nativePlans(path, execute)
	if e != nil {
		return Adoption{}, e
	}
	if len(plans) == 0 && mode == "portable" && manager == "mise" {
		p, e := portablePlan(path, name, execute)
		if e != nil {
			return Adoption{}, e
		}
		plans = append(plans, p)
	}
	for _, p := range plans {
		if p.Manager != manager || p.Name != name || p.Mode != mode || p.Issue != "" {
			continue
		}
		p.ID = rand.Text()
		r := binding{Adoption: p}
		if mode == "portable" {
			r.SHA, e = portableHash(path)
			if e != nil {
				return Adoption{}, e
			}
		}
		return p, addBinding(r)
	}
	return Adoption{}, errors.New("未找到与此文件匹配的安装来源，请重新选择 / No matching installation")
}
func addBinding(r binding) error {
	if !migrationGuard.TryLock() {
		return errors.New("正在迁移，请稍后再试 / Migration in progress")
	}
	defer migrationGuard.Unlock()
	adoptionLock.Lock()
	defer adoptionLock.Unlock()
	rows, e := loadBindings()
	if e != nil {
		return e
	}
	for _, old := range rows {
		if (r.Mode == "zip" && contains(resolved(filepath.Dir(r.Path)), resolved(old.Path))) || (old.Mode == "zip" && contains(resolved(filepath.Dir(old.Path)), resolved(r.Path))) {
			return errors.New("目录与已有接管记录重叠 / Overlapping managed directory")
		}
		if sameFilePath(old.Path, r.Path) || sameFilePath(resolved(old.Path), resolved(r.Path)) || old.Manager == r.Manager && strings.EqualFold(old.Name, r.Name) {
			return errors.New("该文件或安装来源已接管，请先解除原绑定 / Already managed")
		}
	}
	return saveBindings(append(rows, r))
}
func (Service) ReleaseAdoption(id string) error {
	adoptionLock.Lock()
	defer adoptionLock.Unlock()
	if id == activeBinding {
		return errors.New("请先等待更新结束")
	}
	rows, e := loadBindings()
	if e != nil {
		return e
	}
	for i, r := range rows {
		if r.ID == id {
			return saveBindings(append(rows[:i], rows[i+1:]...))
		}
	}
	return errors.New("接管记录不存在")
}
func findBinding(id string) (binding, error) {
	rows, e := readBindings()
	if e != nil {
		return binding{}, e
	}
	for _, r := range rows {
		if r.ID == id && id != "" {
			return r, nil
		}
	}
	return binding{}, errors.New("接管已解除 / No longer managed")
}
func latestPortable(name string, cmd runner) (string, error) {
	v, e := cmd(45*time.Second, "mise", "latest", name)
	if e != nil {
		return "", e
	}
	v = strings.TrimSpace(v)
	if !simple.MatchString(v) || strings.Contains(v, "..") || len(v) > 128 {
		return "", errors.New("无效的版本号")
	}
	return v, nil
}
func (Service) AdoptionLatest(id string) (string, error) {
	r, e := findBinding(id)
	if e != nil {
		return "", e
	}
	if r.Mode == "jar" || r.Mode == "zip" {
		return releaseLatest(r)
	}
	if r.Mode == "portable" {
		if !simple.MatchString(r.Name) {
			return "", errors.New("无效工具名")
		}
		v, e := latestPortable(r.Name, execute)
		if v == r.Version {
			return "", nil
		}
		return v, e
	}
	if err := checkSelected(r.Path); err != nil {
		return "", err
	}
	plans, err := nativePlans(r.Path, execute)
	if err != nil {
		return "", err
	}
	found := false
	for _, p := range plans {
		if p.Manager == r.Manager && p.Name == r.Name && p.Issue == "" {
			found = true
			break
		}
	}
	if !found {
		return "", errors.New("找不到原安装，请重新接管 / Installation changed")
	}
	updates, e := checkUpdates(r.Manager, execute)
	if e != nil {
		return "", e
	}
	for key, u := range updates {
		if strings.EqualFold(key, r.Name) {
			return u.Latest, nil
		}
	}
	return "", nil
}
func (Service) QueueAdoption(id string) (int, error) {
	r, e := findBinding(id)
	if e != nil {
		return 0, e
	}
	j, e := jobs.submitBound(r.Manager, "update", r.Name, r.Version, nil, id)
	if e != nil {
		return 0, e
	}
	return j.task.ID, nil
}
func checkBoundPackage(t Task) error {
	rows, e := readBindings()
	if e != nil {
		return e
	}
	for _, r := range rows {
		if t.Manager == r.Manager && strings.EqualFold(t.Name, r.Name) {
			return errors.New("请通过接管文件入口更新，或先解除接管 / Use managed files")
		}
	}
	return nil
}
func (op operation) updateAdopted(t Task) (string, error) {
	adoptionLock.Lock()
	activeBinding = t.adoption
	adoptionLock.Unlock()
	defer func() { adoptionLock.Lock(); activeBinding = ""; adoptionLock.Unlock() }()
	r, e := findBinding(t.adoption)
	if e != nil {
		return "", e
	}
	if r.Name != t.Name || r.Manager != t.Manager || r.Version != t.Version {
		return "", errors.New("接管记录已变化")
	}
	if r.Mode != "jar" && r.Mode != "zip" {
		if e = checkSelected(r.Path); e != nil {
			return "", e
		}
	}
	check := operation{ctx: op.ctx}
	out, e := op.applyBinding(&r, check.execute)
	if e != nil {
		return "", e
	}
	adoptionLock.Lock()
	defer adoptionLock.Unlock()
	rows, e := loadBindings()
	if e != nil {
		return "", e
	}
	for i, old := range rows {
		if old.ID == r.ID {
			rows[i] = r
			return out, saveBindings(rows)
		}
	}
	return "", errors.New("接管记录已丢失")
}
func (op operation) applyBinding(r *binding, cmd runner) (string, error) {
	if r.Mode == "jar" || r.Mode == "zip" {
		return op.applyManagedRelease(r)
	}
	match := func() (Adoption, error) {
		plans, e := nativePlans(r.Path, cmd)
		if e != nil {
			return Adoption{}, e
		}
		for _, p := range plans {
			if p.Manager == r.Manager && p.Name == r.Name && p.Issue == "" {
				return p, nil
			}
		}
		return Adoption{}, errors.New("无法核实原安装路径，请手动检查 / Installation path changed")
	}
	if r.Mode == "native" {
		p, e := match()
		if e != nil {
			return "", e
		}
		if r.Manager == "winget" && !sameFilePath(p.Source, r.Source) {
			return "", errors.New("安装目录已变更")
		}
		out, e := op.run(r.Manager, "update", r.Name, p.Version, func(m string) ([]Item, error) { return inventory(m, cmd) }, op.execute)
		if e != nil {
			return "", e
		}
		if e = checkSelected(r.Path); e != nil {
			return "", e
		}
		p, e = match()
		if e != nil {
			return "", e
		}
		r.Version = p.Version
		r.Source = p.Source
		return out + "\n" + r.Path, nil
	}
	if r.Mode != "portable" || r.Manager != "mise" {
		return "", errors.New("不支持的接管方式")
	}
	if plans, err := nativePlans(r.Path, cmd); err != nil {
		return "", err
	} else if len(plans) > 0 {
		return "", errors.New("文件已归原生管理器管理，停止覆盖 / Native installation detected")
	}
	if _, e := portablePlan(r.Path, r.Name, cmd); e != nil {
		return "", e
	}
	if hash, e := portableHash(r.Path); e != nil || hash != r.SHA {
		return "", errors.New("原文件已改变，请重新接管 / File changed")
	}
	v, e := latestPortable(r.Name, cmd)
	if e != nil {
		return "", e
	}
	pkg := r.Name + "@" + v
	if _, e = cmd(10*time.Minute, "mise", "install", pkg); e != nil {
		return "", e
	}
	src, e := cmd(time.Minute, "mise", "which", filepath.Base(r.Path), "--tool", pkg)
	if e != nil {
		return "", e
	}
	root, e := cmd(time.Minute, "mise", "where", pkg)
	if e != nil {
		return "", e
	}
	src = resolved(strings.TrimSpace(src))
	root = resolved(strings.TrimSpace(root))
	if !filepath.IsAbs(root) || !contains(root, src) || !strings.EqualFold(filepath.Base(r.Path), filepath.Base(src)) || sameFilePath(src, r.Path) {
		return "", errors.New("下载的程序与选定文件不匹配 / Executable mismatch")
	}
	backup, e := replacePortable(op.ctx, r.Path, src, r.SHA)
	if e != nil {
		return "", e
	}
	r.Version = v
	r.SHA, e = portableHash(r.Path)
	return fmt.Sprintf("%s → %s\nBackup: %s", pkg, r.Path, backup), e
}
