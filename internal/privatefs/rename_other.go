//go:build !windows

package privatefs

import "os"

// Rename replaces newpath with oldpath; on Unix the replacement is atomic even
// while another process has newpath open.
func Rename(oldpath, newpath string) error { return os.Rename(oldpath, newpath) }
