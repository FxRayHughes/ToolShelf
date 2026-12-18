package shelf

import (
	"encoding/binary"
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func relocationMkdir(path string) error {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	acl, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + u.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(`\\?\` + path)
	if err != nil {
		return err
	}
	attr := windows.SecurityAttributes{SecurityDescriptor: acl}
	attr.Length = uint32(unsafe.Sizeof(attr))
	return windows.CreateDirectory(name, &attr)
}

func relocationProtected(path string) bool {
	if protectedPortable(filepath.Join(path, "check.exe")) {
		return true
	}
	for _, part := range strings.Split(path[3:], `\`) {
		if !filepath.IsLocal(part) {
			return true
		}
	}
	for _, key := range []string{"USERPROFILE", "LOCALAPPDATA", "APPDATA", "PUBLIC"} {
		if p := os.Getenv(key); p != "" && contains(path, p) {
			return true
		}
	}
	return strings.EqualFold(path[3:], "Users")
}

func relocationSingle(f *os.File, fi os.FileInfo) bool { return portableSingle(f, fi) }

func relocationDirectoryLink(fi os.FileInfo) bool {
	return fi.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0
}

// Write a mount-point reparse buffer directly. Unlike mklink this needs no
// shell escaping or subprocess per version alias, and allows dangling targets.
func relocationLink(target, path string, dir bool) error {
	if !dir || !filepath.IsAbs(target) || len(filepath.VolumeName(target)) != 2 {
		return os.Symlink(target, path)
	}
	sub, err := windows.UTF16FromString(`\??\` + target)
	if err != nil {
		return err
	}
	printName, err := windows.UTF16FromString(target)
	if err != nil {
		return err
	}
	size := 16 + 2*(len(sub)+len(printName))
	if size > 16384 {
		return errors.New("目录链接目标过长")
	}
	data := make([]byte, size)
	binary.LittleEndian.PutUint32(data, windows.IO_REPARSE_TAG_MOUNT_POINT)
	put := binary.LittleEndian.PutUint16
	put(data[4:], uint16(size-8))
	put(data[10:], uint16(2*len(sub)-2))
	put(data[12:], uint16(2*len(sub)))
	put(data[14:], uint16(2*len(printName)-2))
	for i, c := range append(sub, printName...) {
		put(data[16+i*2:], c)
	}
	ptr, err := windows.UTF16PtrFromString(`\\?\` + path)
	if err != nil {
		return err
	}
	if err = relocationMkdir(path); err != nil {
		return err
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err == nil {
		var n uint32
		err = windows.DeviceIoControl(h, windows.FSCTL_SET_REPARSE_POINT, &data[0], uint32(size), nil, 0, &n, nil)
		windows.CloseHandle(h)
	}
	if err != nil {
		os.Remove(path)
		return &os.PathError{Op: "junction", Path: path, Err: err}
	}
	return nil
}
