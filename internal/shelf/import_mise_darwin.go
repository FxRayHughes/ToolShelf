package shelf

import "golang.org/x/sys/unix"

func miseMove(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}
