package workrun

import (
	"strings"
	"testing"
)

func TestAlwaysAllowNeverCoversSendsControlOrDestructiveSettings(t *testing.T) {
	for _, c := range []struct {
		kind    string
		preview any
		ok      bool
	}{
		{"command", []string{"git", "status"}, true},
		{"connected_read", struct{ Connector, Operation string }{"gmail", "search_messages"}, true},
		{"web_access", WebAccessReview{Scope: "search", SearchProvider: "duckduckgo"}, true},
		{"app_change", map[string]any{"setting": "theme", "action": "set"}, true},
		{"app_change", map[string]any{"setting": "memory", "action": "forget"}, false},
		{"app_change", map[string]any{"setting": "memory", "action": "remember"}, false},
		{"app_change", map[string]any{"setting": "extension_setup", "action": "install"}, false},
		{"app_change", map[string]any{"setting": "connections", "action": "connect"}, false},
		{"action", map[string]any{"destination": "gmail"}, false},
		{"browser", []string{"open"}, false},
		{"desktop", []string{"click"}, false},
		{"command", []string{}, false},
	} {
		if _, _, ok := rememberScope(c.kind, c.preview); ok != c.ok {
			t.Errorf("%s %v: got %v", c.kind, c.preview, ok)
		}
	}
	a, _, _ := rememberScope("command", []string{"git", "status"})
	b, _, _ := rememberScope("command", []string{"git", "status", "--short"})
	if a == b {
		t.Fatal("command grants must be exact")
	}
}

func TestWebAccessRuleLabelShowsSiteNames(t *testing.T) {
	scope, label, ok := rememberScope("web_access", WebAccessReview{Scope: "fetch", Origins: []string{"https://www.gov.pt", "https://timeanddate.com"}})
	if !ok || label != "Allow web research on gov.pt, timeanddate.com without asking" {
		t.Fatalf("label = %q", label)
	}
	if !strings.Contains(scope, "https://www.gov.pt") {
		t.Fatalf("scope lost the exact origin: %q", scope)
	}
}
