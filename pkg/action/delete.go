package action

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/axsh/tokotachi/pkg/branchpath"
	"github.com/axsh/tokotachi/pkg/state"
	"github.com/axsh/tokotachi/pkg/worktree"
)

// DeleteOptions holds parameters for the delete action.
type DeleteOptions struct {
	Branch      string
	Force       bool
	RepoRoot    string
	ProjectName string
	Depth       int       // max recursion depth for nested worktrees (default: 10)
	Yes         bool      // skip [y/N] confirmation prompt
	Stdin       io.Reader // input source for confirmation prompt

	closedInDryRun bool // Close simulated removal of this branch's state
}

// Delete removes worktree, deletes branch, and cleans up state file.
// Returns error if any active containers are found (safety guard).
// Nested worktrees are detected and deleted recursively (depth-limited).
func (r *Runner) Delete(opts DeleteOptions, wm *worktree.Manager) error {
	if err := checkDeletePaths(opts.RepoRoot, opts.Branch, wm); err != nil {
		return err
	}
	dryRun := r.DryRun || (wm.CmdRunner != nil && wm.CmdRunner.DryRun)

	// Safety guard: reject deletion if active containers exist
	statePath := state.StatePath(opts.RepoRoot, opts.Branch)
	sf, loadErr := state.Load(statePath)
	if loadErr == nil && sf.HasActiveFeatures() && !(dryRun && opts.closedInDryRun) {
		return fmt.Errorf("cannot delete branch %s: active container(s) found. Stop them first with 'tt down'", opts.Branch)
	}

	// Phase 1: Detect nested worktrees (if depth allows)
	var nested []string
	hasDepthWarning := false
	if opts.Depth > 0 {
		nested = wm.FindNestedWorktrees(opts.Branch)
		if len(nested) > 0 {
			r.Logger.Info("Detected %d nested worktree(s) under %s: %v", len(nested), opts.Branch, nested)

			// Check if any children have further nesting beyond depth limit
			if opts.Depth == 1 {
				for _, child := range nested {
					grandchildren := wm.FindNestedWorktrees(child)
					if len(grandchildren) > 0 {
						hasDepthWarning = true
						break
					}
				}
			}
		}
	} else {
		// At depth limit, check if there are children we cannot reach
		possibleNested := wm.FindNestedWorktrees(opts.Branch)
		if len(possibleNested) > 0 {
			return fmt.Errorf("depth limit reached: nested worktree(s) under %s remain: %v", opts.Branch, possibleNested)
		}
	}

	// Phase 2: Confirmation + pending changes decision.
	// If pending changes are confirmed, use force deletion.
	if !opts.Yes {
		r.Logger.Info("Delete preview for branch: %s", opts.Branch)
		if len(nested) > 0 {
			r.Logger.Info("  Nested worktrees to delete first: %v", nested)
		}
		if hasDepthWarning {
			r.Logger.Warn("  Depth limit (%d) may leave deeper nested worktrees behind.", opts.Depth)
		}
	}
	effectiveForce := opts.Force
	if wm.Exists(opts.Branch) {
		decision := r.checkPendingChangesAndDecideForDelete(opts, wm.Path(opts.Branch))
		if !decision.Approved {
			r.Logger.Info("Aborted.")
			return nil
		}
		effectiveForce = effectiveForce || decision.ForceDelete
	}

	// Phase 3: Recursively delete nested worktrees (children first)
	if len(nested) > 0 && opts.Depth > 0 {
		for _, childBranch := range nested {
			r.Logger.Info("Recursively deleting nested worktree: %s", childBranch)
			// Use parent worktree path as the child's RepoRoot
			childRepoRoot := wm.Path(opts.Branch)
			childOpts := DeleteOptions{
				Branch:      childBranch,
				Force:       effectiveForce,
				RepoRoot:    childRepoRoot,
				ProjectName: opts.ProjectName,
				Depth:       opts.Depth - 1,
				Yes:         true, // Already confirmed by parent
				Stdin:       nil,
			}
			// Create a new Manager scoped to the child's RepoRoot
			childWM := &worktree.Manager{
				CmdRunner: wm.CmdRunner,
				RepoRoot:  childRepoRoot,
			}
			if err := r.Delete(childOpts, childWM); err != nil {
				return fmt.Errorf("failed to delete nested worktree %s; keeping parent %s: %w", childBranch, opts.Branch, err)
			}
		}
	}

	// Phase 4: Remove worktree, branch, and state file
	if !dryRun {
		if err := wm.CheckNoNestedWorktrees(opts.Branch); err != nil {
			return err
		}
	}
	needsPrune := false
	if wm.Exists(opts.Branch) {
		r.Logger.Info("Removing worktree work/%s...", opts.Branch)
		if err := wm.Remove(opts.Branch, effectiveForce); err != nil {
			if errors.Is(err, worktree.ErrNestedWorktrees) {
				return err
			}
			if !dryRun {
				if checkErr := wm.CheckNoNestedWorktrees(opts.Branch); checkErr != nil {
					return checkErr
				}
			}
			r.Logger.Warn("Worktree remove failed: %v", err)
			// Fallback: remove directory directly
			wtPath := wm.Path(opts.Branch)
			if dryRun {
				r.Logger.Info("[DRY-RUN] Would clean up worktree directory %s", wtPath)
			} else if removeErr := os.RemoveAll(wtPath); removeErr != nil {
				r.Logger.Warn("Directory cleanup also failed: %v", removeErr)
			} else {
				r.Logger.Info("Cleaned up worktree directory directly")
				needsPrune = true // Must prune after manual removal (R2)
			}
		}
	}

	// Prune stale metadata: always after fallback removal, or when force is set (R4)
	if needsPrune || effectiveForce {
		r.Logger.Info("Pruning stale worktree metadata...")
		if err := wm.Prune(); err != nil {
			r.Logger.Warn("Worktree prune failed: %v", err)
		}
	}

	// Branch delete (after prune, so metadata is cleared) (R4)
	r.Logger.Info("Deleting branch %s...", opts.Branch)
	if err := wm.DeleteBranch(opts.Branch, effectiveForce); err != nil {
		r.Logger.Warn("Branch delete failed: %v", err)
	}

	// State file cleanup
	if !dryRun {
		if err := state.Remove(statePath); err != nil {
			r.Logger.Warn("State file remove failed: %v", err)
		}
		r.cleanupEmptyParents(opts.RepoRoot, opts.Branch)
	}

	r.Logger.Info("Delete completed for branch %s", opts.Branch)
	return nil
}

func checkDeletePaths(repoRoot, branch string, wm *worktree.Manager) error {
	if err := branchpath.CheckBranch(repoRoot, branch); err != nil {
		return err
	}
	if wm != nil && wm.RepoRoot != repoRoot {
		return branchpath.CheckBranch(wm.RepoRoot, branch)
	}
	return nil
}

// cleanupEmptyParents removes empty intermediate directories below work/.
func (r *Runner) cleanupEmptyParents(repoRoot, branch string) {
	root := filepath.Join(repoRoot, "work")
	parts := strings.Split(branch, "/")
	for i := len(parts) - 1; i > 0; i-- {
		dir := filepath.Join(root, filepath.FromSlash(strings.Join(parts[:i], "/")))
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			r.Logger.Warn("Failed to inspect directory %s: %v", dir, err)
			return
		}
		if branchpath.IsLink(info) || !info.IsDir() {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			r.Logger.Warn("Failed to read directory %s: %v", dir, err)
			return
		}
		if len(entries) > 0 {
			return
		}
		if err := os.Remove(dir); err != nil {
			r.Logger.Warn("Failed to remove empty directory %s: %v", dir, err)
			return
		}
		r.Logger.Debug("Removed empty directory %s", dir)
	}
}
