package action_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/axsh/tokotachi/pkg/action"
	"github.com/axsh/tokotachi/pkg/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeleteHierarchicalChildFailureKeepsParent(t *testing.T) {
	for _, depth := range []int{0, 10} {
		env := newTestEnv(t)
		parent := env.WM.Path("parent")
		child := filepath.Join(parent, "work", "child", "nested")
		require.NoError(t, os.MkdirAll(child, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(parent, ".git"), []byte("gitdir: x"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(child, ".git"), []byte("gitdir: x"), 0o644))
		setupStateFile(t, parent, "child/nested", map[string]state.FeatureState{
			"f": {Status: state.StatusActive},
		})

		err := env.Runner.Delete(action.DeleteOptions{
			Branch: "parent", RepoRoot: env.RepoRoot, ProjectName: "test", Depth: depth, Yes: true,
		}, env.WM)
		require.Error(t, err)
		assert.DirExists(t, parent)
		assert.DirExists(t, child)
		assert.False(t, hasRecordContaining(env.Recorder.Records(), "worktree remove"))
	}
}
