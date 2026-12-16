package shelf

import (
	"errors"
	"os"
	"time"
)

// Keep the command template static. AppleScript quotes each argument before
// asking macOS to authorise this one command, never the GUI itself.
const authorize = `on run argv
 set cmd to ""
 repeat with arg in argv
  set cmd to cmd & " " & quoted form of (arg as text)
 end repeat
 return do shell script cmd with administrator privileges
end run`

func (op operation) runExtraMutation(binary string, args []string) (string, error) {
	if binary != "port" && binary != "mas" {
		return op.runExternal(10*time.Minute, binary, args...)
	}
	paths := []string{"/opt/local/bin/port"}
	if binary == "mas" {
		paths = []string{"/opt/homebrew/bin/mas", "/usr/local/bin/mas", "/opt/local/bin/mas"}
	}
	for _, path := range paths {
		if f, e := os.Stat(path); e == nil && f.Mode().IsRegular() && f.Mode().Perm()&0111 != 0 {
			return op.runExternal(10*time.Minute, "/usr/bin/osascript", append([]string{"-e", authorize, path}, args...)...)
		}
	}
	return "", errors.New("未在标准位置找到可用的系统工具")
}
