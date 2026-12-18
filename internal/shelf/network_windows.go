package shelf

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"time"
)

// The flag appears in help even when disabled by Windows policy. In that case
// keep the inherited proxy environment without adding the gated flag.
func winGetProxyAllowed() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "winget.exe", "settings", "export")
	configureProcess(cmd)
	raw, err := cmd.Output()
	var settings struct {
		AdminSettings struct{ ProxyCommandLineOptions bool }
	}
	return err == nil && json.Unmarshal(raw, &settings) == nil && settings.AdminSettings.ProxyCommandLineOptions
}

var checkWinGetProxy = winGetProxyAllowed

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
			if n.Proxy != "" && filepath.Base(program) == "winget.exe" && len(args) > 0 &&
				(args[0] == "install" || args[0] == "upgrade" || args[0] == "download" || args[0] == "search" || args[0] == "show") && checkWinGetProxy() {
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
