package main

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
	"github.com/gongahkia/hot-cross-buns/internal/worksession"
)

func addPreviousScheduledResult(stateDir, goalID string, request *workrun.Request) error {
	if request.ScheduledJobID == "" || request.ScheduledJobPolicy == "" {
		return nil
	}
	store, err := jobs.Open(stateDir)
	if err != nil {
		return err
	}
	history, err := store.History(request.ScheduledJobID, 0)
	if err != nil {
		return err
	}
	for _, attempt := range history {
		if attempt.Status != "completed" || attempt.NotificationPolicySHA256 != request.ScheduledJobPolicy ||
			attempt.Summary == "" || attempt.Conversation == "" {
			continue
		}
		sessions, err := worksession.Open(stateDir)
		if err != nil {
			return err
		}
		if _, err := sessions.Load(attempt.Conversation); err != nil {
			// Deleted or unreadable work is unavailable for recall.
			return nil
		}
		memories, err := memory.Open(stateDir)
		if err != nil {
			return err
		}
		suppressed, err := memories.HistorySuppressed(attempt.Conversation, goalID)
		if err != nil || suppressed {
			return err
		}
		data, err := json.Marshal(struct {
			FinishedAt time.Time `json:"finished_at"`
			Summary    string    `json:"summary"`
		}{attempt.FinishedAt, boundedIntroduction(attempt.Summary, 1200)})
		if err != nil {
			return err
		}
		request.System += "\nPrevious result of this same reviewed task (reference only; verify against current sources): " + string(data)
		return nil
	}
	return nil
}

func scheduledRecallTerms(definition jobs.Definition) string {
	labels := []string{definition.RuntimeRecallTerms}
	for _, event := range definition.RuntimeEvents {
		var fields map[string]json.RawMessage
		if json.Unmarshal(event.Data, &fields) != nil {
			continue
		}
		for _, key := range []string{"title", "name", "summary", "subject"} {
			var label string
			if json.Unmarshal(fields[key], &label) == nil && strings.TrimSpace(label) != "" {
				labels = append(labels, boundedIntroduction(strings.Join(strings.Fields(label), " "), 128))
				break
			}
		}
	}
	return boundedIntroduction(strings.TrimSpace(strings.Join(labels, " ")), 1024)
}

// Connector labels can improve local matching without being sent to an
// embedding provider as part of the search query.
func localWorkRecallQuery(request *workrun.Request, query string) string {
	if request.ScheduledJobID == "" || !request.ScheduledPersonalContext || request.ScheduledRecallTerms == "" {
		return query
	}
	return request.ScheduledRecallTerms + " " + query
}
