package builtin

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/axsh/tokotachi/features/tt/internal/kdb/paths"
)

type fake struct{ calls []string }

func (f *fake) Status(context.Context, paths.Paths) (json.RawMessage, error) {
	return json.RawMessage(`{"ok":true}`), nil
}
func (f *fake) Pack(context.Context, paths.Paths) error { f.calls = append(f.calls, "pack"); return nil }

func TestIsBuiltin(t *testing.T) {
	assert.True(t, IsBuiltin("backlog"))
	assert.False(t, IsBuiltin("designdb"))
}

func TestNotRegistered(t *testing.T) {
	RegisterBacklog(nil, nil)
	assert.False(t, Registered())
	_, err := Status(context.Background(), paths.Paths{})
	assert.ErrorIs(t, err, ErrNotRegistered)
	assert.ErrorIs(t, Pack(context.Background(), paths.Paths{}), ErrNotRegistered)
}

func TestRegisteredOps(t *testing.T) {
	f := &fake{}
	RegisterBacklog(f, f)
	t.Cleanup(func() { RegisterBacklog(nil, nil) })
	require.True(t, Registered())

	ctx := context.Background()
	require.NoError(t, Op(ctx, "pack", paths.Paths{}))
	assert.Equal(t, []string{"pack"}, f.calls, "pack is the only builtin pipeline step")
	for _, removed := range []string{"distill", "dump", "merge"} {
		assert.Error(t, Op(ctx, removed, paths.Paths{}), "%s was removed", removed)
	}
	assert.Equal(t, []string{"pack"}, f.calls)
}
