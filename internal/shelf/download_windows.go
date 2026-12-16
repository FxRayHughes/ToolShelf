package shelf

import (
	"os"
	"path/filepath"
	"strings"
)

func init() {
	downloadSources["winget"] = func(name, version string) (downloadPlan, error) {
		if !platformName("winget", name) || strings.EqualFold(version, "unknown") {
			return downloadPlan{}, invalidDownload
		}
		args := []string{"download", "--id", name, "--exact", "--source", "winget", "--download-directory", ".", "--skip-dependencies", "--disable-interactivity"}
		if version != "" {
			args = append(args, "--version", version)
		}
		return downloadPlan{program: "winget.exe", args: args}, nil
	}
	downloadSources["scoop"] = func(name, version string) (downloadPlan, error) {
		if version != "" || !platformName("scoop", name) || strings.HasSuffix(strings.ToLower(name), ".json") {
			return downloadPlan{}, invalidDownload
		}
		launcher, e := findProgram("scoop.ps1")
		if e != nil {
			return downloadPlan{}, e
		}
		return downloadPlan{program: shellProgram(), args: []string{"-NoProfile", "-NonInteractive", "-File", launcher, "download", "--no-update-scoop", name}, cache: "Scoop cache (scoop cache show)"}, nil
	}
}

func downloadNodeProgram(program string, args []string) (string, []string) {
	if hasProgram(program + ".exe") {
		return program + ".exe", args
	}
	// Validated registry identifiers and fixed switches only; do not pass paths via cmd.
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), append([]string{"/d", "/c", program + ".cmd"}, args...)
}
