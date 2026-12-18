package shelf

import (
	"debug/elf"
	"os"
	"runtime"
)

func nativePortable(f *os.File, _ os.FileInfo) bool {
	p, e := elf.NewFile(f)
	if e != nil {
		return false
	}
	defer p.Close()
	cpu, ok := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[runtime.GOARCH]
	return ok && p.Machine == cpu && p.Class == elf.ELFCLASS64 && p.Entry != 0 && (p.Type == elf.ET_EXEC || p.Type == elf.ET_DYN)
}
