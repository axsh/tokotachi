package tokotachi_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/axsh/tokotachi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientHierarchicalBranchSafety(t *testing.T) {
	root := t.TempDir()
	client := tokotachi.NewClient(root)
	client.DryRun = true
	client.Stdout = io.Discard
	client.Stderr = io.Discard

	keep := filepath.Join(root, "work", "feature", "child", "keep.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(keep), 0o755))
	require.NoError(t, os.WriteFile(keep, []byte("keep"), 0o644))

	require.Error(t, client.Create("feature", tokotachi.CreateOptions{}))
	require.Error(t, client.Create("../outside", tokotachi.CreateOptions{}))
	require.Error(t, client.Close("../outside", tokotachi.CloseOptions{Yes: true}))
	require.Error(t, client.Create("main", tokotachi.CreateOptions{}))
	b, err := os.ReadFile(keep)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(b))

	require.NoError(t, client.Create("feature/other", tokotachi.CreateOptions{}))
}
