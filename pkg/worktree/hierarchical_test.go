package worktree_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeHierarchicalFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestCreateHierarchicalSafety(t *testing.T) {
	tests := []struct {
		name   string
		branch string
		file   string
	}{
		{"non-empty ghost", "ghost", "work/ghost/keep.txt"},
		{"regular file", "file", "work/file"},
		{"parent worktree", "parent/child", "work/parent/.git"},
		{"parent state", "stateparent/child", "work/stateparent.state.yaml"},
		{"traversal", "../outside", "outside/keep.txt"},
	}
	for _, dry := range []bool{false, true} {
		for _, tc := range tests {
			name := tc.name
			if dry {
				name += " dry-run"
			}
			t.Run(name, func(t *testing.T) {
				m := newTestManager(t, dry)
				p := filepath.Join(m.RepoRoot, filepath.FromSlash(tc.file))
				writeHierarchicalFile(t, p, "keep")
				require.Error(t, m.Create(tc.branch))
				b, err := os.ReadFile(p)
				require.NoError(t, err)
				assert.Equal(t, "keep", string(b))
				assert.Empty(t, m.CmdRunner.Recorder.Records())
			})
		}
	}
}

func TestFindNestedWorktreesHierarchical(t *testing.T) {
	m := newTestManager(t, true)
	base := filepath.Join(m.Path("parent"), "work")
	writeHierarchicalFile(t, filepath.Join(base, "flat", ".git"), "gitdir: x")
	writeHierarchicalFile(t, filepath.Join(base, "a", "b", "c", ".git"), "gitdir: x")
	writeHierarchicalFile(t, filepath.Join(base, "a", "b", "c", "work", "deeper", ".git"), "gitdir: x")
	writeHierarchicalFile(t, filepath.Join(base, "a", "ghost", "file"), "x")
	assert.Equal(t, []string{"a/b/c", "flat"}, m.FindNestedWorktrees("parent"))
}
