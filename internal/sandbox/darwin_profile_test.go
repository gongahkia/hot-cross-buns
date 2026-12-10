package sandbox

import (
	"strings"
	"testing"
)

// Without network access, a process may still reach a Unix socket inside a
// folder it was granted to write, but not one in a read-only folder.
func TestDarwinProfileAllowsSocketsOnlyInWritableRoots(t *testing.T) {
	profile := darwinProfile([]string{"/repo"}, []string{"/private/tmp/runtime"}, DenyNetwork, 0)
	if !strings.Contains(profile, `(allow network-outbound (remote unix-socket (subpath "/private/tmp/runtime")))`) {
		t.Fatalf("granted runtime folder socket not allowed:\n%s", profile)
	}
	if strings.Contains(profile, `unix-socket (subpath "/repo")`) {
		t.Fatalf("read-only folder socket allowed:\n%s", profile)
	}
	if strings.Index(profile, "(deny network*)") > strings.Index(profile, "unix-socket") {
		t.Fatalf("socket allowance must follow the network denial:\n%s", profile)
	}
}
