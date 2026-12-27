# Release Notes

## What's New

- Branch names containing slashes, such as `feature/team/foo`, are treated as directory hierarchies across worktrees, state files, backlog data, memory skills, and documentation.
- `tt list` reads state files in nested branch directories. Deleting a worktree detects nested child worktrees recursively and removes empty intermediate directories afterward.
- Backlog items accept branch names containing slashes, and `tt kdb backlog import-md` reads legacy Markdown files stored under hierarchical branch directories.
- The backlog work store for a branch containing slashes is `shared/kdb/backlog/data/<branch>/backlog.sqlite`. Branches without slashes keep their existing location.
- Memory skills for a branch containing slashes are stored in `prompts/memory/branches/<branch>/BR-<merge-base>/skills/`. Existing legacy memory packages continue to be deployed.
- Investigation reports are saved in `prompts/phases/[Phase]/branches/[Branch]/investigations/`, and `scripts/utils/show_current_status.sh` reports `next_investigations_id` even when that directory does not exist yet.
- The catalog ignores `_runs/` directories at any branch depth.

## Fixes

- Creating a worktree no longer deletes a non-empty directory that belongs to other branches or contains other files. Invalid branch names and paths through symbolic links or junctions are rejected.
- A parent worktree is kept if a child worktree cannot be deleted.
- Dry-run operations no longer delete worktree directories or state files.

## Compatibility

- **Backlog migration is automatic:** the first time this version opens the work store of a branch containing slashes, it migrates the former flat work store, including changes that have not been packed. If both the old and new stores exist, or the old store is corrupt or belongs to another branch, the operation stops with an error.
- **Older tt versions do not read the new backlog location:** update every `tt` installation that works with branches containing slashes.
- **Memory migration is optional:** run `scripts/utils/migration/migrate_memory_branch_packages.sh` to preview moving legacy memory packages, then run it with `--apply` to move them.

## Upgrade

1. Install v0.11.0 (the Windows installer, Homebrew, or the archives in this release).
2. Run `tt kdb backlog status` on each branch whose name contains slashes to migrate its backlog work store.
