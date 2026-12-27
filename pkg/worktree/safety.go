package worktree

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/axsh/tokotachi/internal/cmdexec"
	"github.com/axsh/tokotachi/pkg/branchpath"
)

// ErrNestedWorktrees indicates that a worktree still contains child worktrees.
var ErrNestedWorktrees = errors.New("nested worktrees remain")

func (m *Manager) dryRun() bool {
	return m.CmdRunner != nil && m.CmdRunner.DryRun
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func conflicts(branch, other string) bool {
	if other == branch {
		return false
	}
	b, o := branch, other
	if runtime.GOOS == "windows" {
		b, o = strings.ToLower(b), strings.ToLower(o)
	}
	return strings.HasPrefix(b, o+"/") || strings.HasPrefix(o, b+"/")
}

// prepareCreate validates the target and removes only an empty ghost directory.
func (m *Manager) prepareCreate(branch string) error {
	if err := branchpath.CheckBranch(m.RepoRoot, branch); err != nil {
		return err
	}
	parts := strings.Split(branch, "/")
	for i := 1; i < len(parts); i++ {
		parent := strings.Join(parts[:i], "/")
		parentPath := m.Path(parent)
		if pathExists(parentPath + ".state.yaml") {
			return fmt.Errorf("branch %s conflicts with existing state file %s.state.yaml", branch, parentPath)
		}
		info, err := os.Lstat(parentPath)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("failed to inspect path %s: %w", parentPath, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("cannot create worktree for %s: parent path %s is not a directory", branch, parentPath)
		}
		if pathExists(filepath.Join(parentPath, ".git")) {
			return fmt.Errorf("branch %s conflicts with parent worktree %s", branch, parentPath)
		}
	}

	gitCmd := cmdexec.ResolveCommand("TT_CMD_GIT", "git")
	cmd := exec.Command(gitCmd, "for-each-ref", "--format=%(refname)", "refs/heads")
	cmd.Dir = m.RepoRoot
	if out, err := cmd.Output(); err == nil {
		for _, ref := range strings.Split(string(out), "\n") {
			ref = strings.TrimSpace(ref)
			if !strings.HasPrefix(ref, "refs/heads/") {
				continue
			}
			other := strings.TrimPrefix(ref, "refs/heads/")
			if conflicts(branch, other) {
				return fmt.Errorf("branch %s conflicts with existing local branch %s", branch, other)
			}
		}
	}

	wtPath := m.Path(branch)
	info, err := os.Lstat(wtPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to inspect path %s: %w", wtPath, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("cannot create worktree: %s exists and is not a directory", wtPath)
	}
	if _, err := os.Lstat(filepath.Join(wtPath, ".git")); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to inspect path %s: %w", wtPath, err)
	}
	entries, err := os.ReadDir(wtPath)
	if err != nil {
		return fmt.Errorf("failed to read directory %s: %w", wtPath, err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("cannot create worktree: %s is a non-empty directory and is not a worktree", wtPath)
	}
	if m.dryRun() {
		return nil
	}
	if err := os.Remove(wtPath); err != nil {
		return fmt.Errorf("failed to remove empty directory %s: %w", wtPath, err)
	}
	return nil
}

func (m *Manager) findNested(branch string) ([]string, error) {
	childWorkDir := filepath.Join(m.Path(branch), "work")
	var result []string
	err := filepath.WalkDir(childWorkDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == childWorkDir && os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if path == childWorkDir {
			return nil
		}
		if branchpath.IsLinkMode(d.Type()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
			rel, err := filepath.Rel(childWorkDir, path)
			if err != nil {
				return err
			}
			result = append(result, filepath.ToSlash(rel))
			return filepath.SkipDir
		}
		return nil
	})
	return result, err
}

// CheckNoNestedWorktrees returns an error if the worktree contains child worktrees.
func (m *Manager) CheckNoNestedWorktrees(branch string) error {
	nested, err := m.findNested(branch)
	if err != nil {
		return fmt.Errorf("failed to inspect nested worktrees under %s: %w", m.Path(branch), err)
	}
	if len(nested) > 0 {
		return fmt.Errorf("%w under %s: %v", ErrNestedWorktrees, m.Path(branch), nested)
	}
	return nil
}
