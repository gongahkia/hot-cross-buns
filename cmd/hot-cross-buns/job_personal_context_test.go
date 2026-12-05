package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
	"github.com/gongahkia/hot-cross-buns/internal/memory"
	"github.com/gongahkia/hot-cross-buns/internal/workrun"
)

func TestScheduledWorkUsesReviewedPersonalContext(t *testing.T) {
	c := followupControllerForTest(t)
	value := map[string]any{"action": "create", "title": "Prepare for my next appointment", "prompt": "Prepare a short brief", "cron": "*/5 * * * *", "personal_context": true}
	mutation, err := c.Prepare(context.Background(), scheduleToolChange(c, value))
	if err != nil || !mutation.Review || mutation.ScheduleReview == nil || !strings.Contains(strings.Join(mutation.ScheduleReview.Lines, "\n"), "Personal context:") {
		t.Fatalf("personal context was not reviewed: %+v, %v", mutation, err)
	}
	definition := requireSchedule(t, c, value, "once")
	store, err := jobs.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := store.Begin(definition, time.Now().Add(-5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	prior.Status, prior.Conversation, prior.FinishedAt = "completed", c.request.ConversationID, time.Now()
	prior.Summary = "Previously waiting on a signed estimate."
	prior.NotificationPolicySHA256, _ = definition.CheckPolicyDigest()
	if err := store.Record(prior); err != nil {
		t.Fatal(err)
	}
	memories, err := memory.Open(c.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	for kind, text := range map[string]string{"preference": "Place open decisions first.", "fact": "Lantern roadmap has a June checkpoint."} {
		if _, err := memories.Add(kind, text, "", "", time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	definition.RuntimeRecallTerms = "Lantern roadmap"
	model := &workScriptedModel{turns: []agent.Turn{{Text: "The estimate is still open. Confirm the dates."}}}
	service := workrun.Service{Executor: workrun.Executor{Model: model, StateDir: c.stateDir}}
	_, err = runJobProcessWith(context.Background(), definition, c.stateDir, func(ctx context.Context, _, _, _ string, request workrun.Request) (workrun.Outcome, error) {
		for _, apply := range []func(string, *workrun.Request) error{applyMemoryContext, applyNoteContext, applyKnowledgeSelection} {
			if err := apply(c.stateDir, &request); err != nil {
				return workrun.Outcome{}, err
			}
		}
		return service.Execute(ctx, request)
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(model.requests)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Previously waiting on a signed estimate", "Lantern roadmap has a June checkpoint", "Place open decisions first"} {
		if !strings.Contains(string(payload), expected) {
			t.Fatalf("missing scheduled context %q", expected)
		}
	}
	definition.Objective = "Check an unrelated responsibility"
	changed, err := preparedJobWorkRequest(definition, c.stateDir)
	if err != nil || strings.Contains(changed.System, prior.Summary) {
		t.Fatalf("previous result crossed changed review scope: %v", err)
	}
	definition.PersonalContext = false
	ordinary := jobWorkRequest(definition)
	if ordinary.ScheduledPersonalContext || ordinary.ScheduledRecallTerms != "" {
		t.Fatal("opt-out retained personal context")
	}
}
