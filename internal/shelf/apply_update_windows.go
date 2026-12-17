package shelf

import "os"

func commitRelease(target, staged, work string) (string, error) {
	return renameRelease(target, staged, work, os.Rename)
}
