package shelf

import "golang.org/x/sys/unix"

// Exchange complete bundles atomically, keeping the previous one under work.
func commitRelease(target, staged, work string) (string, error) {
	if err := unix.RenamexNp(staged, target, unix.RENAME_SWAP); err != nil {
		return "", err
	}
	return staged, nil
}
