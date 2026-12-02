# Release Notes

## What's New

- The backlog corpus (`kdb/backlog`) is now stored as one file per record (`corpus/items/<file_name>.json`) instead of fixed-size chunks. Each record is identified by its `uuid`. `file_name` is a human-readable, case-insensitively unique name that defaults to the uuid for records created before this change. The table primary key (`local_id`) is database-only and is reassigned on `restore`, so it is never written to the corpus.
- Concurrent additions of unrelated backlog items no longer conflict in Git, because each record lives in its own file.
- The corpus manifest is now a fixed `format_version: 2` manifest without counts, hashes, or timestamps.
- `tt kdb backlog` help text is updated for the per-record corpus.

## Compatibility

- **Reading old corpora:** `format_version: 1` (chunked) corpora are still readable. The first `tt kdb backlog pack` with v0.10.0 converts the corpus to the `format_version: 2` layout, removes the old `chunk-NNNN.json` files, and writes no further changes on repeated runs.
- **Older tt versions cannot use the new corpus:** v0.9.4 and earlier expect chunk files and a `content_hash` over chunks, so they are expected to reject a `format_version: 2` corpus at `unpack`. Their `pack` would not remove the per-record files. Update every `tt` installation that works on a repository's backlog corpus to v0.10.0 before running any backlog command on it.

## Upgrade

1. Install v0.10.0 (the Windows installer, Homebrew, or the archives in this release).
2. In each repository that has a backlog corpus, run `tt kdb backlog pack` once. This converts a `format_version: 1` corpus to `format_version: 2`. Then commit the result.
