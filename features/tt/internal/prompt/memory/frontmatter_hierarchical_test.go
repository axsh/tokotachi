package memory

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShouldSkipMemoryPathHierarchical(t *testing.T) {
	tests := []struct {
		path string
		skip bool
	}{
		{"prompts/memory/var/a.md", true},
		{"prompts/memory/schemas/a.md", true},
		{`C:\repo\prompts\memory\var\a.md`, true},
		{"prompts/memory/branches/var/team/BR-12345678/a.md", false},
		{"prompts/memory/branches/team/schemas/BR-12345678/a.md", false},
		{"prompts/memory/branches/BR-flat/skills/a/SKILL.md", false},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			assert.Equal(t, tc.skip, shouldSkipMemoryPath(tc.path))
		})
	}
}
