package memory

import (
	"testing"
	"time"
)

func TestUpkeepArchivesDuplicatesAndLongExpiredMemoriesRestorably(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	clock := start
	store.now = func() time.Time { return clock }
	first, err := store.Add("preference", "Prefers short replies.", "", "chat", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Hour)
	second, err := store.Add("preference", "prefers   SHORT replies", "", "chat", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	different, err := store.Add("preference", "Prefers long replies.", "", "chat", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	expiring, err := store.Add("fact", "Trip to Osaka next week.", "", "chat", clock.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(24*time.Hour + ExpiredGrace - time.Minute)
	report, err := store.Upkeep()
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Duplicates) != 1 || report.Duplicates[0] != first.ID || len(report.Expired) != 0 {
		t.Fatalf("first pass: %+v (newest duplicate %s should stay)", report, second.ID)
	}
	clock = clock.Add(2 * time.Minute)
	report, err = store.Upkeep()
	if err != nil || len(report.Expired) != 1 || report.Expired[0] != expiring.ID || len(report.Duplicates) != 0 {
		t.Fatalf("second pass: %+v %v", report, err)
	}
	for _, id := range []string{second.ID, different.ID} {
		if _, err := store.Load(id); err != nil {
			t.Fatalf("kept memory %s is gone: %v", id, err)
		}
	}
	archived, err := store.ArchivedMemories()
	if err != nil || len(archived) != 2 {
		t.Fatalf("archive: %d %v", len(archived), err)
	}
	if err := store.RestoreArchived(first.ID); err != nil {
		t.Fatal(err)
	}
	if restored, err := store.Load(first.ID); err != nil || restored.Text != "Prefers short replies." {
		t.Fatalf("restore: %+v %v", restored, err)
	}
	if err := store.RestoreArchived(first.ID); err == nil {
		t.Fatal("restoring twice should fail")
	}
}
