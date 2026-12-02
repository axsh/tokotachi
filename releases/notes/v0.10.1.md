# Release Notes

## What's New

- The backlog corpus (`kdb/backlog`) is stored as one file per record at `corpus/items/<aa>/<bb>/<uuid>.json`, where `aa` and `bb` are the first four hex digits of the record's `uuid`. The corpus manifest is a fixed `format_version: 3` manifest.
- Each git branch has its own backlog work store at `shared/kdb/backlog/data/<branch-id>/backlog.sqlite`. A missing work store is imported from the corpus. A work store is never created empty, and a failed import leaves no store file behind.
- `tt kdb backlog status` imports the corpus when needed and reports added, changed, and deleted records. `tt kdb backlog pack` writes back only the records that changed since the import.
- `pack` deletes a record from the corpus only when the record was in the corpus at the last import and is missing from the work store. Records that other branches added are kept.
- A corpus that is damaged, or whose record files were edited by hand in a way that does not match their `uuid` file name, is rejected with an error that names the file.
- The builtin backlog no longer has the `distill`, `dump`, `merge`, `unpack`, and `restore` operations. Its systematize pipeline runs `status` and `pack`.

## Compatibility

- **Older tt versions cannot use the new corpus:** v0.10.0 rejects a `format_version: 3` manifest with `unsupported corpus format_version 3`. v0.9.4 and earlier cannot read the per-record layout either. Update every `tt` installation that works on a repository's backlog corpus to v0.10.1 before running any backlog command on it.
- **Old corpora are migrated automatically:** the first `tt kdb backlog status` or `tt kdb backlog pack` with v0.10.1 converts a `format_version: 1` (chunked) or `format_version: 2` (flat) corpus to the `format_version: 3` layout. Repeated runs write nothing further.
- **Legacy work files are not used:** `shared/kdb/backlog/data/items.json` and `shared/kdb/backlog/data/backlog.sqlite` are not read or deleted by v0.10.1. `status` reports them as warnings. Check whether they hold changes that were never written back before you delete them.
- **The work store is not refreshed automatically:** after a `git pull` changes the corpus, the work store of a branch is not updated by itself. `tt kdb backlog status` reports this as `corpus_changed_since_import`.

## Upgrade

1. Install v0.10.1 (the Windows installer, Homebrew, or the archives in this release).
2. In each repository that has a backlog corpus, run `tt kdb backlog status` once. This migrates the corpus to the `format_version: 3` layout. Then commit the result.
