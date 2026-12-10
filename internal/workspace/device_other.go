//go:build !windows

package workspace

// reservedDeviceName is Windows-only; other systems have no device names in
// ordinary directories.
func reservedDeviceName(string) bool { return false }
