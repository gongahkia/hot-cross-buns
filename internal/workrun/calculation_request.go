package workrun

import (
	"regexp"
	"slices"
	"strings"
)

var calculateDirective = regexp.MustCompile("(?i)(?:^|[.!?][ \\t]+)[ \\t]*(?:(?:please|(?:can|could|would)[ \\t]+you)[ \\t]+)?use[ \\t]+(?:the[ \\t]+calculate[ \\t]+tool\\b|`calculate`(?:[ \\t.!?]|$)|calculate[ \\t]+(?:tool|to|for)\\b)")
var overlapIntent = regexp.MustCompile(`(?i)\b(conflicts?|overlaps?|overlapping)\b`)

// RoutesToCalculation only handles a fresh directive for the read-only calculator.
// An active task can still receive the same words as steering or a correction.
func (r ConversationRequest) RoutesToCalculation() bool {
	return r.CanWork && !r.PlanFirst && r.ReplyToTaskID == "" && !slices.ContainsFunc(r.Tasks, func(task ConversationTask) bool {
		return task.CanGuide || task.CanStop || task.CanRevisePlan || task.CanReviewInputs || task.CanCorrectAction
	}) && RequestsCalculation(r.Text)
}

// RequestsCalculation recognizes explicit directives in the current message.
func RequestsCalculation(text string) bool {
	var fence string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(line, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:3]
			continue
		}
		if !strings.HasPrefix(line, ">") && calculateDirective.MatchString(line) {
			return true
		}
	}
	return false
}
