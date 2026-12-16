package shelf

import "path/filepath"

func distroNetwork(id string) (networkSpec, bool) {
	switch id {
	case "apt":
		return networkSpec{proxyHint: "Acquire::http::Proxy / Acquire::https::Proxy", apply: linuxProxy}, true
	case "dnf":
		return networkSpec{proxyHint: "--setopt=proxy", apply: linuxProxy}, true
	case "apk":
		return networkSpec{mirrorHint: "--repository (additional)", apply: linuxRepository}, true
	case "zypper":
		return networkSpec{mirrorHint: "--plus-repo (additional)", apply: linuxRepository}, true
	case "flatpak":
		return networkSpec{proxyHint: "HTTP(S)_PROXY"}, true
	case "pacman", "snap":
		// pkexec sanitises the environment; snapd has its own proxy settings.
		return networkSpec{}, true
	}
	return networkSpec{}, false
}

func linuxProxy(program string, args []string, n NetworkConfig) ([]string, []string, error) {
	if n.Proxy == "" {
		return args, nil, nil
	}
	switch filepath.Base(program) {
	case "apt-get":
		return append([]string{"-o", "Acquire::http::Proxy=" + n.Proxy, "-o", "Acquire::https::Proxy=" + n.Proxy}, args...), nil, nil
	case "dnf":
		return append([]string{"--setopt=proxy=" + n.Proxy}, args...), nil, nil
	}
	return args, nil, nil // dpkg-query and rpm do not use network flags.
}

func linuxRepository(program string, args []string, n NetworkConfig) ([]string, []string, error) {
	if n.Mirror == "" || len(args) == 0 {
		return args, nil, nil
	}
	// Never add repositories during inventory or removal. Both flags are
	// additive and preserve configured repositories and signature checks.
	switch filepath.Base(program) {
	case "apk":
		switch args[0] {
		case "add", "upgrade", "fetch":
			return append([]string{args[0], "--repository", n.Mirror}, args[1:]...), nil, nil
		}
	case "zypper":
		i := 0
		if args[0] == "--non-interactive" {
			i++
		}
		if i < len(args) {
			switch args[i] {
			case "install", "update", "download":
				return append([]string{"--plus-repo", n.Mirror}, args...), nil, nil
			}
		}
	}
	return args, nil, nil
}
