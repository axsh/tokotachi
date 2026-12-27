package branchpath_test

import (
	"testing"

	"github.com/axsh/tokotachi/pkg/branchpath"
	"github.com/stretchr/testify/assert"
)

func TestValidate(t *testing.T) {
	tests := []struct {
		branch string
		valid  bool
	}{
		{"main", true},
		{"feature/team/foo", true},
		{"機能/追加", true},
		{"release-1.2", true},
		{"", false},
		{"@", false},
		{"-option", false},
		{"/a", false},
		{"a/", false},
		{"a//b", false},
		{"../x", false},
		{"a/../b", false},
		{"a/./b", false},
		{`a\b`, false},
		{"C:/x", false},
		{"a/CON", false},
		{"nul.txt", false},
		{"a/com1", false},
		{"a/.hidden", false},
		{"a/b.lock", false},
		{"a./b", false},
		{"a b", false},
		{"a\nb", false},
		{"a@{b", false},
		{"a~b", false},
		{"a?b", false},
	}
	for _, tc := range tests {
		t.Run(tc.branch, func(t *testing.T) {
			err := branchpath.Validate(tc.branch)
			if tc.valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}
