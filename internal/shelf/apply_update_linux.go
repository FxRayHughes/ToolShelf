package shelf

import (
	"os"
	"path/filepath"
)

func commitRelease(target, staged, work string) (string, error) {
	backup := filepath.Join(work, "previous-ToolShelf")
	if err := os.Link(target, backup); err != nil {
		return "", err
	}
	if err := os.Rename(staged, target); err != nil {
		return "", err
	}
	return backup, nil
}
