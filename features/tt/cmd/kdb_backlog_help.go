package cmd

import "github.com/axsh/tokotachi/features/tt/internal/clihelp"

func init() {
	registerKdbBacklogHelp()
}

func registerKdbBacklogHelp() {
	const emb = "The backlog runs inside tt with an embedded SQLite engine; no sqlite3 CLI and no Python are required."
	const jsonNote = "Success: one JSON object on stdout (`{\"ok\":true,...}`). Failure: `{\"ok\":false,\"error\":\"...\",\"help\":\"tt kdb backlog <op> help\"}` on stdout."
	const wsFlags = "Common flags: `--workspace DIR`, `--registry FILE`. Environment overrides: `BL_ROOT`, `BL_DATA_DIR`, `BL_DB_PATH`, `BL_CORPUS_DIR`, `BL_TMP_DIR`, `BL_TODAY` (YYYY-MM-DD, tests only)."
	const pre = "Built-in backlog (always registered; optional override in `{workspace}/shared/kdb/registry.yaml` or `--registry`). Help pages need neither the registry nor the database. "
	exCRUD := "0 success\n1 item not found, key exists, or database error\n2 usage error (missing/invalid flag)"
	exPipe := "0 success\n1 invalid or missing input, corrupt corpus, or database error\n2 usage error (invalid flag)"

	clihelp.Register("kdb backlog", page(
		"tt kdb backlog",
		"Manage backlog items: provisional decisions, questions to confirm, and postponed matters. Items live in a local SQLite cache and are shared through a Git corpus.",
		"When specification work produces something that is decided provisionally, needs confirmation, or is postponed; to find or update such items.",
		"Do not create Markdown files for backlog items. Do not read or write the SQLite file directly.",
		pre+emb,
		"`tt kdb backlog <op> [flags]`\nItem operations: `add`, `list`, `get`, `update`, `resolve`, `import-md`, `migrate-uuids`.\nPipeline operations: `status`, `distill`, `dump`, `merge`, `pack`, `unpack`, `restore`.\nAllowed states: `未確認`, `確認中`, `決着`, `取り下げ`. Allowed kinds: `仮の決定`, `確認事項`, `先送り`.\nItems are identified by their uuid; reference an item in documents as `backlog:<uuid>`. `local_id` is a position inside the local database only: it is never stored in corpus files and is reassigned by `restore`, so do not use it as a reference.\nThe Git corpus holds one file per item, `items/<file_name>.json`, so that two clones adding different items never conflict.\n"+wsFlags+"\n"+jsonNote,
		"0 success\n1 operation failed\n2 usage error",
		"`tt help kdb backlog add`\n`tt help kdb backlog list`\n`tt help kdb backlog status`\n`tt help kdb-track`",
	))

	clihelp.Register("kdb backlog add", page(
		"tt kdb backlog add",
		"Insert a new backlog item (provisional decision, question to confirm, or postponed matter).",
		"When specification work produces something that is decided provisionally, needs confirmation, or is postponed. Run `list` first to avoid duplicates.",
		"Do not use it to change an existing item; use `update` or `resolve`. Do not create Markdown files for backlog items.",
		pre+"The logical key (phase, branch, id) must not exist yet; otherwise exit 1. "+emb,
		"`tt kdb backlog add --phase PHASE --branch BRANCH --title TEXT --kind KIND --file-name NAME [options]`\nRequired: `--phase`, `--branch` (directory names such as `000-foundation`), `--title` (non-empty), `--kind` (`仮の決定`, `確認事項` or `先送り`), `--file-name`.\n`file_name` names the corpus file `items/<file_name>.json`. Use ASCII letters, digits, dot, underscore and hyphen, 1 to 128 characters (not starting or ending with a dot, not a Windows device name such as `CON`). It must be unique ignoring case. Pick a name that tells what the item decides. If the name is taken the command fails with exit 1 and prints the existing item under `conflict`; choose a more specific name instead of appending a serial number.\nOptional: `--id NNN` (omit to use the next free id), `--slug`, `--ask-to`, `--due`, `--origin`, `--problem`, `--current-handling`, `--options`, `--questions`, `--after-decision`, `--history`, `--decision`, `--state` (default `未確認`), `--state-date YYYY-MM-DD` (default today UTC).\n`created_at` and `updated_at` are today; a new random RFC 4122 `uuid` is issued once and never changes. With `--id` omitted, a concurrent clash is retried once with a fresh id.\nSuccess: `{\"ok\":true,\"item\":{...}}` (including `file_name`). Use the `uuid` of the output when referencing the item as `backlog:<uuid>`. A `file_name` clash fails as `{\"ok\":false,\"error\":\"...\",\"requested_file_name\":\"...\",\"conflict\":{\"file_name\":\"...\",\"uuid\":\"...\",\"title\":\"...\"}}`.\n"+wsFlags,
		exCRUD,
		"`tt help kdb backlog list`\n`tt help kdb backlog get`\n`tt help kdb backlog update`\n`tt help kdb backlog resolve`",
	))

	clihelp.Register("kdb backlog list", page(
		"tt kdb backlog list",
		"List backlog items as JSON, optionally filtered, sorted and paged.",
		"Before creating a new item (use `--match`), to find open items for a phase or branch, or to count items by state or kind.",
		"Do not read the SQLite file or write SQL yourself. Use `get` for one item with a known uuid or key.",
		pre+"The local cache is current (`restore` after `unpack` on a fresh checkout). "+emb,
		"`tt kdb backlog list [--phase P] [--branch B] [--state S] [--kind K] [--match REGEX] [--include-closed 1] [--sort KEY] [--order asc|desc] [--limit N] [--offset N]`\nFilters combine with AND. `--match` is a case-insensitive regular expression searched in `title`, `problem`, `slug` and `file_name`. By default `決着` and `取り下げ` items are excluded unless `--state` is given or `--include-closed 1` is set.\n`--sort` is one of `local_id`, `file_name`, `updated_at`, `created_at`, `state`, `title` (default order: `created_at`, then `file_name`). `--limit` >= 1, `--offset` >= 0.\nSuccess: `{\"ok\":true,\"total\":T,\"limit\":N|null,\"offset\":O,\"items\":[...]}`; `total` counts matches before limit and offset.\n"+wsFlags,
		"0 success (also when nothing matches)\n1 database error\n2 usage error (unknown flag, invalid regex, limit, offset, sort or order)",
		"`tt help kdb backlog get`\n`tt help kdb backlog add`",
	))

	clihelp.Register("kdb backlog get", page(
		"tt kdb backlog get",
		"Print one backlog item as JSON, addressed by its uuid, its file name or its position key.",
		"When a document references `backlog:<uuid>` and you need the full content, or when you know phase, branch and id.",
		"Do not use it to search; use `list` with filters.",
		pre+"The local cache is current. "+emb,
		"`tt kdb backlog get --uuid UUID`\n`tt kdb backlog get --file-name NAME`\n`tt kdb backlog get --phase P --branch B --id NNN`\n`file_name` is unique ignoring case, so it selects one item. When several selectors are given, they must all point at the same item; otherwise exit 1. `--id` is the local position in this database and can change after `restore`; prefer `--uuid` or `--file-name`.\nSuccess: `{\"ok\":true,\"item\":{...}}` with every column of the `items` table.\n"+wsFlags,
		"0 success\n1 item not found, uuid and key mismatch, or database error\n2 usage error (no selector, incomplete key, invalid uuid)",
		"`tt help kdb backlog list`\n`tt help kdb backlog update`",
	))

	clihelp.Register("kdb backlog update", page(
		"tt kdb backlog update",
		"Update selected fields of one existing backlog item. Only the fields you pass change; `updated_at` becomes today (UTC).",
		"To correct or extend a section, to record progress with `--append-history`, or to move the state between `未確認` and `確認中`.",
		"Do not use it to settle (`決着`) or withdraw (`取り下げ`) an item; use `resolve`. Do not use it to create an item.",
		pre+"The item exists. "+emb,
		"`tt kdb backlog update (--uuid UUID | --phase P --branch B --id NNN) [field flags]`\nAt least one field flag is required. Field flags replace the whole column: `--file-name` (must stay unique ignoring case; after a rename the next `pack` renames the corpus file), `--slug`, `--title`, `--state`, `--state-date`, `--kind`, `--ask-to`, `--due`, `--origin`, `--decision`, `--problem`, `--current-handling`, `--options`, `--questions`, `--after-decision`, `--history`.\n`--append-history TEXT` appends TEXT on a new line (cannot be combined with `--history`). `--state` accepts only `未確認` or `確認中`. `--state-date` is YYYY-MM-DD or empty to clear. `--title` must not be empty.\nSuccess: `{\"ok\":true,\"item\":{...}}`.\n"+wsFlags,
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
		"Report whether the local backlog cache (SQLite) differs from the Git corpus, so you know whether distill, dump, merge and pack are needed.",
		"Before committing (if `dirty` is true run the four-step flow), after pulling, and as the status of the registry entry.",
		"It does not modify anything except creating an empty cache when none exists.",
		pre+emb,
		"`tt kdb backlog status`\nBoth hashes are computed from record contents: records sorted by `file_name` (ignoring case), each contributing its `file_name` and the SHA-256 of its canonical JSON; the result is the SHA-256 of the concatenation. `local_id` is not part of it. `dirty` is true when the corpus manifest is missing, the hashes differ, or `data/items.json` exists and differs from the database.\nSuccess: `{\"ok\":true,\"data\":{\"dirty\":bool,\"item_count\":N,\"corpus_hash\":\"...\",\"db_hash\":\"...\",\"data_hash\":\"...\",\"reasons\":[...]}}`.\n"+wsFlags,
		"0 success (whether or not dirty)\n1 database or corpus read error\n2 usage error",
		"`tt help kdb backlog distill`\n`tt help kdb backlog dump`\n`tt help kdb backlog unpack`",
	))

	clihelp.Register("kdb backlog distill", page(
		"tt kdb backlog distill",
		"Validate the backlog before it is shared: invalid states and kinds, empty titles, empty or malformed or duplicate `uuid`, and a `file_name` that is empty, malformed or duplicated ignoring case. Identical duplicates in `data/items.json` are collapsed.",
		"Step 1 of the four-step flow (distill, dump, merge, pack), and again after `merge` when it reported conflicts.",
		"It never repairs content except collapsing identical duplicate rows in `data/items.json`.",
		pre+emb,
		"`tt kdb backlog distill`\nChecks every database row and `data/items.json` when it exists. Allowed states: `未確認`, `確認中`, `決着`, `取り下げ`. Allowed kinds: `仮の決定`, `確認事項`, `先送り`.\nSuccess: `{\"ok\":true,\"data\":{\"db\":{...report},\"data_json\":{...report}|null}}`. On problems: `{\"ok\":false,\"error\":\"distill found problems\",\"reports\":[...]}`.\n"+wsFlags,
		"0 nothing to fix (or only identical duplicates collapsed)\n1 problems found\n2 usage error",
		"`tt help kdb backlog dump`\n`tt help kdb backlog merge`\n`tt help kdb backlog update`",
	))

	clihelp.Register("kdb backlog dump", page(
		"tt kdb backlog dump",
		"Export every item of the local cache as one JSON array to `tmp/kdb/backlog/items.json` (or `$BL_TMP_DIR/items.json`).",
		"Step 2 of the four-step flow. The dump is the current-local-state input of `merge`.",
		"The dump is a transient file under `tmp/`. Do not edit or commit it.",
		pre+emb,
		"`tt kdb backlog dump`\nRecords carry no `local_id`; they are sorted by `created_at`, then `file_name`, and written as a single JSON line.\nSuccess: `{\"ok\":true,\"data\":{\"path\":\"...\",\"item_count\":N}}`.\n"+wsFlags,
		"0 success (an empty database writes `[]`)\n1 database or write error\n2 usage error",
		"`tt help kdb backlog merge`\n`tt help kdb backlog distill`",
	))

	clihelp.Register("kdb backlog merge", page(
		"tt kdb backlog merge",
		"Union the dump (`tmp/kdb/backlog/items.json`) and the expanded corpus (`data/items.json`) into `data/items.json`, then restore the local cache from the result. The merge never decides which duplicate is right.",
		"Step 3 of the four-step flow, after `dump` (and `unpack` when you want teammates' items).",
		"Do not use it to edit content. If both sides differ for one uuid, resolve it explicitly with `--prefer`.",
		pre+"`dump` has produced `items.json` in the tmp directory. "+emb,
		"`tt kdb backlog merge [--prefer tmp|data]`\nRecords with the same uuid and identical content are kept once. The same uuid with different content (including a different `file_name`) is a conflict; the cache is not restored and `distill` fails until it is resolved. `--prefer tmp` keeps the local dump version, `--prefer data` keeps the corpus version for every conflicting uuid. Different uuids with the same `file_name` (ignoring case) are a `file_name` conflict reported under `merge.file_name_conflicts`; `--prefer` does not resolve it. Rename the local item with `update --uuid UUID --file-name NEW`, run `unpack` to bring the shared data back, then `dump` and `merge` again.\nSuccess: `{\"ok\":true,\"data\":{\"merge\":{count,collapsed,conflict_count,conflicts,file_name_conflicts,...},\"restored\":bool}}`. On conflicts the exit code is still 0: check `restored` (false) and `conflict_count` (> 0).\n"+wsFlags,
		"0 success (also when conflicts remain)\n1 missing dump or read/write error\n2 usage error (invalid flag or --prefer value)",
		"`tt help kdb backlog distill`\n`tt help kdb backlog pack`\n`tt help kdb backlog restore`",
	))

	clihelp.Register("kdb backlog pack", page(
		"tt kdb backlog pack",
		"Turn `data/items.json` into the Git-tracked corpus: one file `items/<file_name>.json` per record and a fixed `manifest.json`.",
		"Step 4 (last) of the four-step flow, when the result should be committed.",
		"Do not edit corpus files by hand. Do not pack while `distill` reports problems.",
		pre+"`data/items.json` exists and has no duplicate uuid or file_name. "+emb,
		"`tt kdb backlog pack`\nEach record becomes one file `items/<file_name>.json`: a single JSON object with `uuid` and `file_name`, without `local_id`. `manifest.json` is fixed (`{\"kdb\":\"backlog\",\"format_version\":2}`) and never changes while records change, so it cannot conflict in Git. Files whose content did not change are not rewritten; files that no longer belong to a record (including the legacy `chunk-NNNN.json` files of format_version 1) are removed. Packing a legacy corpus therefore migrates it.\nSuccess: `{\"ok\":true,\"data\":{\"item_count\":N,\"file_count\":N,\"written\":N,\"removed\":N,\"content_hash\":\"...\",\"corpus\":\"...\"}}`.\n"+wsFlags,
		exPipe,
		"`tt help kdb backlog unpack`\n`tt help kdb backlog status`\n`tt help kdb backlog distill`",
	))

	clihelp.Register("kdb backlog unpack", page(
		"tt kdb backlog unpack",
		"Expand the Git corpus into `data/items.json` (one JSON array, gitignored).",
		"After cloning or pulling, before `restore`, or before `merge` when you want to combine your local dump with the shared corpus.",
		"It overwrites `data/items.json` and does not touch the SQLite cache; run `restore` for that.",
		pre+"`corpus/manifest.json` exists, and every record file matches its file name, has no `local_id`, and has a unique `uuid` and `file_name`. A legacy corpus (format_version 1, with `chunk-NNNN.json` files) is still read and verified; its records get their `uuid` as `file_name`. "+emb,
		"`tt kdb backlog unpack`\nSuccess: `{\"ok\":true,\"data\":{\"item_count\":N,\"content_hash\":\"...\",\"out\":\"...\"}}`. A missing manifest, an invalid record file (the error names the file) or a legacy hash mismatch fails and leaves `data/items.json` unchanged.\n"+wsFlags,
		"0 success\n1 corpus missing or corrupt\n2 usage error",
		"`tt help kdb backlog restore`\n`tt help kdb backlog merge`\n`tt help kdb backlog status`",
	))

	clihelp.Register("kdb backlog restore", page(
		"tt kdb backlog restore",
		"Rebuild the local SQLite cache from `data/items.json`: delete every row and insert every item in one transaction. The table position `local_id` is not stored in the data, so it is reassigned: within each (phase, branch) records are numbered `000`, `001`, ... in order of `created_at`, then `uuid`.",
		"After `unpack` (fresh checkout or pull), and automatically at the end of a conflict-free `merge`.",
		"It discards all local rows that are not in `data/items.json`. Run `dump` and `merge` first if the cache has unshared changes.",
		pre+"`data/items.json` exists. "+emb,
		"`tt kdb backlog restore`\nSuccess: `{\"ok\":true,\"data\":{\"restored\":N,\"engine\":\"sqlite\"}}`. On any error the transaction is rolled back and the cache is unchanged.\n"+wsFlags,
		"0 success\n1 missing `data/items.json`, duplicate uuid or file_name, or database error\n2 usage error",
		"`tt help kdb backlog unpack`\n`tt help kdb backlog status`\n`tt help kdb backlog list`",
	))

	clihelp.Register("kdb backlog import-md", page(
		"tt kdb backlog import-md",
		"Convert legacy Markdown backlog files into rows of the backlog database (migration and re-import). Existing rows with the same logical key are replaced.",
		"One-time migration of `prompts/phases/<phase>/branches/<branch>/backlogs/<NNN>-<Slug>.md`, or re-importing a corrected legacy file.",
		"Not for creating new items (use `add`). Not a sync tool: the database is the source of truth after migration.",
		pre+"Each path contains `prompts/phases/<phase>/branches/<branch>/backlogs/<NNN>-<Slug>.md`. "+emb,
		"`tt kdb backlog import-md PATH [PATH ...]`\nEach PATH is a Markdown file or a directory (searched recursively for `*.md`; files outside the backlogs layout are skipped with a warning). Header lines `- 状態:`, `- 種類:`, `- 確かめる相手:`, `- いつまでに:`, `- 出どころ:` and sections such as `## 何が問題か` map to columns; unknown values become warnings.\nAn imported item gets a new uuid, and that uuid is also its `file_name`.\nSuccess: `{\"ok\":true,\"imported\":N,\"files\":N,\"warnings\":[...],\"keys\":[...]}`. Nothing is written on failure.\n"+wsFlags,
		"0 success\n1 two files map to one key, no files found, or database error\n2 usage error (path not found or outside the backlogs layout)",
		"`tt help kdb backlog list`\n`tt help kdb backlog distill`",
	))

	clihelp.Register("kdb backlog migrate-uuids", page(
		"tt kdb backlog migrate-uuids",
		"Assign a new uuid to every item of a JSON array file that lacks a valid one, and drop the legacy `logical_uuid` member.",
		"Once, when an older items array (for example a legacy `data/items.json`) has items without `uuid`.",
		"Do not use it on the SQLite cache directly; edit the JSON array, then `restore`. Existing valid uuids are never changed.",
		"A JSON array file readable by the caller (`--in -` reads stdin). Optional (this operation is not part of the main flow). "+emb,
		"`tt kdb backlog migrate-uuids --in FILE [--out FILE]`\nWithout `--out` the input file is rewritten in canonical form. The output records carry no `local_id`, and a record without `file_name` gets its uuid as `file_name`.\nSuccess: `{\"ok\":true,\"count\":N,\"assigned\":N,\"logical_uuid_removed\":N,\"out\":\"...\"}`.\n"+wsFlags,
		"0 success\n1 invalid JSON or write error\n2 usage error (missing `--in`, `--out -`)",
		"`tt help kdb backlog restore`\n`tt help kdb backlog distill`",
	))
}
