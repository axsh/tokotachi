package backlog

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckBranchNameHierarchical(t *testing.T) {
	tests := []struct {
		branch string
		valid  bool
	}{
		{"main", true},
		{"feature/team/foo", true},
		{"feature/a_b.c-1", true},
		{"", false},
		{"/feature", false},
		{"feature/", false},
		{"feature//foo", false},
		{"feature/./foo", false},
		{"feature/../foo", false},
		{"feature/foo bar", false},
	}
	for _, tc := range tests {
		t.Run(tc.branch, func(t *testing.T) {
			err := CheckBranchName(tc.branch)
			if tc.valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
	assert.Error(t, CheckName("phase", "feature/team"))
}
