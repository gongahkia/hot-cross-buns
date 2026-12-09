package approvalgrant

import (
	"testing"
	"time"
)

func TestAlwaysAllowIsRememberedCountedAndRevocable(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for want := 1; want <= SuggestAfter; want++ {
		if got, err := s.NoteOnce("command", "git\x00status", now); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	if s.Allows("command", "git\x00status") {
		t.Fatal("allow once must not grant")
	}
	if err := s.Add("command", "git\x00status", "Run `git status` without asking", now); err != nil {
		t.Fatal(err)
	}
	if !s.Allows("command", "git\x00status") || s.Allows("command", "git\x00push") || s.Repeats("command", "git\x00status") != 0 {
		t.Fatal("grant must cover only its exact scope and clear its tally")
	}
	if list, _ := s.List(); len(list) != 1 {
		t.Fatal(list)
	}
	if err := s.Revoke("command", "git\x00status"); err != nil || s.Allows("command", "git\x00status") {
		t.Fatal("revoke", err)
	}
	if err := s.Revoke("command", "git\x00status"); err == nil {
		t.Fatal("second revoke should report a stale rule")
	}
}
