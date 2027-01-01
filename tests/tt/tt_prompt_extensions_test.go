package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func writeExtensionFixture(t *testing.T, root string, withExtension bool) {
	t.Helper()

	capDir := filepath.Join(root, "prompts", "manifest", "code_content", "capabilities")
	tgtDir := filepath.Join(root, "prompts", "manifest", "targets")
	require.NoError(t, os.MkdirAll(capDir, 0o755))
	require.NoError(t, os.MkdirAll(tgtDir, 0o755))

	baseCap := `---
apiVersion: agent.meta/v1
kind: capability
id: portable-file-references
title: Portable refs
description: existing capability
body: inline
---

# Portable refs

See {{capability:example.billing}}.
`
	require.NoError(t, os.WriteFile(filepath.Join(capDir, "portable-file-references.md"), []byte(baseCap), 0o644))

	targets := map[string]string{
		"cursor.yaml": `apiVersion: agent.meta/v1
kind: target
id: cursor
includes:
  policy: true
  capability: true
  procedure: true
  subagent: false
paths:
  rules: .cursor/rules/
  skills: .cursor/skills/
`,
		"antigravity.yaml": `apiVersion: agent.meta/v1
kind: target
id: antigravity
includes:
  policy: true
  capability: true
  procedure: true
  subagent: false
paths:
  rules: .agent/rules/
  skills: .agent/skills/
  workflows: .agent/workflows/
`,
		"codex.yaml": `apiVersion: agent.meta/v1
kind: target
id: codex
includes:
  policy: true
  capability: true
  procedure: true
  subagent: false
paths:
  rules: .codex/rules/
  skills: .codex/skills/
`,
		"claude-code.yaml": `apiVersion: agent.meta/v1
kind: target
id: claude-code
includes:
  policy: true
  capability: true
  procedure: true
  subagent: false
paths:
  rules: .claude/rules/
  skills: .claude/skills/
`,
	}
	for name, body := range targets {
		require.NoError(t, os.WriteFile(filepath.Join(tgtDir, name), []byte(body), 0o644))
	}

	proj := `version: 1
project_id: test-project
sources:
  capabilities: "prompts/manifest/code_content/capabilities/**/*.md"
  targets: "prompts/manifest/targets/**/*.yaml"
outputs:
  resolved_manifest: tmp/dist/manifest.resolved.yaml
defaults:
  language: ja
  generated_banner: true
  build_dir: tmp/dist/
`
	require.NoError(t, os.WriteFile(filepath.Join(root, "prompts", "manifest", "project.yaml"), []byte(proj), 0o644))

	schemaSrc := filepath.Join(projectRoot(), "prompts", "manifest", "schemas")
	schemaDst := filepath.Join(root, "prompts", "manifest", "schemas")
	require.NoError(t, os.MkdirAll(schemaDst, 0o755))
	entries, err := os.ReadDir(schemaSrc)
	require.NoError(t, err)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(schemaSrc, e.Name()))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(schemaDst, e.Name()), data, 0o644))
	}

	if !withExtension {
		return
	}

	extCap := filepath.Join(root, "prompts", "manifest", "extensions", "billing", "capabilities")
	extPol := filepath.Join(root, "prompts", "manifest", "extensions", "billing", "policies")
	extProc := filepath.Join(root, "prompts", "manifest", "extensions", "billing", "procedures")
	require.NoError(t, os.MkdirAll(extCap, 0o755))
	require.NoError(t, os.MkdirAll(extPol, 0o755))
	require.NoError(t, os.MkdirAll(extProc, 0o755))

	cap := `---
apiVersion: agent.meta/v1
kind: capability
id: example
title: Example
description: billing example
uses_capabilities:
  - portable-file-references
body: inline
---

# Example

Use {{capability:portable-file-references}}.
`
	require.NoError(t, os.WriteFile(filepath.Join(extCap, "example.md"), []byte(cap), 0o644))

	pol := `---
apiVersion: agent.meta/v1
kind: policy
id: review
title: Review
scope: project
activation:
  mode: always
body: inline
---

# Review
`
	require.NoError(t, os.WriteFile(filepath.Join(extPol, "review.md"), []byte(pol), 0o644))

	proc := `---
apiVersion: agent.meta/v1
kind: procedure
id: sync
title: Sync
trigger:
  command: sync
description: sync billing
body: inline
---

# Sync
`
	require.NoError(t, os.WriteFile(filepath.Join(extProc, "sync.md"), []byte(proc), 0o644))
}

func gitInitCommit(t *testing.T, root, msg string) {
	t.Helper()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); os.IsNotExist(err) {
		run("init")
	}
	run("add", "-A")
	run("-c", "user.email=test@example.com", "-c", "user.name=test", "commit", "-m", msg, "--allow-empty")
}

func TestPromptExtensions_DeployNames(t *testing.T) {
	tmp := t.TempDir()
	writeExtensionFixture(t, tmp, true)

	targets := []struct {
		id     string
		skills string
	}{
		{"cursor", ".cursor/skills"},
		{"antigravity", ".agent/skills"},
		{"codex", ".codex/skills"},
		{"claude-code", ".claude/skills"},
	}
	for _, tgt := range targets {
		_, stderr, code := runTTInDir(t, tmp, "prompt", "deploy", "--target", tgt.id, "--force")
		require.Equal(t, 0, code, stderr)
		skillPath := filepath.Join(tmp, filepath.FromSlash(tgt.skills), "example.billing", "SKILL.md")
		data, err := os.ReadFile(skillPath)
		require.NoError(t, err, tgt.id)
		require.Contains(t, string(data), "name: example.billing")
		_, err = os.Stat(filepath.Join(tmp, filepath.FromSlash(tgt.skills), "example", "SKILL.md"))
		require.True(t, os.IsNotExist(err), "local skill name must not be deployed for %s", tgt.id)
	}

	cursorPolicy, err := os.ReadFile(filepath.Join(tmp, ".cursor", "rules", "review.billing.mdc"))
	require.NoError(t, err)
	require.NotEmpty(t, cursorPolicy)

	cursorProc, err := os.ReadFile(filepath.Join(tmp, ".cursor", "skills", "sync.billing", "SKILL.md"))
	require.NoError(t, err)
	require.Contains(t, string(cursorProc), "name: sync.billing")

	agProc, err := os.ReadFile(filepath.Join(tmp, ".agent", "workflows", "sync.billing.md"))
	require.NoError(t, err)
	require.NotEmpty(t, agProc)

	baseSkill, err := os.ReadFile(filepath.Join(tmp, ".cursor", "skills", "portable-file-references", "SKILL.md"))
	require.NoError(t, err)
	require.Contains(t, string(baseSkill), ".cursor/skills/example.billing/SKILL.md")
}

func TestPromptExtensions_UpdateAndOrphan(t *testing.T) {
	tmp := t.TempDir()
	writeExtensionFixture(t, tmp, true)
	gitInitCommit(t, tmp, "initial")

	_, stderr, code := runTTInDir(t, tmp, "prompt", "update", "--target", "cursor")
	require.Equal(t, 0, code, stderr)
	skillPath := filepath.Join(tmp, ".cursor", "skills", "example.billing", "SKILL.md")
	_, err := os.Stat(skillPath)
	require.NoError(t, err)

	updated := `---
apiVersion: agent.meta/v1
kind: capability
id: example
title: Example
description: billing example updated
body: inline
---

# Example updated
`
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "prompts", "manifest", "extensions", "billing", "capabilities", "example.md"), []byte(updated), 0o644))
	gitInitCommit(t, tmp, "change extension")

	_, stderr, code = runTTInDir(t, tmp, "prompt", "update", "--target", "cursor")
	require.Equal(t, 0, code, stderr)
	data, err := os.ReadFile(skillPath)
	require.NoError(t, err)
	require.Contains(t, string(data), "billing example updated")

	require.NoError(t, os.RemoveAll(filepath.Join(tmp, "prompts", "manifest", "extensions")))
	gitInitCommit(t, tmp, "remove extension")

	_, stderr, code = runTTInDir(t, tmp, "prompt", "deploy", "--target", "cursor", "--force")
	require.Equal(t, 0, code, stderr)
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "skills", "example.billing"))
	require.True(t, os.IsNotExist(err), "extension skill should be removed")
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "skills", "portable-file-references", "SKILL.md"))
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "rules", "review.billing.mdc"))
	require.True(t, os.IsNotExist(err), "extension policy should be removed")
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "skills", "sync.billing"))
	require.True(t, os.IsNotExist(err), "extension procedure skill should be removed")
}

func TestPromptExtensions_DigestChanges(t *testing.T) {
	tmp := t.TempDir()
	writeExtensionFixture(t, tmp, false)

	_, stderr, code := runTTInDir(t, tmp, "prompt", "deploy", "--target", "cursor", "--force")
	require.Equal(t, 0, code, stderr)
	digestPath := filepath.Join(tmp, "tmp", "dist", ".compile-digest-cursor")
	before, err := os.ReadFile(digestPath)
	require.NoError(t, err)

	writeExtensionFixture(t, tmp, true)
	stdout, stderr, code := runTTInDir(t, tmp, "prompt", "deploy", "--target", "cursor")
	require.Equal(t, 0, code, stderr)
	require.Contains(t, stdout, "Deploy succeeded")
	require.NotContains(t, stdout, "No changes detected")
	after, err := os.ReadFile(digestPath)
	require.NoError(t, err)
	require.NotEqual(t, string(before), string(after))
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "skills", "example.billing", "SKILL.md"))
	require.NoError(t, err)
}

func TestPromptExtensions_ReadmeIgnored(t *testing.T) {
	tmp := t.TempDir()
	writeExtensionFixture(t, tmp, false)

	extRoot := filepath.Join(tmp, "prompts", "manifest", "extensions")
	require.NoError(t, os.MkdirAll(extRoot, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(extRoot, "README.md"), []byte("# extensions\nPlace app folders here.\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(extRoot, "notes.txt"), []byte("ignored\n"), 0o644))

	stdout, stderr, code := runTTInDir(t, tmp, "prompt", "compile", "--target", "cursor")
	require.Equal(t, 0, code, stdout+stderr)

	stdout, stderr, code = runTTInDir(t, tmp, "prompt", "deploy", "--target", "cursor", "--force")
	require.Equal(t, 0, code, stdout+stderr)
	_, err := os.Stat(filepath.Join(tmp, ".cursor", "skills", "portable-file-references", "SKILL.md"))
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "skills", "README", "SKILL.md"))
	require.True(t, os.IsNotExist(err), "README must not become a skill")
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "rules", "README.mdc"))
	require.True(t, os.IsNotExist(err), "README must not become a rule")
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "skills", "example.billing", "SKILL.md"))
	require.True(t, os.IsNotExist(err), "no extension skill should exist before the app folder is added")

	writeExtensionFixture(t, tmp, true)
	stdout, stderr, code = runTTInDir(t, tmp, "prompt", "deploy", "--target", "cursor", "--force")
	require.Equal(t, 0, code, stdout+stderr)
	skillPath := filepath.Join(tmp, ".cursor", "skills", "example.billing", "SKILL.md")
	data, err := os.ReadFile(skillPath)
	require.NoError(t, err)
	require.Contains(t, string(data), "name: example.billing")
	_, err = os.Stat(filepath.Join(tmp, ".cursor", "skills", "README", "SKILL.md"))
	require.True(t, os.IsNotExist(err), "README must not become a skill after the app folder is added")

	require.NoError(t, os.WriteFile(filepath.Join(extRoot, "billing", "notes.md"), []byte("extra\n"), 0o644))
	stdout, stderr, code = runTTInDir(t, tmp, "prompt", "compile", "--target", "cursor")
	require.NotEqual(t, 0, code, "app-level notes.md must still fail compile")
	require.Contains(t, stdout+stderr, "notes.md")
}

func TestPromptExtensions_Docs(t *testing.T) {
	root := projectRoot()
	files := []string{
		filepath.Join(root, "prompts", "manifest", "code_content", "capabilities", "prompt-manifest-update.md"),
		filepath.Join(root, "catalog", "originals", "axsh", "go-standard-project", "base", "prompts", "manifest", "code_content", "capabilities", "prompt-manifest-update.md"),
		filepath.Join(root, "docs", "manual", "tt-user-manual.md"),
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		text := string(data)
		require.True(t, strings.Contains(text, "prompts/manifest/extensions/"), path)
		require.True(t, strings.Contains(text, "{id}.{app-name}"), path)
		require.True(t, strings.Contains(text, "README"), path)
		require.True(t, strings.Contains(text, "フォルダだけ"), path)
	}

	readmePath := filepath.Join(root, "catalog", "originals", "axsh", "go-standard-project", "base", "prompts", "manifest", "extensions", "README.md")
	readme, err := os.ReadFile(readmePath)
	require.NoError(t, err)
	require.Contains(t, string(readme), "フォルダだけ")
}
