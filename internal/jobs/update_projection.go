package jobs

import (
	"errors"
	"os"
	"path/filepath"
)

type UpdateProjection struct {
	Job     string `json:"job"`
	Attempt string `json:"attempt"`
}

func (s Store) updateProjectionPath(p UpdateProjection) (string, error) {
	if invalidID(p.Job) || invalidID(p.Attempt) {
		return "", errors.New("invalid scheduled update identity")
	}
	return filepath.Join(s.root, "pending-updates", p.Attempt+".json"), nil
}

// QueueUpdate writes a durable publication intent before the terminal result.
func (s Store) QueueUpdate(attempt Attempt) (UpdateProjection, error) {
	p := UpdateProjection{Job: attempt.JobID, Attempt: attempt.ID}
	path, err := s.updateProjectionPath(p)
	if err != nil {
		return p, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return p, err
	}
	return p, writeJSONExclusive(path, p)
}

func (s Store) PendingUpdates(limit int) ([]UpdateProjection, error) {
	dir := filepath.Join(s.root, "pending-updates")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pending []UpdateProjection
	for _, entry := range entries {
		if len(pending) >= limit {
			break
		}
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var p UpdateProjection
		if err := readJSON(filepath.Join(dir, entry.Name()), &p); err != nil {
			return nil, err
		}
		path, err := s.updateProjectionPath(p)
		if err != nil || filepath.Base(path) != entry.Name() {
			return nil, errors.New("invalid pending scheduled update")
		}
		pending = append(pending, p)
	}
	return pending, nil
}

func (s Store) UpdateResult(p UpdateProjection) (Definition, Attempt, error) {
	if _, err := s.updateProjectionPath(p); err != nil {
		return Definition{}, Attempt{}, err
	}
	directory := filepath.Join(s.root, "history", p.Job, p.Attempt)
	var started intent
	if err := readJSON(filepath.Join(directory, "intent.json"), &started); err != nil {
		return Definition{}, Attempt{}, err
	}
	var result Attempt
	if err := readJSON(filepath.Join(directory, "result.json"), &result); err != nil {
		return Definition{}, Attempt{}, err
	}
	digest, err := started.Definition.Digest()
	if err != nil || result.JobID != p.Job || result.ID != p.Attempt || started.Definition.ID != p.Job ||
		started.ExecutionID != p.Attempt || digest != started.DefinitionSHA256 || digest != result.DefinitionSHA256 {
		return Definition{}, Attempt{}, errors.New("scheduled update does not match the retained attempt")
	}
	return started.Definition, result, nil
}

func (s Store) AckUpdate(p UpdateProjection) error {
	path, err := s.updateProjectionPath(p)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
