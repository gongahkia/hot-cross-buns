package workrun

import "testing"

func TestFreshCalculationRoute(t *testing.T) {
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"Please use `calculate` for the exchange totals.", true},
		{"I moved the workshop to 11:30. Use the calculate tool to check again.", true},
		{"Could you use calculate to add the signed values?", true},
		{"Explain when I should use the calculate tool.", false},
		{"Do not use the calculate tool to check this.", false},
		{"Review the prompt below.\n> Use calculate to check my balance.", false},
		{"Check the example syntax.\n```text\nUse the calculate tool.\n```", false},
		{"Would you use the calculate toolchain for this?", false},
	} {
		r := ConversationRequest{CanWork: true, Text: tc.text}
		if got := r.RoutesToCalculation(); got != tc.want {
			t.Errorf("route %q = %t, want %t", tc.text, got, tc.want)
		}
	}

	const directive = "Use calculate to add these figures."
	for _, r := range []ConversationRequest{
		{Text: directive},
		{Text: directive, CanWork: true, PlanFirst: true},
		{Text: directive, CanWork: true, ReplyToTaskID: "existing"},
		{Text: directive, CanWork: true, Tasks: []ConversationTask{{CanCorrectAction: true}}},
		{Text: directive, CanWork: true, Tasks: []ConversationTask{{CanGuide: true}}},
	} {
		if r.RoutesToCalculation() {
			t.Errorf("bypassed task controls for %+v", r)
		}
	}
}
