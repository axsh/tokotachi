package cmd

import "github.com/axsh/tokotachi/features/tt/internal/clihelp"

func init() {
	registerKdbBacklogHelp()
}

func registerKdbBacklogHelp() {
	const emb = "The backlog runs inside tt with an embedded SQLite engine; no sqlite3 CLI and no Python are required."
	const jsonNote = "Success: one JSON object on stdout (`{\"ok\":true,...}`). Failure: `{\"ok\":false,\"error\":\"...\",\"help\":\"tt kdb backlog <op> help\"}` on stderr (stdout stays empty)."
	const wsFlags = "Common flags: `--workspace DIR`, `--registry FILE`. Environment overrides: `BL_ROOT`, `BL_DATA_DIR`, `BL_DB_PATH`, `BL_CORPUS_DIR`, `BL_BRANCH` (branch name of the work store, tests only), `BL_TODAY` (YYYY-MM-DD, tests only)."
	const pre = "Built-in backlog (always registered; optional override in `{workspace}/shared/kdb/registry.yaml` or `--registry`). Help pages need neither the registry nor the database. "
	const layout = "Layout: the shared corpus is `shared/kdb/backlog/corpus/` (Git) with one file per record at `items/<aa>/<bb>/<uuid>.json`, where `aa` and `bb` are the first four hex digits of the uuid. Each branch has its own work store (gitignored). A branch whose name contains slashes uses `shared/kdb/backlog/data/<branch>/backlog.sqlite` (for example, `shared/kdb/backlog/data/feature/team/foo/backlog.sqlite` for `feature/team/foo`). Its former flat work store `shared/kdb/backlog/data/<branch-id>/backlog.sqlite` is migrated automatically when the branch's work store is next opened. A branch without slashes uses `shared/kdb/backlog/data/<branch-id>/backlog.sqlite`. `<branch-id>` is the branch name with every character outside letters, digits, dot, underscore and hyphen replaced by `-` (a leading dot is replaced too), cut to 64 bytes, and followed by `-` and 8 hex digits of its SHA-256. "
	exCRUD := "0 success\n1 item not found, key exists, or database error\n2 usage error (missing/invalid flag)"
	exSync := "0 success\n1 corpus missing or corrupt, work store missing or not imported, or database error\n2 usage error (invalid flag)"

	clihelp.Register("kdb backlog", page(
		"tt kdb backlog",
		"Manage backlog items: provisional decisions, questions to confirm, and postponed matters. Each branch works on a local SQLite work store that is imported from, and written back to, a shared Git corpus.",
		"When specification work produces something that is decided provisionally, needs confirmation, or is postponed; to find or update such items.",
		"Do not create Markdown files for backlog items. Do not read or write the SQLite file directly, and do not edit corpus files by hand.",
		pre+emb,
		"`tt kdb backlog <op> [flags]`\nItem operations: `add`, `list`, `get`, `update`, `resolve`, `import-md`, `migrate-uuids`.\nSync operations: `status` (imports the corpus into the work store when needed, and reports the difference), `pack` (writes the changed items back to the corpus).\nAllowed states: `未確認`, `確認中`, `決着`, `取り下げ`. Allowed kinds: `仮の決定`, `確認事項`, `先送り`.\nItems are identified by their uuid; reference an item in documents as `backlog:<uuid>`. `local_id` is a position inside the work store only: it is never stored in corpus files and the import reassigns it, so do not use it as a reference.\n"+layout+"\n"+wsFlags+"\n"+jsonNote,
		"0 success\n1 operation failed\n2 usage error",
		"`tt help kdb backlog add`\n`tt help kdb backlog list`\n`tt help kdb backlog status`\n`tt help kdb-track`",
	))

	clihelp.Register("kdb backlog add", page(
		"tt kdb backlog add",
		"Insert a new backlog item (provisional decision, question to confirm, or postponed matter).",
		"When specification work produces something that is decided provisionally, needs confirmation, or is postponed. Run `list` first to avoid duplicates.",
		"Do not use it to change an existing item; use `update` or `resolve`. Do not create Markdown files for backlog items.",
		pre+"The logical key (phase, branch, id) must not exist yet; otherwise exit 1. "+emb,
		"`tt kdb backlog add --phase PHASE --branch BRANCH --title TEXT --kind KIND --file-name NAME [options]`\nRequired: `--phase`, `--branch` (directory names such as `000-foundation`), `--title` (non-empty), `--kind` (`仮の決定`, `確認事項` or `先送り`), `--file-name`.\n`file_name` is the human-readable name of the item and is stored in its corpus file. Use ASCII letters, digits, dot, underscore and hyphen, 1 to 128 characters (not starting or ending with a dot, not a Windows device name such as `CON`). It must be unique ignoring case. Pick a name that tells what the item decides. If the name is taken the command fails with exit 1 and prints the existing item under `conflict`; choose a more specific name instead of appending a serial number.\nOptional: `--id NNN` (omit to use the next free id), `--slug`, `--ask-to`, `--due`, `--origin`, `--problem`, `--current-handling`, `--options`, `--questions`, `--after-decision`, `--history`, `--decision`, `--state` (default `未確認`), `--state-date YYYY-MM-DD` (default today UTC).\n`created_at` and `updated_at` are today; a new random RFC 4122 `uuid` is issued once and never changes. With `--id` omitted, a concurrent clash is retried once with a fresh id.\nThe new item is written to the corpus by the next `pack` (run by `tt kdb-track systematize`).\nSuccess: `{\"ok\":true,\"item\":{...}}` (including `file_name`). Use the `uuid` of the output when referencing the item as `backlog:<uuid>`. A `file_name` clash fails as `{\"ok\":false,\"error\":\"...\",\"requested_file_name\":\"...\",\"conflict\":{\"file_name\":\"...\",\"uuid\":\"...\",\"title\":\"...\"}}`.\n"+wsFlags,
		exCRUD,
		"`tt help kdb backlog list`\n`tt help kdb backlog get`\n`tt help kdb backlog update`\n`tt help kdb backlog resolve`",
	))

	clihelp.Register("kdb backlog list", page(
		"tt kdb backlog list",
		"List backlog items as JSON, optionally filtered, sorted and paged.",
		"Before creating a new item (use `--match`), to find open items for a phase or branch, or to count items by state or kind.",
		"Do not read the SQLite file or write SQL yourself. Use `get` for one item with a known uuid or key.",
		pre+"The work store of this branch is created from the corpus when it does not exist yet. "+emb,
		"`tt kdb backlog list [--phase P] [--branch B] [--state S] [--kind K] [--match REGEX] [--include-closed 1] [--sort KEY] [--order asc|desc] [--limit N] [--offset N]`\nFilters combine with AND. `--match` is a case-insensitive regular expression searched in `title`, `problem`, `slug` and `file_name`. By default `決着` and `取り下げ` items are excluded unless `--state` is given or `--include-closed 1` is set.\n`--sort` is one of `local_id`, `file_name`, `updated_at`, `created_at`, `state`, `title` (default order: `created_at`, then `file_name`). `--limit` >= 1, `--offset` >= 0.\nSuccess: `{\"ok\":true,\"total\":T,\"limit\":N|null,\"offset\":O,\"items\":[...]}`; `total` counts matches before limit and offset.\n"+wsFlags,
		"0 success (also when nothing matches)\n1 database error\n2 usage error (unknown flag, invalid regex, limit, offset, sort or order)",
		"`tt help kdb backlog get`\n`tt help kdb backlog add`",
	))

	clihelp.Register("kdb backlog get", page(
		"tt kdb backlog get",
		"Print one backlog item as JSON, addressed by its uuid, its file name or its position key.",
		"When a document references `backlog:<uuid>` and you need the full content, or when you know phase, branch and id.",
		"Do not use it to search; use `list` with filters.",
		pre+"The work store of this branch is created from the corpus when it does not exist yet. "+emb,
		"`tt kdb backlog get --uuid UUID`\n`tt kdb backlog get --file-name NAME`\n`tt kdb backlog get --phase P --branch B --id NNN`\n`file_name` is unique ignoring case, so it selects one item. When several selectors are given, they must all point at the same item; otherwise exit 1. `--id` is the position inside this branch's work store and can change after an import; prefer `--uuid` or `--file-name`.\nSuccess: `{\"ok\":true,\"item\":{...}}` with every column of the `items` table.\n"+wsFlags,
		"0 success\n1 item not found, uuid and key mismatch, or database error\n2 usage error (no selector, incomplete key, invalid uuid)",
		"`tt help kdb backlog list`\n`tt help kdb backlog update`",
	))

	clihelp.Register("kdb backlog update", page(
		"tt kdb backlog update",
		"Update selected fields of one existing backlog item. Only the fields you pass change; `updated_at` becomes today (UTC).",
		"To correct or extend a section, to record progress with `--append-history`, or to move the state between `未確認` and `確認中`.",
		"Do not use it to settle (`決着`) or withdraw (`取り下げ`) an item; use `resolve`. Do not use it to create an item.",
		pre+"The item exists. "+emb,
		"`tt kdb backlog update (--uuid UUID | --phase P --branch B --id NNN) [field flags]`\nAt least one field flag is required. Field flags replace the whole column: `--file-name` (must stay unique ignoring case; the corpus file keeps its uuid, and the next `pack` writes the new name into it), `--slug`, `--title`, `--state`, `--state-date`, `--kind`, `--ask-to`, `--due`, `--origin`, `--decision`, `--problem`, `--current-handling`, `--options`, `--questions`, `--after-decision`, `--history`.\n`--append-history TEXT` appends TEXT on a new line (cannot be combined with `--history`). `--state` accepts only `未確認` or `確認中`. `--state-date` is YYYY-MM-DD or empty to clear. `--title` must not be empty.\nSuccess: `{\"ok\":true,\"item\":{...}}`.\n"+wsFlags,
		"0 success\n1 item not found or database error\n2 usage error (no field flag, invalid value, closing state)",
		"`tt help kdb backlog get`\n`tt help kdb backlog resolve`",
	))

	clihelp.Register("kdb backlog resolve", page(
		"tt kdb backlog resolve",
		"Close a backlog item: set its state to `決着` (settled) or `取り下げ` (withdrawn), set `state_date` and `updated_at` to today (UTC), and optionally store the decision text.",
		"When the requester has decided, or the item is no longer relevant.",
		"For partial edits or history notes, use `update`.",
		pre+"The item exists. "+emb,
		"`tt kdb backlog resolve (--uuid UUID | --phase P --branch B --id NNN) --state STATE [--decision TEXT]`\n`--state` is `決着` or `取り下げ`. `--decision` replaces the `decision` column when given.\nSuccess: `{\"ok\":true,\"item\":{...}}`.\n"+wsFlags,
		"0 success\n1 item not found or database error\n2 usage error (invalid state)",
		"`tt help kdb backlog update`\n`tt help kdb backlog get`",
	))

	clihelp.Register("kdb backlog status", page(
		"tt kdb backlog status",
		"Report how the work store of this branch differs from its base (the state at the last import or write-back) and from the shared corpus, so you know whether `pack` will change the corpus.",
		"Before committing, after pulling, and as the status of the registry entry (`tt kdb-track status-all`).",
		"It changes files only when it must: it upgrades an older corpus layout, and it imports the corpus into a missing or never-imported work store. It writes the corpus only to upgrade an older corpus layout; in every other case it leaves the corpus untouched.",
		pre+"The first run after an upgrade migrates an older corpus layout (format_version 1 or 2) to format_version 3 and reports it under `notes`. "+emb,
		"`tt kdb backlog status`\n`added` counts items that are not in the base, `changed` counts items whose content differs from the base, and `deleted` counts base items that are no longer in the work store. `dirty` is true when one of them is above zero. `corpus_changed_since_import` is true when the corpus content differs from the content at the last import: the work store does not follow such a change by itself, so re-create the work store (delete its folder under `shared/kdb/backlog/data/`) to take it over.\n`warnings` lists files of the former layout (`data/items.json`, `data/backlog.sqlite`) that this version neither reads nor deletes.\nSuccess: `{\"ok\":true,\"data\":{\"dirty\":bool,\"item_count\":N,\"added\":N,\"changed\":N,\"deleted\":N,\"corpus_hash\":\"...\",\"db_hash\":\"...\",\"corpus_changed_since_import\":bool,\"reasons\":[...],\"warnings\":[...]}}`. Notes about a migration or an import are printed on stderr and listed under `notes`.\n"+layout+"\n"+wsFlags,
		"0 success (whether or not dirty)\n1 corpus or database error\n2 usage error",
		"`tt help kdb backlog pack`\n`tt help kdb-track`",
	))

	clihelp.Register("kdb backlog pack", page(
		"tt kdb backlog pack",
		"Write the work store of this branch back to the shared corpus. Only the items that changed since the last import or write-back are written, and only the base items that left the work store are removed.",
		"At the end of a work session (`tt kdb-track systematize` runs it for the builtin backlog), before committing the corpus.",
		"Do not edit corpus files by hand. Do not run it on a work store that was not imported from this corpus: the command refuses when the work store is missing or not imported.",
		pre+"The work store of this branch exists and was imported (run `status` first). "+emb,
		"`tt kdb backlog pack`\nFiles of items that did not change are not touched, so another branch's change to the same corpus survives. A new item is written to `items/<aa>/<bb>/<uuid>.json`; an item whose `file_name` changed keeps its file and gets the new name inside it. The corpus `manifest.json` is fixed (`{\"kdb\":\"backlog\",\"format_version\":3}`), so it cannot conflict in Git. After a successful write the base is updated to the written content.\nThe corpus is written before the base is updated; if the command fails in between, running it again finishes the work.\nSuccess: `{\"ok\":true,\"data\":{\"item_count\":N,\"written\":N,\"removed\":N,\"content_hash\":\"...\",\"corpus\":\"...\"}}`.\n"+wsFlags,
		exSync,
		"`tt help kdb backlog status`\n`tt help kdb-track`",
	))

	clihelp.Register("kdb backlog import-md", page(
		"tt kdb backlog import-md",
		"Convert legacy Markdown backlog files into rows of the work store of this branch (migration and re-import). Existing rows with the same logical key are replaced.",
		"One-time migration of `prompts/phases/<phase>/branches/<branch>/backlogs/<NNN>-<Slug>.md`, or re-importing a corrected legacy file.",
		"Not for creating new items (use `add`). The imported items reach the corpus with the next `pack`.",
		pre+"Each path contains `prompts/phases/<phase>/branches/<branch>/backlogs/<NNN>-<Slug>.md`. "+emb,
		"`tt kdb backlog import-md PATH [PATH ...]`\nEach PATH is a Markdown file or a directory (searched recursively for `*.md`; files outside the backlogs layout are skipped with a warning). Header lines `- 状態:`, `- 種類:`, `- 確かめる相手:`, `- いつまでに:`, `- 出どころ:` and sections such as `## 何が問題か` map to columns; unknown values become warnings.\nAn imported item gets a new uuid, and that uuid is also its `file_name`.\nSuccess: `{\"ok\":true,\"imported\":N,\"files\":N,\"warnings\":[...],\"keys\":[...]}`. Nothing is written on failure.\n"+wsFlags,
		"0 success\n1 two files map to one key, no files found, or database error\n2 usage error (path not found or outside the backlogs layout)",
		"`tt help kdb backlog list`\n`tt help kdb backlog pack`",
	))

	clihelp.Register("kdb backlog migrate-uuids", page(
		"tt kdb backlog migrate-uuids",
		"Assign a new uuid to every item of a JSON array file that lacks a valid one, and drop the legacy `logical_uuid` member. The output is a plain JSON array file for handover; no other operation reads it.",
		"Once, when an older items array has items without `uuid`.",
		"Do not use it on the SQLite work store or on the corpus. Existing valid uuids are never changed.",
		"A JSON array file readable by the caller (`--in -` reads stdin). Optional (this operation is not part of the main flow). "+emb,
		"`tt kdb backlog migrate-uuids --in FILE [--out FILE]`\nWithout `--out` the input file is rewritten in canonical form. The output records carry no `local_id`, and a record without `file_name` gets its uuid as `file_name`.\nSuccess: `{\"ok\":true,\"count\":N,\"assigned\":N,\"logical_uuid_removed\":N,\"out\":\"...\"}`.\n"+wsFlags,
		"0 success\n1 invalid JSON or write error\n2 usage error (missing `--in`, `--out -`)",
		"`tt help kdb backlog import-md`\n`tt help kdb backlog pack`",
	))
}
