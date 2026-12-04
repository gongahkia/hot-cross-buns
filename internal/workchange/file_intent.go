package workchange

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
)

type FileIntent struct {
	Path     string `json:"path"`
	Before   string `json:"before,omitempty"`
	Intended string `json:"intended"`
}

// PrepareFile retains the exact versions immediately before a live mutation.
// Recovery can compare the current version without reapplying the write.
func (op *Operation) PrepareFile(path, before, intended string) error {
	if op == nil {
		return nil
	}
	op.mu.Lock()
	defer op.mu.Unlock()
	op.record.Intent = &FileIntent{Path: path, Before: before, Intended: intended}
	if err := op.save(); err != nil {
		return errors.New("could not retain the live edit receipt before writing")
	}
	return nil
}

// ReconcileFile reads only the recorder's own conversation journal. The
// caller must obtain a fresh version under the current filesystem grant.
func (r Recorder) ReconcileFile(path, version string) string {
	if !r.Enabled() {
		return "no_record"
	}
	entries, err := os.ReadDir(r.root.Path())
	if err != nil {
		return "unknown"
	}
	for _, entry := range slices.Backward(entries) {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".index.json") {
			continue
		}
		data, err := r.root.ReadRegularFile(entry.Name(), maxRecord)
		var record record
		if err != nil || json.Unmarshal(data, &record) != nil || record.Intent == nil || record.Intent.Path != path {
			continue
		}
		switch {
		case version == record.Intent.Intended:
			return "verified"
		case version == record.Intent.Before && record.State != "committed":
			return "not_applied"
		default:
			return "changed_since_intent"
		}
	}
	return "no_record"
}
