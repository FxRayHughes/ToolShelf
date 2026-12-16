package shelf

func distroNetwork(id string) (networkSpec, bool) {
	// MacPorts runs through macOS authorisation; mas relies on the App Store
	// service. Neither reliably receives environment overrides from this GUI.
	return networkSpec{}, id == "port" || id == "mas"
}
