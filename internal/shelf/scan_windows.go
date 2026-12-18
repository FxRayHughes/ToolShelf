package shelf

import (
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"strings"
)

func productEntry(name string) string { return winProducts[strings.ToLower(name)].exe }

type arpRecord struct{ id, display, version, location, icon string }
type arpIndex []arpRecord

func regText(k registry.Key, name string) string {
	v, t, _ := k.GetStringValue(name)
	if t == registry.EXPAND_SZ {
		v, _ = registry.ExpandString(v)
	}
	return strings.TrimSpace(v)
}

// Read all uninstall views once per export. Never run an uninstall command,
// associate a package by version alone, or take the first fuzzy name match.
func registeredInstalls() arpIndex {
	var rows arpIndex
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			base, e := registry.OpenKey(hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, registry.ENUMERATE_SUB_KEYS|view)
			if e != nil {
				continue
			}
			names, _ := base.ReadSubKeyNames(-1)
			for _, name := range names {
				k, e := registry.OpenKey(base, name, registry.QUERY_VALUE|view)
				if e != nil {
					continue
				}
				r := arpRecord{strings.ToLower(regText(k, "WinGetPackageIdentifier")), regText(k, "DisplayName"), regText(k, "DisplayVersion"), strings.Trim(regText(k, "InstallLocation"), `"`), regText(k, "DisplayIcon")}
				k.Close()
				if r.version != "" && (r.display != "" || r.id != "") {
					rows = append(rows, r)
				}
			}
			base.Close()
		}
	}
	return rows
}

// An exact ARP product name (optionally with its own version suffix) and
// a product-specific executable must agree for installers without a WinGet ID.
type winProduct struct{ display, exe string }

var winProducts = map[string]winProduct{
	"bytedance.streamingtool": {"直播伴侣", "直播伴侣 Launcher.exe"}, "leigod.leigodacc": {"雷神加速器", "leigod_launcher.exe"}, "luolangaga.tubatools": {"图吧工具箱CE (x64)", "TubaWinUi3.exe"},
	"ximalaya.ximalaya": {"喜马拉雅", "喜马拉雅.exe"}, "vivo.officekit": {"vivo办公套件", "pcsuite.exe"}, "youqu.todesk": {"ToDesk", "ToDesk.exe"}, "netease.uuremote": {"UU远程", "GameViewer.exe"},
	"bytedance.jianyingpro": {"剪映专业版", "JianyingPro.exe"}, "microsoft.visualstudio.community": {"Visual Studio Community 2026", `Common7\IDE\devenv.exe`}, "khronosgroup.vulkansdk": {"Vulkan SDK", `Bin\vulkaninfo.exe`},
	"7zip.7zip": {"7-Zip", "7z.exe"}, "git.git": {"Git", `cmd\git.exe`}, "github.cli": {"GitHub CLI", "gh.exe"}, "glab.glab": {"glab", "glab.exe"}, "golang.go": {"Go Programming Language", `bin\go.exe`},
	"microsoft.visualstudiocode": {"Microsoft Visual Studio Code", "Code.exe"}, "openjs.nodejs": {"Node.js", "node.exe"}, "openjs.nodejs.lts": {"Node.js", "node.exe"},
	"microsoft.edge": {"Microsoft Edge", "msedge.exe"}, "microsoft.powertoys": {"PowerToys (Preview) x64", "PowerToys.exe"}, "microsoft.powershell": {"PowerShell 7-x64", "pwsh.exe"},
	"graphviz.graphviz": {"Graphviz", `bin\dot.exe`}, "jgraph.draw": {"draw.io", "draw.io.exe"}, "obsidian.obsidian": {"Obsidian", "Obsidian.exe"}, "jetbrains.toolbox": {"JetBrains Toolbox", "jetbrains-toolbox.exe"},
	"jannisx11.blockbench": {"Blockbench", "Blockbench.exe"}, "ray-lea.argus": {"Argus", "argus.exe"}, "farion1231.cc-switch": {"CC Switch", "cc-switch.exe"}, "chen08209.flclash": {"FlClash", "FlClash.exe"},
	"eliasfotinis.deskpins": {"DeskPins", "DeskPins.exe"}, "clashvergerev.clashvergerev": {"Clash Verge", "clash-verge.exe"}, "reqable.reqable": {"Reqable", "Reqable.exe"}, "nexusmods.vortex": {"Vortex", "Vortex.exe"},
	"tencent.qq.nt": {"QQ", "QQ.exe"}, "tencent.qqmusic": {"QQ音乐", "QQMusic.exe"}, "tencent.wechat.universal": {"微信", "Weixin.exe"}, "tencent.weixindevtools": {"微信开发者工具", "微信开发者工具.exe"}, "tencent.tencentmeeting": {"腾讯会议", "WeMeetApp.exe"},
	"netease.cloudmusic": {"网易云音乐", "cloudmusic.exe"}, "baidu.baidunetdisk": {"百度网盘", "BaiduNetdisk.exe"}, "bilibili.livehime": {"哔哩哔哩直播姬", "livehime.exe"}, "alibaba.quark": {"夸克", "quark.exe"}, "yuanli.utools": {"uTools", "uTools.exe"},
	"bytedance.trae.cn": {"Trae CN", "Trae CN.exe"}, "bytedance.douyin": {"抖音", "douyin.exe"}, "xiufengsun.tokentracker": {"TokenTracker (当前用户)", "TokenTracker.exe"},
}

func (r arpRecord) product(id string) winProduct {
	if r.id != "" {
		if r.id == id {
			return winProduct{r.display, winProducts[id].exe}
		}
		return winProduct{}
	}
	p := winProducts[id]
	v := r.version
	if strings.HasPrefix(id, "python.python.") {
		line := strings.TrimPrefix(id, "python.python.")
		if strings.HasPrefix(r.display, "Python "+line+".") && strings.HasPrefix(v, line+".") {
			return winProduct{r.display, "python.exe"}
		}
	}
	if strings.HasPrefix(id, "azul.zulu.") && strings.HasSuffix(id, ".jdk") && strings.HasPrefix(r.display, "Azul Zulu JDK "+v+" ") && strings.HasPrefix(v, strings.TrimSuffix(strings.TrimPrefix(id, "azul.zulu."), ".jdk")+".") {
		return winProduct{r.display, `bin\java.exe`}
	}
	if p.exe == "" {
		return winProduct{}
	}
	for _, suffix := range []string{"", " (User)", " " + v, " v" + v, " version " + v, " 版本 " + v, " " + v + " (x64)", " " + v + " (x86)", " amd64 go" + v, " arm64 go" + v} {
		if strings.EqualFold(r.display, p.display+suffix) {
			return p
		}
	}
	return winProduct{}
}

func (r arpRecord) root(id string, p winProduct) string {
	dir := r.location
	if dir == "" {
		icon := strings.Trim(strings.TrimSuffix(r.icon, ",0"), `"`)
		if filepath.IsAbs(icon) && strings.EqualFold(filepath.Ext(icon), ".exe") {
			dir = filepath.Dir(icon)
		}
	}
	if dir == "" && (id == "github.cli" || id == "golang.go") {
		// These MSI packages often omit InstallLocation. Use only their dedicated
		// machine PATH entries, not user shims or the process's active mise version.
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`, registry.QUERY_VALUE)
		if err != nil {
			return ""
		}
		defer k.Close()
		for _, root := range filepath.SplitList(regText(k, "Path")) {
			if !filepath.IsAbs(root) {
				continue
			}
			root = filepath.Clean(root)
			if id == "github.cli" && strings.EqualFold(filepath.Base(root), "GitHub CLI") && checkSelected(filepath.Join(root, p.exe)) == nil {
				if dir != "" && !sameFilePath(dir, root) {
					return ""
				}
				dir = root
			}
			if id == "golang.go" && strings.EqualFold(filepath.Base(root), "bin") && strings.EqualFold(filepath.Base(filepath.Dir(root)), "Go") {
				data, _ := os.ReadFile(filepath.Join(filepath.Dir(root), "VERSION"))
				first, _, _ := strings.Cut(string(data), "\n")
				if strings.TrimSpace(first) == "go"+r.version {
					if dir != "" && !sameFilePath(dir, filepath.Dir(root)) {
						return ""
					}
					dir = filepath.Dir(root)
				}
			}
		}
	}
	dir = installDir(dir)
	if dir == "" {
		return ""
	}
	if p.exe != "" && !validEntry(dir, filepath.Join(dir, p.exe)) {
		return ""
	}
	return dir
}

func (rows arpIndex) location(id, version string) string {
	id = strings.ToLower(id)
	if version == "" || strings.EqualFold(version, "unknown") {
		return ""
	}
	var dir string
	for _, r := range rows {
		if r.version != version {
			continue
		}
		p := r.product(id)
		if p.display == "" {
			continue
		}
		root := r.root(id, p)
		if root == "" {
			continue
		}
		if dir != "" && !sameFilePath(dir, root) {
			return ""
		}
		dir = root
	}
	if dir != "" {
		// Both owner validation and mise references must use the extracted root.
		if tool := wingetGroup(id); tool == "zig" || tool == "ripgrep" {
			file := scanEntry(Detected{Tool: tool, Manager: "winget", Name: id, Path: dir})
			if file == "" {
				return ""
			}
			dir = resolved(filepath.Dir(file))
		}
		// Stale records for different versions sharing one directory cannot be
		// distinguished by containment in PreviewAdoption.
		for _, r := range rows {
			if r.version != version && r.product(id).display != "" && sameFilePath(dir, r.location) {
				return ""
			}
		}
	}
	return dir
}
