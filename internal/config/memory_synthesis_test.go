package config

import "testing"

func TestMemorySynthesisDefaultsAutomaticAndExplicitOffSurvives(t *testing.T) {
	if (DesktopSettings{}).SynthesisMode() != "auto" {
		t.Fatal("default is not automatic")
	}
	s, e := New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Update(func(settings *Settings) error { settings.Desktop.MemorySynthesis = "off"; return nil }); e != nil {
		t.Fatal(e)
	}
	next, e := s.Load()
	if e != nil || next.Desktop.SynthesisMode() != "off" {
		t.Fatal("opt-out lost", next, e)
	}
	if e = (DesktopSettings{MemorySynthesis: "unknown"}).Validate(); e == nil {
		t.Fatal("invalid mode accepted")
	}
}
