package shelf

import "time"

func (op operation) runExtraMutation(binary string, args []string) (string, error) {
	return op.runExternal(10*time.Minute, binary, args...)
}
