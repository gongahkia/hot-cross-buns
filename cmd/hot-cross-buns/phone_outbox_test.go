package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/inbox"
)

// A delivered job update reaches the phone outbox once, even when the desktop
// notification fails and is retried, and the file keeps only recent updates.
func TestJobNotificationWritesThePhoneOutboxOnce(t *testing.T) {
	state := t.TempDir()
	store, _ := inbox.Open(state)
	entry, err := store.Add(inbox.Entry{Kind: "job", Title: "Morning brief", Summary: strings.Repeat("é", 300), Status: "completed", OriginConversationID: "chat-1"})
	if err != nil {
		t.Fatal(err)
	}
	failing := func(context.Context, string, inbox.Entry) error { return errors.New("no desktop") }
	if err := sendJobNotification(context.Background(), state, entry.ID, time.Now(), failing); err == nil {
		t.Fatal("failed desktop delivery accepted")
	}
	retryJobNotifications(context.Background(), state, time.Now().Add(time.Hour), func(context.Context, string, inbox.Entry) error { return nil })
	read := func() phoneOutbox {
		data, err := os.ReadFile(filepath.Join(state, "hot-cross-buns", phoneOutboxFile))
		if err != nil {
			t.Fatal(err)
		}
		var outbox phoneOutbox
		if err := json.Unmarshal(data, &outbox); err != nil {
			t.Fatal(err)
		}
		return outbox
	}
	outbox := read()
	if len(outbox.Items) != 1 || outbox.Items[0].ID != entry.ID || outbox.Items[0].Seq != 1 || outbox.Items[0].Conversation != "chat-1" {
		t.Fatalf("outbox = %+v", outbox)
	}
	if body := outbox.Items[0].Body; len(body) > 243 || !strings.HasSuffix(body, "…") || !strings.HasPrefix(body, "é") {
		t.Fatalf("body not bounded on a character boundary: %q", body)
	}
	for i := 0; i < phoneOutboxLimit+5; i++ {
		if err := recordPhoneUpdate(state, inbox.Entry{ID: "extra-" + string(rune('a'+i%26)) + strings.Repeat("x", i), Title: "Extra"}); err != nil {
			t.Fatal(err)
		}
	}
	outbox = read()
	if len(outbox.Items) != phoneOutboxLimit || outbox.Items[len(outbox.Items)-1].Seq != outbox.Next-1 || outbox.Next != phoneOutboxLimit+7 {
		t.Fatalf("outbox not trimmed to recent updates: %d items, next %d", len(outbox.Items), outbox.Next)
	}
}
