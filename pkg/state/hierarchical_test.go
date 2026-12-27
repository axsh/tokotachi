package state_test

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/axsh/tokotachi/pkg/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScanStateFilesHierarchical(t *testing.T) {
	root := t.TempDir()
	got, err := state.ScanStateFiles(root)
	require.NoError(t, err)
	assert.Empty(t, got)

	write := func(rel, content string) {
		p := filepath.Join(root, "work", filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	}
	write("flat.state.yaml", "branch: flat\n")
	write("feature/team/foo.state.yaml", "branch: feature/team/foo\n")
	write("feature/team/foo/.git", "gitdir: x\n")
	write("feature/team/foo/work/inner.state.yaml", "branch: inner\n")
	write("feature/broken.state.yaml", "branch: [\n")
	write("feature/notes.txt", "not state\n")

	got, err = state.ScanStateFiles(root)
	require.NoError(t, err)
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	assert.Equal(t, []string{"feature/team/foo", "flat"}, keys)
	assert.Equal(t, "feature/team/foo", got["feature/team/foo"].Branch)
}
