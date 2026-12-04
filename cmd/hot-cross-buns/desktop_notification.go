package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/hostproc"
	"github.com/gongahkia/hot-cross-buns/internal/inbox"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

type desktopSender func(context.Context, string, inbox.Entry) error

func sendJobNotification(ctx context.Context, stateDir, id string, now time.Time, send desktopSender) error {
	if send == nil {
		return errors.New("desktop sender unavailable")
	}
	store, err := inbox.Open(stateDir)
	if err != nil {
		return err
	}
	_, err = store.SendDesktopNotification(id, now, func(e inbox.Entry) error {
		bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return send(bounded, stateDir, e)
	})
	return err
}

// Retry only deliveries already admitted, never every old unread inbox entry.
// Recheck quiet hours and mute policy on every pass. The delivery store also
// rechecks read/resolved state and limits attempts across supervisor restarts.
func retryJobNotifications(ctx context.Context, stateDir string, now time.Time, send desktopSender) {
	store, err := inbox.Open(stateDir)
	if err != nil {
		return
	}
	entries, err := store.List(true, 0)
	if err != nil {
		return
	}
	attempts := 0
	for _, entry := range entries {
		if ctx.Err() != nil || attempts == 4 {
			return
		}
		if !entry.DesktopRetryDue(now) || !goalAllowsDesktopNotification(stateDir, entry.GoalID, now, entry.Urgent) {
			continue
		}
		attempts++
		_ = sendJobNotification(ctx, stateDir, entry.ID, now, send)
	}
}

func desktopNotificationCommand(platform, title, body string) (string, []string, error) {
	switch platform {
	case "darwin":
		// Source is constant. Untrusted model/source text is passed as argv so it
		// cannot end a quoted literal and execute AppleScript commands.
		return "osascript", []string{"-e", "on run argv\ndisplay notification (item 1 of argv) with title (item 2 of argv)\nend run", "--", body, "Hot Cross Buns: " + title}, nil
	case "linux":
		return "notify-send", []string{"--", "Hot Cross Buns: " + title, body}, nil
	default:
		return "", nil, errors.New("desktop notifications are unavailable on this platform")
	}
}

func desktopNotification(ctx context.Context, stateDir string, entry inbox.Entry) error {
	if runtime.GOOS == "darwin" {
		if executable, err := os.Executable(); err == nil {
			helper := filepath.Join(filepath.Dir(executable), "HCBNotifications.app", "Contents", "MacOS", "hcb-notifications")
			if info, err := os.Stat(helper); err == nil && info.Mode().IsRegular() {
				path := filepath.Join(stateDir, "hot-cross-buns", "notification-web.json")
				root, err := workspace.Open(filepath.Dir(path))
				if err == nil {
					_, err = root.ReadRegularFile(filepath.Base(path), 8192)
					if err == nil {
						request, err := json.Marshal(map[string]string{"title": entry.Title, "body": entry.Summary, "path": path, "kind": "update", "id": entry.ID})
						if err != nil {
							return err
						}
						command := hostproc.CommandContext(ctx, helper, "--deliver")
						command.Stdin = bytes.NewReader(request)
						command.WaitDelay = time.Second
						return command.Run()
					}
				}
			}
		}
	}
	name, args, err := desktopNotificationCommand(runtime.GOOS, entry.Title, entry.Summary)
	if err != nil {
		return err
	}
	command := hostproc.CommandContext(ctx, name, args...)
	command.WaitDelay = time.Second
	return command.Run()
}
