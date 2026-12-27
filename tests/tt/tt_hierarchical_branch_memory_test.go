package integration_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func hbSkill(t *testing.T, root, pkg, id string) {
	t.Helper()
	mustWrite(t, hbPath(root, "prompts/memory/branches/"+pkg+"/skills/"+id+"/SKILL.md"),
		"---\napiVersion: agent.meta/v1\nkind: capability\nid: "+id+"\ntitle: "+id+"\nname: "+id+"\ndescription: Test skill\nstatus: current\nbody: inline\n---\n\n# "+id+"\n")
}

func hbAssertDeployed(t *testing.T, root string, ids ...string) {
	t.Helper()
	for _, agent := range []string{".cursor", ".agent", ".codex", ".claude"} {
		for _, id := range ids {
			p := filepath.Join(root, agent, "skills", id, "SKILL.md")
			require.FileExists(t, p)
			assert.Contains(t, hbContent(t, p), "# "+id)
		}
	}
}

func hbMigrate(t *testing.T, root string, args ...string) (string, int) {
	t.Helper()
	bash := "bash"
	if runtime.GOOS == "windows" {
		candidate := `C:\Program Files\Git\bin\bash.exe`
		if _, err := os.Stat(candidate); err == nil {
			bash = candidate
		}
	}
	script := filepath.ToSlash(filepath.Join(projectRoot(), "scripts", "utils", "migration", "migrate_memory_branch_packages.sh"))
	cmd := exec.Command(bash, append([]string{script}, args...)...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return string(out), ee.ExitCode()
		}
		t.Fatalf("run migration: %v", err)
	}
	return string(out), 0
}

func hbEvent(t *testing.T, root, name, id, branch string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"branch_package": map[string]any{
			"id": id, "branch": branch, "merge_base": "1234567890abcdef",
		},
	})
	require.NoError(t, err)
	p := hbPath(root, "prompts/memory/var/intake/processed/2026/12/27/"+name+".json")
	mustWrite(t, p, string(b))
	return p
}

func TestHierarchicalBranchMemory(t *testing.T) {
	root := t.TempDir()
	copyCompilerValidFixture(t, root)

	hbSkill(t, root, "feature/team/foo/BR-12345678", "__far-knowledge-new")
	hbSkill(t, root, "skills/var/schemas/BR-12345678", "__far-knowledge-special")
	hbSkill(t, root, "BR-old-branch-12345678", "__far-knowledge-legacy")
	hbSkill(t, root, "BR-feature-team-old-12345678", "__far-knowledge-migrate")

	mustWrite(t, hbPath(root, "prompts/memory/branches/var/schemas/BR-12345678/note.md"), "invalid memory document")
	mustWrite(t, hbPath(root, "prompts/memory/var/ignored.md"), "invalid memory document")
	mustWrite(t, hbPath(root, "prompts/memory/schemas/ignored.md"), "invalid memory document")

	out, code := hbRun(t, root, "", "prompt", "update", "--target", "all")
	require.NotEqual(t, 0, code, "a memory document under a branch named var must be compiled:\n%s", out)

	mustWrite(t, hbPath(root, "prompts/memory/branches/var/schemas/BR-12345678/note.md"),
		"---\nid: hierarchical-note\nkind: architecture\ntitle: Note\nstatus: current\n---\n\n# Note\n")
	hbOK(t, root, "prompt", "update", "--target", "all")
	ids := []string{"__far-knowledge-new", "__far-knowledge-special", "__far-knowledge-legacy", "__far-knowledge-migrate"}
	hbAssertDeployed(t, root, ids...)
	hbOK(t, root, "prompt", "update", "--target", "all")
	hbAssertDeployed(t, root, ids...)

	old := "BR-feature-team-old-12345678"
	event := hbEvent(t, root, "E-1", old, "feature/team/old")
	eventBefore := hbContent(t, event)

	hbSkill(t, root, "BR-ambiguous-12345678", "__far-knowledge-ambiguous")
	hbEvent(t, root, "E-2", "BR-ambiguous-12345678", "ambiguous/a")
	hbEvent(t, root, "E-3", "BR-ambiguous-12345678", "ambiguous-a")
	hbSkill(t, root, "BR-unknown-12345678", "__far-knowledge-unknown")
	hbSkill(t, root, "BR-mapped-12345678", "__far-knowledge-mapped")

	out, code = hbMigrate(t, root, "--help")
	require.Equal(t, 0, code, out)
	assert.Contains(t, out, "--apply")

	oldDir := hbPath(root, "prompts/memory/branches/"+old)
	newDir := hbPath(root, "prompts/memory/branches/feature/team/old/BR-12345678")
	out, code = hbMigrate(t, root)
	require.Equal(t, 0, code, out)
	assert.Contains(t, filepath.ToSlash(out), "feature/team/old/BR-12345678")
	assert.DirExists(t, oldDir)
	assert.NoDirExists(t, newDir)

	out, code = hbMigrate(t, root, "--apply", "--map", "BR-mapped-12345678=mapped/branch")
	require.Equal(t, 0, code, out)
	assert.NoDirExists(t, oldDir)
	assert.FileExists(t, filepath.Join(newDir, "skills", "__far-knowledge-migrate", "SKILL.md"))
	assert.DirExists(t, hbPath(root, "prompts/memory/branches/mapped/branch/BR-12345678"))
	assert.DirExists(t, hbPath(root, "prompts/memory/branches/BR-ambiguous-12345678"))
	assert.DirExists(t, hbPath(root, "prompts/memory/branches/BR-unknown-12345678"))
	assert.DirExists(t, hbPath(root, "prompts/memory/branches/BR-old-branch-12345678"))
	assert.Contains(t, out, "BR-ambiguous-12345678")
	assert.Contains(t, out, "BR-unknown-12345678")
	assert.Equal(t, eventBefore, hbContent(t, event))

	// A second package must not overwrite an existing destination.
	hbSkill(t, root, old, "__far-knowledge-conflict")
	out, code = hbMigrate(t, root, "--apply")
	require.Equal(t, 0, code, out)
	assert.FileExists(t, filepath.Join(oldDir, "skills", "__far-knowledge-conflict", "SKILL.md"))
	assert.FileExists(t, filepath.Join(newDir, "skills", "__far-knowledge-migrate", "SKILL.md"))

	hbOK(t, root, "prompt", "update", "--target", "all")
	hbAssertDeployed(t, root, ids...)
}
