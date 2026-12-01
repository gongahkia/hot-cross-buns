package tools

import (
	"context"
	"encoding/json"
	"testing"
)

func TestCalculateOverlapMatchesGeneralCalculator(t *testing.T) {
	for _, tc := range []struct {
		proposed, end string
		want          bool
	}{
		{"2033-02-12T17:00:00Z", "", true},
		{"2033-02-12T12:15-05:00", "", true},
		{"2033-02-12T12:30:00-05:00", "", false},
		{"2033-02-12T16:55:00Z", "2033-02-12T17:01:00Z", true},
		{"2033-02-12T16:55:00Z", "2033-02-12T17:00:00Z", false},
	} {
		const start, end = "2033-02-12T17:00:00Z", "2033-02-12T17:30:00Z"
		proposed := tc.proposed
		if tc.end != "" {
			proposed += "/" + tc.end
		}
		focused, _ := json.Marshal(map[string]string{"proposed": proposed, "reference_start": start, "reference_end": end})
		general, _ := json.Marshal(map[string]string{"operation": "overlap", "start": tc.proposed, "end": tc.end, "other_start": start, "other_end": end})
		actual, err := (CalculateOverlap{}).Execute(context.Background(), focused)
		expected, generalErr := (Calculate{}).Execute(context.Background(), general)
		var result struct {
			Result struct{ Overlaps bool }
		}
		if err != nil || generalErr != nil || actual.Content != expected.Content || json.Unmarshal([]byte(actual.Content), &result) != nil || result.Result.Overlaps != tc.want {
			t.Errorf("proposed %s: focused=%s (%v), general=%s (%v), want overlaps=%t", proposed, actual.Content, err, expected.Content, generalErr, tc.want)
		}
	}

	_, err := (CalculateOverlap{}).Execute(context.Background(), json.RawMessage(`{"proposed":"2033-02-12T17:00:00Z/","reference_start":"2033-02-12T17:00:00Z","reference_end":"2033-02-12T17:30:00Z"}`))
	if err == nil {
		t.Error("incomplete proposed interval was accepted as an instant")
	}
}
