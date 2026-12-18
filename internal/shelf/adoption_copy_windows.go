package shelf

import (
	"debug/pe"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

func protectedPortable(path string) bool {
	vol := filepath.VolumeName(path)
	if len(vol) != 2 || strings.Contains(path[len(vol):], ":") || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return true
	}
	for _, part := range strings.Split(path[len(vol):], `\`) {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return true
		}
	}
	for _, key := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "CommonProgramFiles"} {
		if dir := os.Getenv(key); dir != "" && contains(dir, path) {
			return true
		}
	}
	lower := strings.ToLower(path)
	for _, part := range []string{`\windows\`, `\windowsapps\`, `\program files\`, `\program files (x86)\`, `\programdata\`, `\$recycle.bin\`, `\system volume information\`, `\microsoft\windows\start menu\`} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}
func portableRedirect(fi os.FileInfo) bool {
	attrs, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return !ok || attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func portableSingle(f *os.File, _ os.FileInfo) bool {
	var info windows.ByHandleFileInformation
	return windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info) == nil && info.NumberOfLinks == 1
}
func nativePortable(f *os.File, fi os.FileInfo) bool {
	p, e := pe.NewFile(f)
	if e != nil {
		return false
	}
	defer p.Close()
	cpu, ok := map[string]uint16{"amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64}[runtime.GOARCH]
	hdr, ok64 := p.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || !ok64 || p.Machine != cpu || p.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 || p.Characteristics&(pe.IMAGE_FILE_DLL|pe.IMAGE_FILE_SYSTEM) != 0 || hdr.AddressOfEntryPoint == 0 {
		return false
	}
	switch strings.ToLower(fi.Name()) {
	case "7z.exe", "7zg.exe", "7zfm.exe":
		return false
	}
	return true
}
