package shelf

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// Group only known equivalents, never use a display alias for execution.
func wingetGroup(id string) string {
	key := strings.ToLower(id)
	switch key {
	case "coreybutler.nvmforwindows", "python.pythoninstallmanager":
		return ""
	case "git.git":
		return "git"
	}
	return wingetNames[key]
}

func registered7zip(version string) string {
	for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			k, err := registry.OpenKey(hive, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\7-Zip`, registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			dir, _, _ := k.GetStringValue("InstallLocation")
			v, _, _ := k.GetStringValue("DisplayVersion")
			k.Close()
			if !filepath.IsAbs(dir) || v != version {
				continue
			}
			if f, e := os.Stat(filepath.Join(dir, "7z.exe")); e == nil && f.Mode().IsRegular() {
				return resolved(filepath.Clean(dir))
			}
		}
	}
	return ""
}
