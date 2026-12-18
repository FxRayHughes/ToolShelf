package shelf

import (
	"debug/macho"
	"os"
	"runtime"
)

func nativePortable(f *os.File, _ os.FileInfo) bool {
	cpu, ok := map[string]macho.Cpu{"amd64": macho.CpuAmd64, "arm64": macho.CpuArm64}[runtime.GOARCH]
	if !ok {
		return false
	}
	if p, e := macho.NewFile(f); e == nil {
		defer p.Close()
		return p.Cpu == cpu && p.Type == macho.TypeExec
	}
	p, e := macho.NewFatFile(f)
	if e != nil {
		return false
	}
	defer p.Close()
	for _, arch := range p.Arches {
		if arch.Cpu == cpu && arch.Type == macho.TypeExec {
			return true
		}
	}
	return false
}
