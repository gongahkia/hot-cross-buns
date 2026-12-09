package workrun

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/action"
	"github.com/gongahkia/hot-cross-buns/internal/agent"
	"github.com/gongahkia/hot-cross-buns/internal/artifact"
	"github.com/gongahkia/hot-cross-buns/internal/privatefs"
	"github.com/gongahkia/hot-cross-buns/internal/projectcapture"
	"github.com/gongahkia/hot-cross-buns/internal/snapshot"
	"github.com/gongahkia/hot-cross-buns/internal/telemetry"
	"github.com/gongahkia/hot-cross-buns/internal/workhistory"
	"github.com/gongahkia/hot-cross-buns/internal/workspace"
)

// SavedWork is the host's binding from one admitted request to its Work run.
type SavedWork struct {
	RequestedAt                                                     time.Time
	SourceRefreshRequired                                           bool
	FilePolicyRevision                                              uint64
	Run, Conversation, Request, Source, Snapshot, Parent, Workspace string
	Scope, Objective, Policy, DecisionOrigin, DecisionReason        string
	Mode                                                            action.Mode
	WorkerProvider                                                  string
	Contract                                                        artifact.Contract
	Project                                                         *projectcapture.Bundle
}

func checkpointDirectory(state string) string {
	return filepath.Join(state, "hot-cross-buns", "checkpoints")
}
func resumeFilename(request string) string { return "work-" + request + ".json" }
func validRequestIdentity(id string) bool {
	value, err := hex.DecodeString(id)
	return err == nil && len(value) == 16 && strings.ToLower(id) == id
}

// SameSource reports whether a chat's folder is the one a checkpoint saved.
// Checkpoints store the symlink-resolved path from the source snapshot, while
// an older chat may store the path as given (macOS /var is /private/var), so
// a resolvable path that matches after resolution is the same folder. A path
// that cannot be resolved never matches by resolution; identical paths,
// including two empty ones, match as before.
func SameSource(chat, saved string) bool {
	if chat == saved {
		return true
	}
	if chat == "" || saved == "" {
		return false
	}
	resolved, err := filepath.EvalSymlinks(chat)
	return err == nil && resolved == saved
}

// samePath reports whether two existing paths name the same directory once
// symlinks are resolved: the state folder may be reached through /var while
// an opened Work reports /private/var.
func samePath(a, b string) bool {
	if a == b {
		return a != ""
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

func ReadSavedWork(state, conversation, request string) (SavedWork, agent.RunCheckpoint, error) {
	var saved SavedWork
	if state == "" || conversation == "" || !validRequestIdentity(request) {
		return saved, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	dir := checkpointDirectory(state)
	if privatefs.Check(dir) != nil {
		return saved, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	root, err := workspace.Open(dir)
	if err != nil {
		return saved, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	raw, err := root.ReadRegularFile(resumeFilename(request), 256<<10)
	if err != nil || json.Unmarshal(raw, &saved) != nil || saved.Request != request || saved.Conversation != conversation ||
		!validInteractionRunID(saved.Run) || saved.Scope == "" {
		return SavedWork{}, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	checkpoint, err := agent.ReadCheckpointCandidate(dir, saved.Run, true)
	if err != nil || len(checkpoint.HostState) == 0 || checkpoint.Deadline.IsZero() {
		return SavedWork{}, agent.RunCheckpoint{}, agent.ErrCheckpoint
	}
	return saved, checkpoint, nil
}

func resumeEligible(request Request, team bool) bool {
	return request.ForegroundApp && validRequestIdentity(request.UserRequestID) && request.ResumeScope != "" &&
		(request.Mode == action.Inspect || request.Mode == action.Draft) && request.Contract.ExternalActions != action.Approve &&
		!team && request.Budget.Parent == nil && request.TaskPlan == nil && !request.RequireCode && request.ScheduledJobID == "" &&
		request.GoalID == "" && request.BrowserSession == "" && request.DesktopSession == "" && request.ReplyToUpdateID == "" &&
		len(request.Images)+len(request.Attachments)+len(request.OriginalFiles)+len(request.ConnectorIDs)+len(request.WebOrigins) == 0
}

func saveWorkBoundary(request Request, work workspace.Work, source snapshot.Manifest, policy string, sourceRefreshRequired bool) error {
	dir := checkpointDirectory(request.StateDir)
	if err := privatefs.MkdirAll(dir); err != nil {
		return err
	}
	if err := privatefs.Check(dir); err != nil {
		return err
	}
	root, err := workspace.Open(dir)
	if err != nil {
		return err
	}
	value := SavedWork{Run: request.RunID, Conversation: request.ConversationID, Request: request.UserRequestID, Source: source.SourcePath,
		Snapshot: source.ID, Parent: request.ParentRevisionID, Workspace: work.Path, Scope: request.ResumeScope, Objective: request.Objective, Policy: policy,
		Mode: request.Mode, WorkerProvider: request.workerProvider, Contract: request.Contract, Project: request.Project, RequestedAt: request.RequestedAt, SourceRefreshRequired: sourceRefreshRequired, FilePolicyRevision: request.resumeFilePolicy, DecisionOrigin: request.DecisionOrigin, DecisionReason: request.DecisionReason}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return root.WriteRegularFileAtomic(resumeFilename(request.UserRequestID), raw, 256<<10)
}

func reopenSavedWork(request Request, s SavedWork, source snapshot.Manifest) (workspace.Work, error) {
	work, err := workspace.OpenWork(s.Workspace)
	if err != nil || work.ID != request.RunID || !samePath(work.Source.Path(), source.Materialized) || !samePath(work.Path, s.Workspace) ||
		work.Output.Path() != filepath.Join(work.Path, "output") || work.Scratch.Path() != filepath.Join(work.Path, "scratch") {
		return workspace.Work{}, agent.ErrCheckpoint
	}
	if _, err := os.Lstat(work.ManifestPath); !errors.Is(err, os.ErrNotExist) {
		return workspace.Work{}, agent.ErrCheckpoint
	}
	return work, nil
}

func validateSavedHistory(record workhistory.Record, saved SavedWork, request Request, policy string) error {
	switch {
	case record.ID != saved.Run || record.Status != workhistory.Running || record.ConversationID != request.ConversationID:
		return fmt.Errorf("%w: the original Work record is no longer open", agent.ErrCheckpoint)
	case record.PolicySHA256 != policy || saved.Policy != policy || saved.Scope != request.ResumeScope ||
		saved.FilePolicyRevision != request.resumeFilePolicy:
		return fmt.Errorf("%w: the original processing or permissions changed", agent.ErrCheckpoint)
	case saved.Objective != request.Objective || !SameSource(request.SourcePath, saved.Source) || saved.Mode != request.Mode:
		return fmt.Errorf("%w: the original request changed", agent.ErrCheckpoint)
	}
	return nil
}

type resumeEvidence struct {
	Renderers []artifact.RendererEvidence
	Spans     []telemetry.Span
	Staged    bool
	Entries   []artifact.Evidence
	Used      map[string]string
	Output    map[string]string
}

type workResumeBoundary struct {
	renderers map[string]artifact.RendererEvidence
	stateMu   *sync.Mutex
	trace     *telemetry.Trace
	staged    bool
	catalog   *evidenceCatalog
	contract  artifact.Contract
	safe      bool
	dirty     bool
	output    map[string]string
}

func (b *workResumeBoundary) observe(call agent.ToolCall) {
	switch call.Name {
	case "discover_tools", "read_file", "list_files", "search_files", "read_evidence", "list_evidence", "inspect_table", "extract_document", "artifact_status":
		var paths struct{ Path, Source string }
		_ = json.Unmarshal(call.Arguments, &paths)
		for _, value := range []string{paths.Path, paths.Source} {
			if value == "previous" || strings.HasPrefix(value, "previous/") {
				b.safe = false
			}
		}
	case "write_artifact", "write_json_artifact", "write_table_artifact":
		b.dirty, b.staged = true, true
	case "work_write_document":
		var input struct {
			TemplatePath string `json:"template_path"`
		}
		if json.Unmarshal(call.Arguments, &input) != nil || input.TemplatePath != "" {
			b.safe = false
			return
		}
		b.dirty, b.staged = true, true
	default:
		// Effects outside the frozen/staged workspace can outlive the process
		// or need host state beyond the checkpoint.
		b.safe = false
	}
}

func (b *workResumeBoundary) capture() json.RawMessage {
	if !b.safe {
		return nil
	}
	if b.dirty {
		output, err := fileHashes(context.Background(), b.catalog.work.Output, 512, b.contract.MaxTotalBytes)
		if err != nil {
			b.safe = false
			return nil
		}
		b.output, b.dirty = output, false
	}
	entries := b.catalog.selected()
	if len(entries) > 256 {
		return nil
	}
	b.stateMu.Lock()
	var renderers []artifact.RendererEvidence
	for _, evidence := range rendererEvidence(b.renderers) {
		if b.output[evidence.Path] == evidence.ArtifactSHA256 {
			renderers = append(renderers, evidence)
		}
	}
	b.stateMu.Unlock()
	b.catalog.mu.Lock()
	defer b.catalog.mu.Unlock()
	raw, _ := json.Marshal(resumeEvidence{Entries: entries, Used: b.catalog.used, Output: b.output, Spans: b.trace.CheckpointSpans(), Staged: b.staged, Renderers: renderers})
	if len(raw) > 256<<10 {
		return nil
	}
	return raw
}

func (b *workResumeBoundary) restore(ctx context.Context, source snapshot.Manifest, checkpoint agent.RunCheckpoint) error {
	var state resumeEvidence
	if len(checkpoint.HostState) == 0 || json.Unmarshal(checkpoint.HostState, &state) != nil || len(state.Entries) > 256 ||
		state.Used == nil || state.Output == nil || len(state.Output) > 512 || len(state.Renderers) > 512 {
		return agent.ErrCheckpoint
	}
	expected := map[string]string{}
	for _, entry := range source.Entries {
		expected[entry.Path] = entry.SHA256
	}
	files, err := fileHashes(ctx, b.catalog.work.Source, source.Files, max(1, source.Bytes))
	if err != nil || !reflect.DeepEqual(files, expected) {
		return errors.New("frozen source changed")
	}
	actual, err := fileHashes(ctx, b.catalog.work.Output, 512, b.contract.MaxTotalBytes)
	if err != nil || !reflect.DeepEqual(actual, state.Output) {
		return errors.New("staged output changed")
	}
	for _, evidence := range state.Renderers {
		if actual[evidence.Path] == "" || actual[evidence.Path] != evidence.ArtifactSHA256 {
			return agent.ErrCheckpoint
		}
		b.renderers[evidence.Path] = evidence
	}
	for locator, digest := range state.Used {
		if !strings.HasPrefix(locator, "source/") || expected[strings.TrimPrefix(locator, "source/")] != digest {
			return agent.ErrCheckpoint
		}
	}
	for _, entry := range state.Entries {
		if !strings.HasPrefix(entry.SnapshotPath, "evidence/") {
			return agent.ErrCheckpoint
		}
		b.catalog.entries[entry.ID] = entry
		if _, _, err := b.catalog.read(entry.ID); err != nil {
			return errors.New("retained evidence changed")
		}
	}
	b.catalog.used = state.Used
	b.output, b.dirty, b.staged = actual, false, state.Staged
	b.trace.RestoreCheckpointSpans(state.Spans)
	return nil
}

func fileHashes(ctx context.Context, root workspace.Root, maxFiles int, maxBytes int64) (map[string]string, error) {
	files := map[string]string{}
	var observed int64
	err := filepath.WalkDir(root.Path(), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || len(files) >= maxFiles || info.Size() > maxBytes-observed {
			return fmt.Errorf("workspace exceeds the checkpoint file boundary")
		}
		name, err := filepath.Rel(root.Path(), path)
		if err != nil {
			return err
		}
		digest, err := root.SHA256RegularFile(name, max(1, info.Size()))
		if err != nil {
			return err
		}
		files[filepath.ToSlash(name)] = digest
		observed += info.Size()
		return nil
	})
	return files, err
}
