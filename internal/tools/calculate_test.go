package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestExactCalculationUsesOffsetsBoundariesAndDecimalOperands(t *testing.T) {
	for _, tc := range []struct{ args, want string }{
		{`{"operation":"overlap","start":"2030-03-14T18:00:00+08:00","other_start":"2030-03-14T09:45:00Z","other_end":"2030-03-14T10:30:00Z"}`, `"overlaps":true`},
		{`{"operation":"overlap","start":"2030-03-14T18:30:00+08:00","end":"2030-03-14T19:00:00+08:00","other_start":"2030-03-14T09:45:00Z","other_end":"2030-03-14T10:30:00Z"}`, `"overlaps":false`},
		{`{"operation":"overlap","start":"2030-03-14T18:00:00+08:00","other_start":"2030-03-14T16:00:00+08:00","other_end":"2030-03-14T16:45:00+08:00"}`, `"overlaps":false`},
		{`{"operation":"shift","start":"2030-03-14T17:14:00+08:00","minutes":20}`, `"result":"2030-03-14T17:34:00+08:00"`},
		{`{"operation":"sum","values":["42.50","-5.00","18.75"]}`, `"total":"56.25"`},
	} {
		result, err := (Calculate{}).Execute(context.Background(), json.RawMessage(tc.args))
		if err != nil || !strings.Contains(result.Content, tc.want) {
			t.Fatalf("%s => %s (%v), expected %s", tc.args, result.Content, err, tc.want)
		}
	}
}

func TestExactCalculationRejectsAssumedDatesAndUnusedOperands(t *testing.T) {
	for _, args := range []string{
		`{"operation":"overlap","start":"18:00","other_start":"17:45","other_end":"18:30"}`,
		`{"operation":"overlap","start":"2030-03-14T17:15:00Z","other_start":"2030-03-14T17:30:00Z","other_end":"2030-03-14T17:00:00Z"}`,
		`{"operation":"sum","values":["42.50","$5"]}`,
		`{"operation":"sum","values":["42.50"],"minutes":9}`,
		`{"operation":"shift","start":"2030-03-14T17:14:00Z","minutes":999999}`,
	} {
		if _, err := (Calculate{}).Execute(context.Background(), json.RawMessage(args)); err == nil {
			t.Fatalf("invalid inputs accepted: %s", args)
		}
	}
}
