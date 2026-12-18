package shelf

import "os"

func managedSingle(f *os.File, fi os.FileInfo) bool { return portableSingle(f, fi) }
