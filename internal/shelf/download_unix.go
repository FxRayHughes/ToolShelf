//go:build darwin || linux

package shelf

func init() {
	downloadSources["brew"] = func(name, version string) (downloadPlan, error) {
		if version != "" || !brewName.MatchString(name) {
			return downloadPlan{}, invalidDownload
		}
		return downloadPlan{program: "brew", args: []string{"fetch", name}, cache: "Homebrew (brew --cache)"}, nil
	}
}
func downloadNodeProgram(program string, args []string) (string, []string) { return program, args }
