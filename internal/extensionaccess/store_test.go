package extensionaccess

import (
	"strings"
	"testing"
)

func TestGrantsBindOneToolOfOneExactBundle(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := Scope{Extension: "words", Hash: "sha256:old", Tool: "extension_words_count"}
	if err := store.Grant(old); err != nil {
		t.Fatal(err)
	}
	current := Scope{Extension: "words", Hash: "sha256:new", Tool: "extension_words_count"}
	other := Scope{Extension: "notes", Hash: "sha256:n", Tool: "extension_notes_add"}
	for _, scope := range []Scope{current, other} {
		if err := store.Grant(scope); err != nil {
			t.Fatal(err)
		}
	}
	policy, err := store.Get()
	if err != nil {
		t.Fatal(err)
	}
	if policy.Allows(old) || !policy.Allows(current) || !policy.Allows(other) || len(policy.Grants) != 2 {
		t.Fatal("a changed bundle kept its old grant", policy)
	}
	if policy.Allows(Scope{Extension: "words", Hash: "sha256:new", Tool: "extension_words_other"}) {
		t.Fatal("a grant widened to another tool")
	}
	if err := store.RevokeExtension("words"); err != nil {
		t.Fatal(err)
	}
	if policy, _ := store.Get(); policy.Allows(current) || !policy.Allows(other) {
		t.Fatal("revocation", policy)
	}
	if err := store.Grant(Scope{Extension: "words"}); err == nil {
		t.Fatal("accepted an incomplete scope")
	}
}

func TestFailureLogKeepsRecentFailuresPerExtension(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxFailures+5; i++ {
		if err := store.RecordFailure(Failure{Extension: "a", Tool: "t", Error: strings.Repeat("x", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.RecordFailure(Failure{Extension: "b", Tool: "t", Error: "boom", Arguments: strings.Repeat("y", 2000)}); err != nil {
		t.Fatal(err)
	}
	a, _ := store.Failures("a")
	b, _ := store.Failures("b")
	if len(a) != maxFailures || len(a[0].Error) != maxFailures+4 || len(b) != 1 || len(b[0].Arguments) > maxFailureArgText+4 {
		t.Fatal(len(a), len(b))
	}
	if err := store.ClearFailures("a"); err != nil {
		t.Fatal(err)
	}
	if a, _ := store.Failures("a"); len(a) != 0 {
		t.Fatal("clear")
	}
	if b, _ := store.Failures("b"); len(b) != 1 {
		t.Fatal("clear removed another extension's failures")
	}
	scope := Scope{Extension: "a", Hash: "h", Tool: "t"}
	store.Grant(scope)
	if err := store.RevokeTool(scope); err != nil {
		t.Fatal(err)
	}
	if policy, _ := store.Get(); policy.Allows(scope) {
		t.Fatal("revoke tool")
	}
}
