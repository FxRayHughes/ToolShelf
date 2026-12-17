package shelf

import "path/filepath"

func platformMirrorDefaults(id string) ([]Mirror, string) {
	if id == "choco" {
		return []Mirror{}, "https://community.chocolatey.org/api/v2/"
	}
	return []Mirror{}, ""
}
func platformNetwork(id string) (networkSpec, bool) {
	switch id {
	case "winget":
		return networkSpec{proxyHint: "WinGet --proxy", apply: func(program string, args []string, n NetworkConfig) ([]string, []string, error) {
			// `winget --proxy` is a top-level setting that applies to every
			// invocation. It is not an export option and causes the installed
			// inventory query to fail before WinGet processes export.
			if n.Proxy != "" && filepath.Base(program) == "winget.exe" && len(args) > 0 &&
				(args[0] == "install" || args[0] == "upgrade" || args[0] == "download" || args[0] == "search" || args[0] == "show") {
				args = append(args, "--proxy", n.Proxy)
			}
			return args, nil, nil
		}}, true
	case "scoop":
		return networkSpec{proxyHint: "HTTP_PROXY / HTTPS_PROXY (PowerShell 7)"}, true
	case "choco":
		return networkSpec{proxyHint: "--proxy", mirrorHint: "--source (NuGet v2)", apply: func(_ string, args []string, n NetworkConfig) ([]string, []string, error) {
			if len(args) > 0 && (args[0] == "install" || args[0] == "upgrade" || args[0] == "uninstall") {
				if n.Proxy != "" {
					args = append(args, "--proxy="+n.Proxy)
				}
				if n.Mirror != "" && args[0] != "uninstall" {
					args = append(args, "--source="+n.Mirror)
				}
			}
			return args, nil, nil
		}}, true
	}
	return networkSpec{}, false
}
