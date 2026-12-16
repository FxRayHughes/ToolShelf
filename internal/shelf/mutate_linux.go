package shelf

import "time"

func (op operation) runExtraMutation(binary string, args []string) (string, error) {
	switch binary {
	case "apk", "zypper", "snap":
		return op.elevated(10*time.Minute, binary, args...)
	}
	return op.runExternal(10*time.Minute, binary, args...)
}
