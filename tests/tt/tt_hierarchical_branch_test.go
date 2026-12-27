package integration_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func hbPath(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(rel))
}

func hbGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return string(out)
}

func hbRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	hbGit(t, root, "init", "-q", "-b", "main")
	mustWrite(t, filepath.Join(root, ".gitignore"), "work/\n")
	hbGit(t, root, "add", ".gitignore")
	hbGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "initial")
	return root
}

func hbRun(t *testing.T, dir, input string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(ttBinary(t), args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return out.String(), ee.ExitCode()
		}
		t.Fatalf("run tt %v: %v", args, err)
	}
	return out.String(), 0
}

func hbOK(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, code := hbRun(t, dir, "", args...)
	require.Equal(t, 0, code, "tt %v:\n%s", args, out)
	return out
}

func hbFail(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, code := hbRun(t, dir, "", args...)
	require.NotEqual(t, 0, code, "tt %v should fail:\n%s", args, out)
	return out
}

func hbLink(t *testing.T, target, link string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o755))
	if runtime.GOOS == "windows" {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
		require.NoError(t, err, string(out))
	} else {
		require.NoError(t, os.Symlink(target, link))
	}
	t.Cleanup(func() { _ = os.Remove(link) })
}

func hbContent(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

func hbStatePath(root, branch string) string {
	return hbPath(root, "work/"+branch+".state.yaml")
}

func hbState(t *testing.T, root, branch string, active bool) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	status := "stopped"
	if active {
		status = "active"
	}
	sf := map[string]any{
		"branch":      branch,
		"created_at":  now,
		"code_status": map[string]any{"status": "local", "last_checked_at": now},
		"features": map[string]any{
			"hierarchical-feature": map[string]any{"status": status, "started_at": now},
		},
	}
	b, err := yaml.Marshal(sf)
	require.NoError(t, err)
	mustWrite(t, hbStatePath(root, branch), string(b))
}

func TestHierarchicalBranchCreateSafety(t *testing.T) {
	t.Run("nested worktree and parent conflicts", func(t *testing.T) {
		root := hbRepo(t)
		hbOK(t, root, "create", "feature/team/foo")
		wt := hbPath(root, "work/feature/team/foo")
		require.FileExists(t, filepath.Join(wt, ".git"))
		hbState(t, root, "feature/team/foo", false)
		marker := filepath.Join(wt, "keep.txt")
		mustWrite(t, marker, "keep")

		for _, args := range [][]string{
			{"create", "feature", "--dry-run"},
			{"create", "feature"},
			{"create", "feature/team"},
			{"open", "feature", "--dry-run"},
			{"create", "feature/team/foo/child"},
			{"create", "feature/team/foo/child", "--dry-run"},
		} {
			hbFail(t, root, args...)
			assert.Equal(t, "keep", hbContent(t, marker))
			assert.FileExists(t, hbStatePath(root, "feature/team/foo"))
		}

		hbOK(t, root, "create", "feature/team/foo")
		assert.Equal(t, "keep", hbContent(t, marker))
	})

	t.Run("local branch conflicts without worktrees", func(t *testing.T) {
		root := hbRepo(t)
		hbGit(t, root, "branch", "local/child")
		hbGit(t, root, "branch", "parent")
		for _, b := range []string{"local", "parent/child"} {
			out := hbFail(t, root, "create", b)
			assert.Contains(t, out, "conflict")
			hbFail(t, root, "create", b, "--dry-run")
		}
		assert.NoDirExists(t, filepath.Join(root, "work"))
	})

	t.Run("existing targets", func(t *testing.T) {
		root := hbRepo(t)
		ghost := hbPath(root, "work/ghost/data.txt")
		mustWrite(t, ghost, "important")
		out := hbFail(t, root, "create", "ghost")
		assert.Contains(t, filepath.ToSlash(out), "work/ghost")
		hbFail(t, root, "create", "ghost", "--dry-run")
		assert.Equal(t, "important", hbContent(t, ghost))

		file := hbPath(root, "work/afile")
		mustWrite(t, file, "file content")
		hbFail(t, root, "create", "afile")
		assert.Equal(t, "file content", hbContent(t, file))

		empty := hbPath(root, "work/empty")
		require.NoError(t, os.MkdirAll(empty, 0o755))
		hbOK(t, root, "create", "empty", "--dry-run")
		assert.DirExists(t, empty)
		assert.NoFileExists(t, filepath.Join(empty, ".git"))
		hbOK(t, root, "create", "empty")
		assert.FileExists(t, filepath.Join(empty, ".git"))
	})

	t.Run("invalid names and links", func(t *testing.T) {
		root := hbRepo(t)
		outside := filepath.Join(root, "outside", "keep.txt")
		mustWrite(t, outside, "outside")
		for _, b := range []string{"../outside", "/absolute", "a//b", "a/", `a\b`, "C:/x", "a/CON", "a/.hidden", "a/b.lock", "a.", "main", "master"} {
			hbFail(t, root, "create", "--", b)
			hbFail(t, root, "delete", "--yes", "--", b)
		}
		assert.Equal(t, "outside", hbContent(t, outside))

		target := t.TempDir()
		mustWrite(t, filepath.Join(target, "topic", ".git"), "gitdir: elsewhere\n")
		mustWrite(t, filepath.Join(target, "topic", "keep.txt"), "linked")
		hbLink(t, target, hbPath(root, "work/linked"))
		hbFail(t, root, "create", "linked")
		hbFail(t, root, "create", "linked/topic")
		hbFail(t, root, "create", "linked/new")
		hbFail(t, root, "delete", "--yes", "linked/topic")
		assert.Equal(t, "linked", hbContent(t, filepath.Join(target, "topic", "keep.txt")))
		assert.NoDirExists(t, filepath.Join(target, "new"))
	})
}

func TestHierarchicalBranchDelete(t *testing.T) {
	t.Run("nested children", func(t *testing.T) {
		root := hbRepo(t)
		hbOK(t, root, "create", "feature/team/foo")
		parent := hbPath(root, "work/feature/team/foo")
		hbOK(t, parent, "create", "child/nested")
		child := hbPath(parent, "work/child/nested")
		hbOK(t, child, "create", "grand/child")
		grand := hbPath(child, "work/grand/child")

		hbState(t, parent, "child/nested", true)
		hbFail(t, root, "delete", "--yes", "--force", "feature/team/foo")
		assert.DirExists(t, parent)
		assert.DirExists(t, child)
		assert.DirExists(t, grand)

		hbState(t, parent, "child/nested", false)
		hbFail(t, root, "delete", "--yes", "--force", "--depth", "1", "feature/team/foo")
		assert.DirExists(t, parent)
		assert.DirExists(t, grand)

		out, code := hbRun(t, root, "n\n", "delete", "feature/team/foo")
		require.Equal(t, 0, code, out)
		assert.Contains(t, out, "child/nested")
		assert.DirExists(t, parent)

		hbOK(t, root, "delete", "--dry-run", "--yes", "--force", "feature/team/foo")
		assert.DirExists(t, parent)
		assert.DirExists(t, grand)

		out = hbOK(t, root, "delete", "--yes", "--force", "feature/team/foo")
		assert.NoDirExists(t, grand)
		assert.NoDirExists(t, child)
		assert.NoDirExists(t, parent)
		assert.NoDirExists(t, hbPath(root, "work/feature"))
		assert.DirExists(t, filepath.Join(root, "work"))
		grandIdx := strings.Index(out, "Delete completed for branch grand/child")
		childIdx := strings.Index(out, "Delete completed for branch child/nested")
		parentIdx := strings.Index(out, "Delete completed for branch feature/team/foo")
		require.GreaterOrEqual(t, grandIdx, 0, out)
		assert.Less(t, grandIdx, childIdx)
		assert.Less(t, childIdx, parentIdx)
	})

	for _, command := range []string{"delete", "close"} {
		t.Run(command+" removes only empty parents", func(t *testing.T) {
			root := hbRepo(t)
			hbOK(t, root, "create", "feature/team/a")
			hbOK(t, root, "create", "feature/team/b")
			hbState(t, root, "feature/team/a", false)
			hbState(t, root, "feature/team/b", false)

			hbOK(t, root, command, "--dry-run", "--yes", "feature/team/a")
			assert.DirExists(t, hbPath(root, "work/feature/team/a"))
			assert.FileExists(t, hbStatePath(root, "feature/team/a"))

			hbOK(t, root, command, "--yes", "feature/team/a")
			assert.NoDirExists(t, hbPath(root, "work/feature/team/a"))
			assert.DirExists(t, hbPath(root, "work/feature/team/b"))

			hbOK(t, root, command, "--yes", "feature/team/b")
			assert.NoDirExists(t, hbPath(root, "work/feature/team"))
			assert.NoDirExists(t, hbPath(root, "work/feature"))
			assert.DirExists(t, filepath.Join(root, "work"))
		})
	}
}

func TestHierarchicalBranchState(t *testing.T) {
	root := hbRepo(t)
	hbOK(t, root, "create", "flat")
	hbOK(t, root, "create", "feature/team/foo")
	hbState(t, root, "flat", false)
	hbState(t, root, "feature/team/foo", false)
	hbState(t, hbPath(root, "work/feature/team/foo"), "inner", false)

	out := hbOK(t, root, "list", "--json")
	assert.Contains(t, out, "feature/team/foo")
	assert.Equal(t, 2, strings.Count(out, `"hierarchical-feature"`), out)

	remote := t.TempDir()
	hbGit(t, remote, "init", "-q", "--bare")
	hbGit(t, root, "remote", "add", "origin", remote)
	out = hbOK(t, root, "list", "--json", "--update", "--forge", "github")
	assert.Equal(t, 2, strings.Count(out, `"hierarchical-feature"`), out)

	p := hbStatePath(root, "feature/team/foo")
	var sf map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(hbContent(t, p)), &sf))
	delete(sf, "code_status")
	b, err := yaml.Marshal(sf)
	require.NoError(t, err)
	mustWrite(t, p, string(b))

	hbOK(t, root, "_update-code-status", "--repo-root", root)
	sf = nil
	require.NoError(t, yaml.Unmarshal([]byte(hbContent(t, p)), &sf))
	require.NotNil(t, sf["code_status"])
}
