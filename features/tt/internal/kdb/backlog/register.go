package backlog

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/axsh/tokotachi/features/tt/internal/kdb/builtin"
	"github.com/axsh/tokotachi/features/tt/internal/kdb/paths"
)

// statusAdapter implements builtin.StatusRunner.
type statusAdapter struct{}

// pipelineAdapter implements builtin.PipelineRunner.
type pipelineAdapter struct{}

var registerOnce sync.Once

// Register wires the backlog runners into builtin so that `tt kdb-track`
// (status-all, systematize) and `tt kdb backlog` use this package.
// It is safe to call more than once.
func Register() {
	registerOnce.Do(func() {
		builtin.RegisterBacklog(statusAdapter{}, pipelineAdapter{})
	})
}

// Status returns the status-shaped JSON {"ok":true,"data":{...}}.
func (statusAdapter) Status(_ context.Context, p paths.Paths) (json.RawMessage, error) {
	fields, err := Ops{P: p}.Status()
	if err != nil {
		return nil, err
	}
	fields["ok"] = true
	return json.Marshal(fields)
}

// Pack writes the work store back to the corpus.
func (pipelineAdapter) Pack(_ context.Context, p paths.Paths) error {
	_, err := Ops{P: p}.Pack()
	return err
}
