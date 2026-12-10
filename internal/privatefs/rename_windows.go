package privatefs

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Rename replaces newpath with oldpath. Windows refuses to replace a file that
// another process (a reader or the antivirus scanner) briefly holds open, so
// those errors are retried for up to about two seconds.
func Rename(oldpath, newpath string) error {
	var err error
	for attempt := 0; attempt < 40; attempt++ {
		if err = os.Rename(oldpath, newpath); err == nil || !transientRename(err) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}

func transientRename(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
