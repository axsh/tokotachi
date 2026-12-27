package integration_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const investigateCatalogBase = "catalog/originals/axsh/go-standard-project/base/"
const investigateReportPath = "prompts/phases/[Phase]/branches/[Branch]/investigations/[NextID]-[名前].md"

func investigateRead(t *testing.T, rel string) string {
	t.Helper()
	return mustReadNorm(t, filepath.Join(projectRoot(), filepath.FromSlash(rel)))
}

func investigateWrite(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
}

func investigateBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		p := `C:\Program Files\Git\bin\bash.exe`
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return resolveBash(t)
}

func investigateEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "GIT_DIR=") || strings.HasPrefix(e, "GIT_WORK_TREE=") || strings.HasPrefix(e, "GIT_INDEX_FILE=") {
			continue
		}
		env = append(env, e)
	}
	return env
}

func investigateGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	base := []string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + filepath.Join(dir, "no-hooks")}
	cmd := exec.Command("git", append(base, args...)...)
	cmd.Dir = dir
	cmd.Env = investigateEnv()
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, string(out))
}

func investigateRunStatus(t *testing.T, bash, dir string) (string, string, error) {
	t.Helper()
	cmd := exec.Command(bash, "scripts/utils/show_current_status.sh")
	cmd.Dir = dir
	cmd.Env = investigateEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func investigateParseStatus(t *testing.T, out string) map[string]string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(out))
	tok, err := dec.Token()
	require.NoError(t, err, out)
	require.Equal(t, json.Delim('{'), tok, out)
	result := map[string]string{}
	for dec.More() {
		key, err := dec.Token()
		require.NoError(t, err, out)
		k, ok := key.(string)
		require.True(t, ok, out)
		_, dup := result[k]
		assert.False(t, dup, "duplicate JSON key %q: %s", k, out)
		var value string
		require.NoError(t, dec.Decode(&value), out)
		result[k] = value
	}
	tok, err = dec.Token()
	require.NoError(t, err, out)
	require.Equal(t, json.Delim('}'), tok, out)
	require.True(t, json.Valid([]byte(out)), out)
	return result
}

func TestInvestigateWorkflowStatusNumbering(t *testing.T) {
	bash := investigateBash(t)
	scripts := []struct {
		name    string
		path    string
		catalog bool
	}{
		{"root", "scripts/utils/show_current_status.sh", false},
		{"catalog", investigateCatalogBase + "scripts/utils/show_current_status.sh", true},
	}

	type statusCase struct {
		name               string
		branch             string
		createDirectory    bool
		files              []string
		wantInvestigations string
	}
	cases := []statusCase{
		{name: "missing directory", branch: "main", wantInvestigations: "000"},
		{name: "empty directory", branch: "main", createDirectory: true, wantInvestigations: "000"},
		{name: "unnumbered files", branch: "main", createDirectory: true, files: []string{"README.md", "notes.txt", "020-data.txt"}, wantInvestigations: "000"},
		{name: "sequential reports", branch: "main", createDirectory: true, files: []string{"000-A.md", "001-B.md"}, wantInvestigations: "002"},
		{name: "decimal numbering", branch: "main", createDirectory: true, files: []string{"000-A.md", "008-B.md"}, wantInvestigations: "009"},
		{name: "slash branch", branch: "feature/team/foo", createDirectory: true, files: []string{"000-A.md", "004-B.md"}, wantInvestigations: "005"},
		{name: "slash branch without reports", branch: "feature/team/foo", wantInvestigations: "000"},
	}

	for _, script := range scripts {
		t.Run(script.name, func(t *testing.T) {
			dir := t.TempDir()
			data, err := os.ReadFile(filepath.Join(projectRoot(), filepath.FromSlash(script.path)))
			require.NoError(t, err)
			investigateWrite(t, dir, "scripts/utils/show_current_status.sh", string(data))
			investigateGit(t, dir, "init", "-q")
			investigateGit(t, dir, "symbolic-ref", "HEAD", "refs/heads/main")
			investigateGit(t, dir, "commit", "-q", "--allow-empty", "-m", "initial")

			t.Run("missing phase", func(t *testing.T) {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "prompts", "phases"), 0o755))
				_, stderr, err := investigateRunStatus(t, bash, dir)
				require.Error(t, err)
				assert.Contains(t, stderr, "No phase directory found")
			})

			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					phases := filepath.Join(dir, "prompts", "phases")
					require.NoError(t, os.RemoveAll(phases))
					investigateGit(t, dir, "update-ref", "refs/heads/"+tc.branch, "HEAD")
					investigateGit(t, dir, "symbolic-ref", "HEAD", "refs/heads/"+tc.branch)

					base := "prompts/phases/001-current/branches/" + tc.branch
					investigateWrite(t, dir, "prompts/phases/000-foundation/branches/"+tc.branch+"/investigations/090-Old.md", "old")
					investigateWrite(t, dir, base+"/ideas/002-Idea.md", "idea")
					investigateWrite(t, dir, base+"/plans/003-Plan.md", "plan")
					investigateWrite(t, dir, base+"/_runs/001-Run.md", "run")
					if tc.branch != "main" {
						investigateWrite(t, dir, "prompts/phases/001-current/branches/main/investigations/080-Other.md", "other")
					}
					inv := filepath.Join(dir, filepath.FromSlash(base), "investigations")
					if tc.createDirectory {
						require.NoError(t, os.MkdirAll(inv, 0o755))
					}
					for _, f := range tc.files {
						investigateWrite(t, dir, base+"/investigations/"+f, "report")
					}

					want := map[string]string{
						"phase":                  "001-current",
						"branch":                 tc.branch,
						"next_idea_id":           "003",
						"next_plan_id":           "004",
						"next_investigations_id": tc.wantInvestigations,
					}
					if script.catalog {
						want["next_ideas_id"] = "003"
						want["next_plans_id"] = "004"
						want["next__runs_id"] = "002"
					}

					stdout, stderr, err := investigateRunStatus(t, bash, dir)
					require.NoError(t, err, "stdout: %s\nstderr: %s", stdout, stderr)
					assert.Empty(t, stderr)
					assert.Equal(t, want, investigateParseStatus(t, stdout))

					if !tc.createDirectory {
						_, statErr := os.Stat(inv)
						assert.True(t, os.IsNotExist(statErr), "status command must not create directories")
					}

					if tc.name == "missing directory" {
						investigateWrite(t, dir, base+"/investigations/000-First.md", "report")
						stdout, stderr, err = investigateRunStatus(t, bash, dir)
						require.NoError(t, err, stderr)
						want["next_investigations_id"] = "001"
						assert.Equal(t, want, investigateParseStatus(t, stdout))
					}
				})
			}
		})
	}
}

func investigateSection(t *testing.T, text, start, end string) string {
	t.Helper()
	i := strings.Index(text, start)
	require.GreaterOrEqual(t, i, 0, "missing section %q", start)
	rest := text[i:]
	if end == "" {
		return rest
	}
	j := strings.Index(rest[len(start):], end)
	require.GreaterOrEqual(t, j, 0, "missing section end %q", end)
	return rest[:len(start)+j]
}

func investigateAssertWorkflow(t *testing.T, text string) {
	t.Helper()
	start := investigateSection(t, text, "## 1. 調査の開始", "## 2. 調査の実施")
	for _, want := range []string{
		"scripts/utils/show_current_status.sh",
		"`phase`, `branch`, `next_investigations_id`",
		investigateReportPath,
		"調査を実施する前に",
		"スラッシュを含むブランチ名",
		`mkdir -p "prompts/phases/[Phase]/branches/[Branch]/investigations"`,
		"3桁のゼロ埋め連番",
		"最初のレポートは `000`",
		"既存レポートの最大番号に1を加える",
		"簡潔な英語名",
	} {
		assert.Contains(t, start, want)
	}

	process := investigateSection(t, text, "## 2. 調査の実施", "## 3. レポートの作成")
	assert.Contains(t, process, "`tmp/` は、作業中の下書きや抽出ログなどの中間ファイルにのみ使用する")
	assert.Contains(t, process, "`tmp/` にだけ保存して終えないこと")

	report := investigateSection(t, text, "## 3. レポートの作成", "## 5. コミットと報告")
	assert.Contains(t, report, investigateReportPath)
	assert.Contains(t, report, "レポート内のファイル参照には、ワークスペースルートからの相対パスの Markdown リンクを用いる")

	allowed := investigateSection(t, text, "### 許可される操作", "### 禁止される操作")
	assert.Contains(t, allowed, "**調査レポート**の作成・更新・保存")
	assert.Contains(t, allowed, "ローカル `git commit`")

	forbidden := investigateSection(t, text, "### 禁止される操作", "## 1. 調査の開始")
	for _, want := range []string{"ソースコード", "仕様書・実装計画書の作成・編集", "ビルドコマンド", "テストの実行"} {
		assert.Contains(t, forbidden, want)
	}

	finish := investigateSection(t, text, "## 5. コミットと報告", "## 禁止事項（再掲）")
	for _, want := range []string{
		"作成・更新した調査レポートのみをローカルでコミットする",
		`git commit -m 'docs: add investigation XXX-Name' -- "prompts/phases/[Phase]/branches/[Branch]/investigations/[ファイル名]"`,
		"`git push` はユーザーが明示したときのみ行う",
		"ワークスペースルートからの相対パスの Markdown リンクでユーザーに提示する",
		"同じレポートを更新するか",
		"新しい `next_investigations_id` で続報レポートを作成する",
	} {
		assert.Contains(t, finish, want)
	}

	assert.NotContains(t, text, "file://")
	assert.NotContains(t, text, "Artifact")
}

func investigateAssertPolicy(t *testing.T, text string) {
	t.Helper()
	flow := investigateSection(t, text, "### 調査ワークフロー（開発フローとは独立）", "### ワークフロー図")
	assert.Contains(t, flow, investigateReportPath)
	assert.Contains(t, flow, "ローカルコミット")
	assert.Contains(t, flow, "ワークスペース相対の Markdown リンク")

	diagram := investigateSection(t, text, "=== 調査フロー", "```")
	assert.Contains(t, diagram, "prompts/phases/[Phase]/branches/[Branch]/investigations/")
	assert.Contains(t, diagram, "ローカルコミット")
	assert.NotContains(t, text, "Artifact")
}

func TestInvestigateWorkflowReportLocation(t *testing.T) {
	rel := "prompts/manifest/code_content/procedures/investigate.md"
	root := investigateRead(t, rel)
	catalog := investigateRead(t, investigateCatalogBase+rel)
	assert.Equal(t, root, catalog, "root and catalog investigation workflows must match")

	for name, text := range map[string]string{"root": root, "catalog": catalog} {
		t.Run(name, func(t *testing.T) {
			parts := strings.SplitN(text, "---", 3)
			require.Len(t, parts, 3)
			assert.Contains(t, parts[1], "uid: 9fab8525-37f3-4b6c-8226-58d46040c116")
			assert.Contains(t, parts[1], "tags:\n  - baseline")
			assert.Contains(t, text, "`go doc`, `go vet`, `go list`")
			investigateAssertWorkflow(t, text)
		})
	}
}

func TestInvestigateWorkflowProjectInstructions(t *testing.T) {
	rel := "prompts/manifest/code_content/policies/project-instructions.md"
	root := investigateRead(t, rel)
	catalog := investigateRead(t, investigateCatalogBase+rel)
	assert.Equal(t, root, catalog, "root and catalog project instructions must match")
	for name, text := range map[string]string{"root": root, "catalog": catalog} {
		t.Run(name, func(t *testing.T) {
			investigateAssertPolicy(t, text)
		})
	}
}

func TestInvestigateWorkflowDeployed(t *testing.T) {
	targets := []struct {
		name     string
		workflow string
		policy   string
	}{
		{"cursor", ".cursor/skills/investigate/SKILL.md", ".cursor/rules/project-instructions.mdc"},
		{"antigravity", ".agent/workflows/investigate.md", ".agent/rules/instructions.md"},
		{"codex", ".codex/skills/investigate/SKILL.md", ".codex/rules/project-instructions.md"},
		{"claude-code", ".claude/skills/investigate/SKILL.md", ".claude/rules/project-instructions.md"},
	}
	for _, target := range targets {
		t.Run(target.name, func(t *testing.T) {
			workflow := investigateRead(t, target.workflow)
			investigateAssertWorkflow(t, workflow)
			assert.NotContains(t, workflow, "{{capability:")
			investigateAssertPolicy(t, investigateRead(t, target.policy))
		})
	}
}
