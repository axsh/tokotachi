package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func hbRead(t *testing.T, rel string) string {
	t.Helper()
	return strings.ReplaceAll(hbContent(t, hbPath(projectRoot(), rel)), "\r\n", "\n")
}

func TestHierarchicalBranchGitignore(t *testing.T) {
	var scaffold struct {
		Placement struct {
			PostActions struct {
				GitignoreEntries []string `yaml:"gitignore_entries"`
			} `yaml:"post_actions"`
		} `yaml:"placement"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(hbRead(t, "catalog/originals/axsh/go-standard-project/scaffold.yaml")), &scaffold))

	configs := map[string]string{
		"root":    hbRead(t, ".gitignore"),
		"catalog": strings.Join(scaffold.Placement.PostActions.GitignoreEntries, "\n") + "\n",
	}
	for name, content := range configs {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			hbGit(t, root, "init", "-q")
			mustWrite(t, filepath.Join(root, ".gitignore"), content)
			for _, branch := range []string{"main", "feature/foo", "feature/team/foo"} {
				base := "prompts/phases/000-foundation/branches/" + branch + "/"
				for _, tc := range []struct {
					file    string
					ignored bool
				}{
					{"_runs/procedures/000-A.md", true},
					{"ideas/000-A.md", false},
					{"plans/000-A.md", false},
					{"investigations/000-A.md", false},
				} {
					p := base + tc.file
					mustWrite(t, hbPath(root, p), "x")
					cmd := exec.Command("git", "-c", "core.excludesFile=", "check-ignore", "-q", "--no-index", p)
					cmd.Dir = root
					err := cmd.Run()
					if err != nil {
						var ee *exec.ExitError
						require.ErrorAs(t, err, &ee)
						require.Equal(t, 1, ee.ExitCode())
					}
					assert.Equal(t, tc.ignored, err == nil, p)
				}
			}
		})
	}
}

func TestHierarchicalBranchDocs(t *testing.T) {
	const catalog = "catalog/originals/axsh/go-standard-project/base/"
	procedures := []struct {
		id   string
		kind string
	}{
		{"create-specification", "ideas"},
		{"create-implementation-plan", "plans"},
		{"test-generator", "plans"},
		{"investigate", "investigations"},
		{"create-reproducible-report", "_runs/procedures"},
	}
	deployed := func(id string) []string {
		return []string{
			".cursor/skills/" + id + "/SKILL.md",
			".agent/workflows/" + id + ".md",
			".codex/skills/" + id + "/SKILL.md",
			".claude/skills/" + id + "/SKILL.md",
		}
	}
	for _, p := range procedures {
		rel := "prompts/manifest/code_content/procedures/" + p.id + ".md"
		files := append([]string{rel, catalog + rel}, deployed(p.id)...)
		for _, f := range files {
			t.Run(f, func(t *testing.T) {
				text := hbRead(t, f)
				assert.Contains(t, text, `mkdir -p "prompts/phases/[Phase]/branches/[Branch]/`+p.kind+`"`)
				assert.Contains(t, text, "スラッシュを含むブランチ名")
				assert.Contains(t, text, "シェルコマンドに渡すパスは引用符で囲む")
			})
		}
	}

	check := func(rel string, extra []string, wants ...string) {
		t.Helper()
		for _, f := range append([]string{rel, catalog + rel}, extra...) {
			if _, err := os.Stat(hbPath(projectRoot(), f)); err != nil {
				t.Errorf("missing %s: %v", f, err)
				continue
			}
			text := hbRead(t, f)
			for _, w := range wants {
				assert.Contains(t, text, w, f)
			}
		}
	}
	check("prompts/manifest/code_content/refs/vibe-coding-standard.md", nil,
		"現在作業中の Git ブランチ名そのもの")
	check("prompts/manifest/code_content/procedures/systematize-far-knowledge.md", deployed("systematize-far-knowledge"),
		"prompts/memory/branches/<branch>/BR-<merge-base>/skills/<id>/SKILL.md",
		"prompts/memory/branches/BR-<slug>-<merge-base>/skills/<id>/SKILL.md",
		"scripts/utils/migration/migrate_memory_branch_packages.sh")
	check("prompts/manifest/code_content/procedures/create-backlog-item.md", deployed("create-backlog-item"),
		"shared/kdb/backlog/data/<branch>/backlog.sqlite")
	check("prompts/manifest/code_content/capabilities/knowledge-database.md", nil,
		"shared/kdb/backlog/data/<branch>/backlog.sqlite")

	out := hbOK(t, projectRoot(), "kdb", "backlog", "help")
	assert.Contains(t, out, "shared/kdb/backlog/data/<branch>/backlog.sqlite")
}
