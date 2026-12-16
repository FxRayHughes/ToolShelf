package shelf

import "time"

func distroManagers() []string                            { return nil }
func distroName(m, name string) bool                      { return false }
func distroArgs(m, action, name string) ([]string, error) { return nil, missingSource(m) }
func distroList(m string, cmd runner) ([]Item, error)     { return nil, missingSource(m) }
func (op operation) distroExec(limit time.Duration, m string, args ...string) (string, error) {
	return "", missingSource(m)
}
