package extensionaccess

import "testing"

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
