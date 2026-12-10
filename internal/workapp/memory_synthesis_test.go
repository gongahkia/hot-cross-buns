package workapp

import (
	"errors"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestMemorySynthesisControlsChangeOnlySynthesisAndExplainProviderUsage(t *testing.T) {
	mode := "auto"
	m := New(Config{ConfigureMemorySynthesis: func(next string) error { mode = next; return nil }})
	m.section = "memory"
	m.recall = RecallStatus{State: "Available", MemorySynthesisMode: "auto", MemorySynthesisDetail: "40 items or 32 KiB", LearnFromChats: true, ReferToChats: true}
	next, _ := m.updateRecallKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	if mode != "off" || !m.recall.LearnFromChats || !m.recall.ReferToChats {
		t.Fatal("toggle changed other privacy settings", mode, m.recall)
	}
	next, _ = m.updateRecallKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	m = next.(Model)
	if mode != "review" {
		t.Fatal("review mode not selectable")
	}
	next, _ = m.updateRecallKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	m = next.(Model)
	if mode != "auto" {
		t.Fatal("auto mode not selectable")
	}
	panel := m.recallPanel()
	text := ""
	for _, b := range panel.Blocks {
		text += strings.Join(b.Lines, " ")
	}
	if !strings.Contains(text, "cloud chat model reads these memories remotely") || !strings.Contains(text, "40 items") || !strings.Contains(text, "original memories stay") {
		t.Fatal("processing or preservation explanation missing", text)
	}
	m.config.ConfigureMemorySynthesis = func(string) error { return errors.New("failed write") }
	next, _ = m.updateRecallKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	if m.recall.MemorySynthesisMode != "auto" {
		t.Fatal("failed setting was shown as saved")
	}
}
