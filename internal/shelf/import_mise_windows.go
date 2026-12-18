package shelf

import (
	"os"

	"golang.org/x/sys/windows"
)

func miseAvailable(path string) (uint64, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var n uint64
	err = windows.GetDiskFreeSpaceEx(p, &n, nil, nil)
	return n, err
}

func miseSingle(f *os.File, fi os.FileInfo) bool { return portableSingle(f, fi) }

func miseMove(from, to string) error {
	a, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFile(a, b)
}
