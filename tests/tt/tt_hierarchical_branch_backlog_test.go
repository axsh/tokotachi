package integration_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const hbBranch = "feature/team/foo"

func hbBLEnv(branch string, extra ...string) []string {
	var env []string
	for _, kv := range blEnv() {
		if !strings.HasPrefix(kv, "BL_BRANCH=") {
			env = append(env, kv)
		}
	}
	env = append(env, "BL_BRANCH="+branch)
	return append(env, extra...)
}

func hbBL(t *testing.T, ws, branch string, args ...string) (map[string]any, string, int) {
	t.Helper()
	return blRunEnv(t, hbBLEnv(branch), ws, args...)
}

func hbBLOK(t *testing.T, ws, branch string, args ...string) map[string]any {
	t.Helper()
	m, raw, code := hbBL(t, ws, branch, args...)
	require.Equal(t, 0, code, "backlog %v:\n%s", args, raw)
	require.Equal(t, true, m["ok"], raw)
	return m
}

func hbBLAdd(t *testing.T, ws, branch, title string) map[string]any {
	t.Helper()
	m := hbBLOK(t, ws, branch, "add", "--phase", blPhase, "--branch", branch, "--title", title,
		"--kind", "確認事項", "--file-name", blFileNameFor(title))
	return m["item"].(map[string]any)
}

func hbBLRoot(ws string) string {
	return filepath.Join(ws, "features", "backlog", "data")
}

func hbBLNew(ws, branch string) string {
	return filepath.Join(hbBLRoot(ws), filepath.FromSlash(branch), "backlog.sqlite")
}

func hbBLOld(ws, branch string) string {
	sum := sha256.Sum256([]byte(branch))
	name := strings.ReplaceAll(branch, "/", "-") + "-" + hex.EncodeToString(sum[:])[:8]
	return filepath.Join(hbBLRoot(ws), name, "backlog.sqlite")
}

func hbPython(t *testing.T, code string, args ...string) {
	t.Helper()
	var bin string
	for _, name := range []string{"python3", "python", "py"} {
		if p, err := exec.LookPath(name); err == nil {
			if exec.Command(p, "-c", "import sqlite3").Run() == nil {
				bin = p
				break
			}
		}
	}
	require.NotEmpty(t, bin, "Python with sqlite3 is required")
	out, err := exec.Command(bin, append([]string{"-c", code}, args...)...).CombinedOutput()
	require.NoError(t, err, string(out))
}

func hbBLLegacy(t *testing.T) (string, string, string, map[string]any) {
	t.Helper()
	ws := newBacklogWorkspace(t, "features/backlog")
	item := hbBLAdd(t, ws, hbBranch, "unpacked item")
	old, current := hbBLOld(ws, hbBranch), hbBLNew(ws, hbBranch)
	// Locate the store created by the implementation under test.
	source := current
	if _, err := os.Stat(old); err == nil {
		source = old
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(old), 0o755))
	if source != old {
		require.NoError(t, os.Rename(source, old))
	}
	_ = os.Remove(filepath.Dir(current))
	_ = os.Remove(filepath.Dir(filepath.Dir(current)))
	_ = os.Remove(filepath.Dir(filepath.Dir(filepath.Dir(current))))
	return ws, old, current, item
}

func TestHierarchicalBranchBacklogItems(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	item := hbBLAdd(t, ws, hbBranch, "hierarchical item")
	assert.Equal(t, hbBranch, item["branch"])
	key := []string{"--phase", blPhase, "--branch", hbBranch, "--id", item["local_id"].(string)}

	got := hbBLOK(t, ws, hbBranch, append([]string{"get"}, key...)...)["item"].(map[string]any)
	assert.Equal(t, item["uuid"], got["uuid"])
	hbBLOK(t, ws, hbBranch, append(append([]string{"update"}, key...), "--title", "updated")...)
	got = hbBLOK(t, ws, hbBranch, append([]string{"get"}, key...)...)["item"].(map[string]any)
	assert.Equal(t, "updated", got["title"])
	hbBLOK(t, ws, hbBranch, append(append([]string{"resolve"}, key...), "--state", "決着")...)
	got = hbBLOK(t, ws, hbBranch, append([]string{"get"}, key...)...)["item"].(map[string]any)
	assert.Equal(t, "決着", got["state"])

	_, raw, code := hbBL(t, ws, hbBranch, "add", "--phase", "feature/team", "--branch", hbBranch,
		"--title", "bad phase", "--kind", "確認事項", "--file-name", "bad-phase")
	assert.Equal(t, 2, code, raw)
	for _, bad := range []string{"/a", "a/", "a//b", "a/../b", "a/./b", "a/b c"} {
		_, raw, code := hbBL(t, ws, hbBranch, "add", "--phase", blPhase, "--branch", bad,
			"--title", "bad", "--kind", "確認事項", "--file-name", "bad")
		assert.Equal(t, 2, code, raw)
		_, raw, code = hbBL(t, ws, hbBranch, "get", "--phase", blPhase, "--branch", bad, "--id", "000")
		assert.Equal(t, 2, code, raw)
	}

	for i, branch := range []string{hbBranch, "feature/backlogs/000-X.md/team"} {
		for _, mode := range []string{"file", "directory"} {
			t.Run(fmt.Sprintf("%d/%s", i, mode), func(t *testing.T) {
				w := newBacklogWorkspace(t, "features/backlog")
				p := hbPath(w, "prompts/phases/"+blPhase+"/branches/"+branch+"/backlogs/000-A.md")
				mustWrite(t, p, "# 000 Imported\n\n- 状態: 未確認\n- 種類: 確認事項\n")
				input := p
				if mode == "directory" {
					input = filepath.Join(w, "prompts")
				}
				m := hbBLOK(t, w, hbBranch, "import-md", input)
				assert.Equal(t, float64(1), m["imported"])
				got := hbBLOK(t, w, hbBranch, "get", "--phase", blPhase, "--branch", branch, "--id", "000")["item"].(map[string]any)
				assert.Equal(t, branch, got["branch"])
				assert.Equal(t, "Imported", got["title"])
			})
		}
	}
}

func TestHierarchicalBranchBacklogMigration(t *testing.T) {
	t.Run("new stores", func(t *testing.T) {
		ws := newBacklogWorkspace(t, "features/backlog")
		hbBLAdd(t, ws, hbBranch, "nested")
		hbBLAdd(t, ws, "flat", "flat")
		assert.FileExists(t, hbBLNew(ws, hbBranch))
		assert.NoFileExists(t, hbBLOld(ws, hbBranch))
		assert.FileExists(t, hbBLOld(ws, "flat"))

		legacy := filepath.Join(hbBLRoot(ws), "items.json")
		mustWrite(t, legacy, "[]")
		_, raw, code := hbBL(t, ws, hbBranch, "status")
		require.Equal(t, 0, code, raw)
		assert.Contains(t, filepath.ToSlash(strings.ReplaceAll(raw, `\\`, `/`)), "features/backlog/data/items.json")
	})

	for _, first := range []string{"status", "pack"} {
		t.Run("first access "+first, func(t *testing.T) {
			ws, old, current, item := hbBLLegacy(t)
			hbBLOK(t, ws, hbBranch, first)
			assert.FileExists(t, current)
			assert.NoFileExists(t, old)
			got := hbBLOK(t, ws, hbBranch, "get", "--uuid", item["uuid"].(string))["item"].(map[string]any)
			assert.Equal(t, "unpacked item", got["title"])
			hbBLOK(t, ws, hbBranch, "pack")
			assert.FileExists(t, filepath.Join(blCorpusDir(ws), filepath.FromSlash(blShardRel(item["uuid"].(string)))))
		})
	}

	t.Run("WAL contents", func(t *testing.T) {
		ws, old, current, item := hbBLLegacy(t)
		hbPython(t, `
import os, shutil, sqlite3, sys
p = sys.argv[1]
c = sqlite3.connect(p)
c.execute("PRAGMA journal_mode=WAL")
c.execute("PRAGMA wal_autocheckpoint=0")
c.execute("UPDATE items SET title='stored in WAL'")
c.commit()
shutil.copyfile(p, p + ".copy")
shutil.copyfile(p + "-wal", p + "-wal.copy")
c.close()
os.replace(p + ".copy", p)
os.replace(p + "-wal.copy", p + "-wal")
`, old)
		got := hbBLOK(t, ws, hbBranch, "get", "--uuid", item["uuid"].(string))["item"].(map[string]any)
		assert.Equal(t, "stored in WAL", got["title"])
		assert.FileExists(t, current)
		assert.NoFileExists(t, old)
		assert.NoFileExists(t, old+"-wal")
	})

	t.Run("both stores exist", func(t *testing.T) {
		ws, old, current, _ := hbBLLegacy(t)
		b, err := os.ReadFile(old)
		require.NoError(t, err)
		mustWrite(t, current, string(b))
		_, raw, code := hbBL(t, ws, hbBranch, "status")
		assert.NotEqual(t, 0, code, raw)
		normalized := strings.ReplaceAll(raw, `\\`, `/`)
		normalized = filepath.ToSlash(normalized)
		assert.Contains(t, normalized, filepath.ToSlash(old))
		assert.Contains(t, normalized, filepath.ToSlash(current))
		assert.Equal(t, string(b), hbContent(t, old))
		assert.Equal(t, string(b), hbContent(t, current))
	})

	for _, failure := range []string{"corrupt", "different branch", "different branch in new store"} {
		t.Run(failure, func(t *testing.T) {
			ws, old, current, _ := hbBLLegacy(t)
			target := old
			if failure == "different branch in new store" {
				require.NoError(t, os.MkdirAll(filepath.Dir(current), 0o755))
				require.NoError(t, os.Rename(old, current))
				target = current
			}
			if failure == "corrupt" {
				mustWrite(t, old, "this is not a sqlite database")
			} else {
				hbPython(t, `
import sqlite3, sys
c = sqlite3.connect(sys.argv[1])
c.execute("UPDATE meta SET value='other/branch' WHERE key='branch'")
c.commit()
c.close()
`, target)
			}
			before := hbContent(t, target)
			for _, op := range []string{"status", "pack"} {
				_, raw, code := hbBL(t, ws, hbBranch, op)
				assert.NotEqual(t, 0, code, raw)
			}
			assert.Equal(t, before, hbContent(t, target))
			if target == old {
				assert.NoFileExists(t, current)
			}
		})
	}

	t.Run("parent store conflict", func(t *testing.T) {
		ws := newBacklogWorkspace(t, "features/backlog")
		parent := hbBLNew(ws, "feature/team")
		mustWrite(t, parent, "parent")
		_, raw, code := hbBL(t, ws, hbBranch, "status")
		assert.NotEqual(t, 0, code, raw)
		assert.Equal(t, "parent", hbContent(t, parent))
		assert.NoFileExists(t, hbBLNew(ws, hbBranch))
	})

	t.Run("invalid and linked work stores", func(t *testing.T) {
		ws := newBacklogWorkspace(t, "features/backlog")
		_, raw, code := hbBL(t, ws, "../outside", "status")
		assert.NotEqual(t, 0, code, raw)
		assert.NoDirExists(t, filepath.Join(ws, "features", "backlog", "outside"))

		target := t.TempDir()
		hbLink(t, target, filepath.Join(hbBLRoot(ws), "feature"))
		_, raw, code = hbBL(t, ws, hbBranch, "status")
		assert.NotEqual(t, 0, code, raw)
		entries, err := os.ReadDir(target)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	for _, override := range []string{"BL_DATA_DIR", "BL_DB_PATH"} {
		t.Run(override, func(t *testing.T) {
			ws, old, current, _ := hbBLLegacy(t)
			before := hbContent(t, old)
			dir := t.TempDir()
			value, expected := dir, filepath.Join(dir, "backlog.sqlite")
			if override == "BL_DB_PATH" {
				value = filepath.Join(dir, "custom.sqlite")
				expected = value
			}
			m, raw, code := blRunEnv(t, hbBLEnv(hbBranch, override+"="+value), ws, "status")
			require.Equal(t, 0, code, raw)
			assert.Equal(t, true, m["ok"])
			assert.FileExists(t, expected)
			assert.Equal(t, before, hbContent(t, old))
			assert.NoFileExists(t, current)
		})
	}

	t.Run("kdb-track", func(t *testing.T) {
		ws, old, current, item := hbBLLegacy(t)
		hbGit(t, ws, "init", "-q")
		out, stderr, code := runKdbTT(t, hbBLEnv(hbBranch), "kdb-track", "systematize", "--id", "backlog", "--workspace", ws)
		require.Equal(t, 0, code, out+stderr)
		assert.FileExists(t, current)
		assert.NoFileExists(t, old)
		assert.FileExists(t, filepath.Join(blCorpusDir(ws), filepath.FromSlash(blShardRel(item["uuid"].(string)))))
	})
}
