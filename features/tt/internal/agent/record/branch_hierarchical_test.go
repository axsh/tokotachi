package record

import (
	"testing"

	"github.com/axsh/tokotachi/features/tt/internal/agent"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeriveBranchPackageHierarchical(t *testing.T) {
	tests := []struct {
		branch string
		want   string
	}{
		{"feature/team/foo", "feature/team/foo/BR-abc12345"},
		{"flat", "BR-flat-abc12345"},
		{"../outside", "BR-..-outside-abc12345"},
	}
	for _, tc := range tests {
		t.Run(tc.branch, func(t *testing.T) {
			got := DeriveBranchPackage(&agent.GitInfo{Branch: tc.branch, MergeBase: "abc12345deadbeef"}, newMockGitExecutor())
			require.NotNil(t, got)
			if tc.branch == "../outside" {
				assert.NotContains(t, got.ID, "/")
				return
			}
			assert.Equal(t, tc.want, got.ID)
			assert.Equal(t, tc.branch, got.Branch)
		})
	}
}
