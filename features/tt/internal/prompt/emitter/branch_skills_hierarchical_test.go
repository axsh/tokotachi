package emitter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScanBranchSkillsHierarchical(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "prompts", "memory", "branches")
	write := func(pkg, id string) {
		p := filepath.Join(base, filepath.FromSlash(pkg), "skills", id, "SKILL.md")
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte(id), 0o644))
	}
	write("BR-flat-12345678", "legacy")
	write("feature/team/BR-12345678", "nested")
	write("skills/var/BR-12345678", "special")
	write("feature/team/BR-12345678/skills/nested/BR-inner", "ignored")

	skills, err := ScanBranchSkills(root, "prompts")
	require.NoError(t, err)
	got := map[string]string{}
	for _, s := range skills {
		got[s.ID] = s.BranchID
	}
	assert.Equal(t, map[string]string{
		"legacy":  "BR-flat-12345678",
		"nested":  "feature/team/BR-12345678",
		"special": "skills/var/BR-12345678",
	}, got)
}
