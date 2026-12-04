package workchange

import (
	"context"
	"path/filepath"
	"testing"
)

func TestFileIntentCanBeReconciledWithoutReplayingMutation(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(t.TempDir(), "doc.txt")
	before, after := digest([]byte("before")), digest([]byte("after"))
	first := Open(root, "own", "run-first").Actor("worker", "Live file")
	op := first.Start("edit", path, nil)
	if err := op.PrepareFile(path, before, after); err != nil {
		t.Fatal(err)
	}
	reopened := Open(root, "own", "run-next")
	for version, want := range map[string]string{before: "not_applied", after: "verified", "different": "changed_since_intent"} {
		if got := reopened.ReconcileFile(path, version); got != want {
			t.Errorf("reconciliation = %q, want %q", got, want)
		}
	}
	op.Finish(context.Background(), nil, nil, false, nil)
	if got := reopened.ReconcileFile(path, before); got != "changed_since_intent" {
		t.Fatalf("reverted committed edit was treated as not attempted: %q", got)
	}
	if got := Open(root, "other", "run-later").ReconcileFile(path, after); got != "no_record" {
		t.Fatal("cross-conversation receipt leaked", got)
	}
}
