package shelf

func init() {
	for _, id := range []string{"apt", "dnf", "apk", "snap", "zypper", "flatpak"} {
		downloadSources[id] = func(name, version string) (downloadPlan, error) {
			if version != "" {
				return downloadPlan{}, invalidDownload
			}
			var plan downloadPlan
			switch id {
			case "apt", "dnf":
				if !distroName(id, name) {
					return downloadPlan{}, invalidDownload
				}
				plan = downloadPlan{program: systemPrograms[id], args: []string{"download", name}}
			case "apk", "zypper":
				if !linuxPackage.MatchString(name) {
					return downloadPlan{}, invalidDownload
				}
				plan = downloadPlan{program: "apk", args: []string{"fetch", name}}
				if id == "zypper" {
					plan = downloadPlan{program: id, args: []string{"--non-interactive", "download", name}, cache: "Zypper (zypp/packages)"}
				}
			case "snap":
				if !snapID.MatchString(name) {
					return downloadPlan{}, invalidDownload
				}
				plan = downloadPlan{program: id, args: []string{"download", name}}
			case "flatpak":
				if !flatpakID.MatchString(name) {
					return downloadPlan{}, invalidDownload
				}
				// Download only to the per-user OSTree object store; no deployment.
				plan = downloadPlan{program: id, args: []string{"install", "--user", "--app", "--no-deploy", "--or-update", "--noninteractive", name}, cache: "Flatpak (user OSTree)"}
			}
			return plan, nil
		}
	}
}
