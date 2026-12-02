package integration_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// requireGit fails (never skips) when git is not installed.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is required for this test: %v", err)
	}
}

// blGit runs git in dir with a hermetic identity and returns the combined output and exit code.
func blGit(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	full := append([]string{"-c", "user.name=tester", "-c", "user.email=tester@example.com",
		"-c", "core.autocrlf=false", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if cmd.ProcessState == nil {
			t.Fatalf("git %v: %v", args, err)
		}
		code = cmd.ProcessState.ExitCode()
	}
	return string(out), code
}

func blGitMust(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, code := blGit(t, dir, args...)
	if code != 0 {
		t.Fatalf("git %v in %s: exit %d\n%s", args, dir, code, out)
	}
	return out
}

// blItemMaps returns the items of a list result as maps.
func blItemMaps(t *testing.T, m map[string]any) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, it := range m["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

func blDataJSONPath(ws string) string {
	return filepath.Join(ws, "features", "backlog", "data", "items.json")
}

func blCorpusDir(ws string) string {
	return filepath.Join(ws, "features", "backlog", "corpus")
}

func blWriteJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, path, string(raw))
}

// blSync refreshes data/items.json from the database and the previous data
// (dump, merge) and writes the corpus (pack). prefer is passed to merge when set.
func blSync(t *testing.T, ws, prefer string) {
	t.Helper()
	blMustOK(t, ws, "dump")
	if prefer != "" {
		blMustOK(t, ws, "merge", "--prefer", prefer)
	} else {
		blMustOK(t, ws, "merge")
	}
	blMustOK(t, ws, "pack")
}

func TestKdbBacklogHelpDescribesPerRecordCorpus(t *testing.T) {
	help := func(op string) string {
		t.Helper()
		args := []string{"help", "kdb", "backlog"}
		if op != "" {
			args = append(args, op)
		}
		out, stderr, code := runKdbTT(t, blEnv(), args...)
		if code != 0 {
			t.Fatalf("help %s: exit %d\n%s", op, code, stderr)
		}
		return out
	}
	ops := []string{"add", "list", "get", "update", "resolve", "status", "distill", "dump", "merge",
		"pack", "unpack", "restore", "import-md", "migrate-uuids"}
	for _, op := range ops {
		out := help(op)
		if strings.Contains(strings.ToLower(out), "chunk") {
			// Only the two operations that read or remove the old format may mention it, as legacy.
			if (op != "pack" && op != "unpack") || !strings.Contains(strings.ToLower(out), "legacy") {
				t.Errorf("%s help must not describe chunks (except as legacy in pack/unpack):\n%s", op, out)
			}
		}
	}
	mustHave := map[string][]string{
		"":              {"backlog:<uuid>", "local_id"},
		"add":           {"--file-name", "unique", "serial number"},
		"get":           {"--file-name"},
		"update":        {"--uuid", "--file-name"},
		"resolve":       {"--uuid"},
		"list":          {"file_name"},
		"pack":          {"format_version", "items/<file_name>.json", "file_count"},
		"status":        {"file_name"},
		"restore":       {"local_id", "reassign"},
		"merge":         {"file_name_conflicts"},
		"import-md":     {"file_name"},
		"migrate-uuids": {"file_name"},
	}
	for op, wants := range mustHave {
		out := help(op)
		for _, w := range wants {
			if !strings.Contains(out, w) {
				t.Errorf("help %q must mention %q", op, w)
			}
		}
	}
}

func TestKdbBacklogMergeFileNameConflict(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	local := blAdd(t, ws, "local item", "--file-name", "shared-name")
	blMustOK(t, ws, "dump")

	// Another clone added a different item (a different uuid) with the same name in another case.
	other := blAdd(t, newBacklogWorkspace(t, "features/backlog"), "remote item", "--file-name", "SHARED-NAME")
	blWriteJSON(t, blDataJSONPath(ws), []any{other})

	m, raw, code := blRun(t, ws, "merge")
	if code != 0 || m["ok"] != true {
		t.Fatalf("a file_name conflict reports through merge with exit 0: %d\n%s", code, raw)
	}
	d := blData(m)
	if d["restored"] != false {
		t.Fatalf("restored must be false: %v", d)
	}
	conflicts, _ := d["merge"].(map[string]any)["file_name_conflicts"].([]any)
	if len(conflicts) != 1 {
		t.Fatalf("file_name_conflicts = %v", conflicts)
	}
	seen := map[string]string{}
	for _, party := range conflicts[0].(map[string]any)["items"].([]any) {
		p := party.(map[string]any)
		seen[p["uuid"].(string)] = p["title"].(string)
	}
	if seen[local["uuid"].(string)] != "local item" || seen[other["uuid"].(string)] != "remote item" {
		t.Fatalf("both parties must be reported with uuid and title: %v", seen)
	}
	// --prefer resolves uuid conflicts only; the file_name conflict stays.
	m, _, code = blRun(t, ws, "merge", "--prefer", "tmp")
	if code != 0 || blData(m)["restored"] != false {
		t.Fatalf("--prefer must not resolve a file_name conflict: %d %v", code, m)
	}
	if _, _, code := blRun(t, ws, "pack"); code != 1 {
		t.Fatalf("pack with a file_name conflict must exit 1, got %d", code)
	}
	if _, _, code := blRun(t, ws, "distill"); code != 1 {
		t.Fatalf("distill with a file_name conflict must exit 1, got %d", code)
	}
}

func TestKdbBacklogRestoreReassignsLocalIDs(t *testing.T) {
	src := newBacklogWorkspace(t, "features/backlog")
	var recs []map[string]any
	for i, day := range []string{"2026-03-03", "2026-01-01", "2026-02-02"} {
		env := append(blEnv(), "BL_TODAY="+day)
		args := append(blAddArgs(fmt.Sprintf("item %d", i), fmt.Sprintf("restore-order-%d", i)), "--workspace", src)
		out, stderr, code := runKdbTT(t, env, append([]string{"kdb", "backlog"}, args...)...)
		if code != 0 {
			t.Fatalf("add: exit %d\n%s\n%s", code, out, stderr)
		}
		it := firstLineJSON(t, out)["item"].(map[string]any)
		delete(it, "local_id") // the table primary key is never stored
		recs = append(recs, it)
	}

	ws := newBacklogWorkspace(t, "features/backlog")
	blWriteJSON(t, blDataJSONPath(ws), recs)
	blMustOK(t, ws, "restore")

	items := blItemMaps(t, blMustOK(t, ws, "list", "--include-closed", "1", "--sort", "local_id"))
	if len(items) != 3 {
		t.Fatalf("restored %d items", len(items))
	}
	// local_id follows created_at: 2026-01-01 -> 000, 2026-02-02 -> 001, 2026-03-03 -> 002.
	want := []string{"item 1", "item 2", "item 0"}
	for i, it := range items {
		if it["local_id"] != fmt.Sprintf("%03d", i) || it["title"] != want[i] {
			t.Fatalf("position %d: %v (want title %s)", i, it, want[i])
		}
	}
}

func TestKdbBacklogGitMergeNoConflict(t *testing.T) {
	requireGit(t)
	// origin: registry, .gitignore, and a packed corpus holding one seed record.
	origin := newBacklogWorkspace(t, "features/backlog")
	mustWrite(t, filepath.Join(origin, ".gitignore"), "features/backlog/data/\ntmp/\n")
	seed := blAdd(t, origin, "seed item", "--file-name", "seed-record")
	blSync(t, origin, "")
	blGitMust(t, origin, "init", "-q")
	blGitMust(t, origin, "checkout", "-q", "-B", "main")
	blGitMust(t, origin, "add", "-A")
	blGitMust(t, origin, "commit", "-q", "-m", "seed")
	manifestBefore, err := os.ReadFile(filepath.Join(blCorpusDir(origin), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}

	clone := func(name string) string {
		dir := filepath.Join(t.TempDir(), name)
		blGitMust(t, origin, "clone", "-q", origin, dir)
		blMustOK(t, dir, "unpack")
		blMustOK(t, dir, "restore")
		return dir
	}
	r1, r2 := clone("r1"), clone("r2")

	// Scenario 1: different records added in two clones never conflict.
	blAdd(t, r1, "item x", "--file-name", "acs-implicit-tag-keeps-baseline")
	blSync(t, r1, "")
	blGitMust(t, r1, "add", "-A")
	blGitMust(t, r1, "commit", "-q", "-m", "add x")

	blAdd(t, r2, "item y", "--file-name", "manifest-stable-id-field-name")
	blSync(t, r2, "")
	blGitMust(t, r2, "add", "-A")
	blGitMust(t, r2, "commit", "-q", "-m", "add y")

	if out, code := blGit(t, r2, "pull", "--no-rebase", "--no-edit", r1, "main"); code != 0 || strings.Contains(out, "CONFLICT") {
		t.Fatalf("adding different records must merge cleanly: exit %d\n%s", code, out)
	}
	files := blCorpusFiles(t, r2)
	wantFiles := []string{"acs-implicit-tag-keeps-baseline.json", "manifest-stable-id-field-name.json", "seed-record.json"}
	if strings.Join(files, ",") != strings.Join(wantFiles, ",") {
		t.Fatalf("corpus/items after merge = %v, want %v", files, wantFiles)
	}
	manifestAfter, _ := os.ReadFile(filepath.Join(blCorpusDir(r2), "manifest.json"))
	if string(manifestAfter) != string(manifestBefore) || string(manifestAfter) != blFixedManifest {
		t.Fatalf("manifest.json must not change:\n%q\n%q", manifestBefore, manifestAfter)
	}

	// Scenario 2: unpack, dump and merge bring in the other clone's record; local_id stays unique.
	// Dump first: unpack overwrites data/items.json, dump writes to tmp/.
	blMustOK(t, r2, "dump")
	blMustOK(t, r2, "unpack")
	m := blData(blMustOK(t, r2, "merge"))
	if m["restored"] != true {
		t.Fatalf("merge must restore: %v", m)
	}
	items := blItemMaps(t, blMustOK(t, r2, "list", "--include-closed", "1"))
	ids := map[string]bool{}
	for _, it := range items {
		ids[it["local_id"].(string)] = true
	}
	if len(items) != 3 || len(ids) != 3 {
		t.Fatalf("want three items with distinct local_id: %v", items)
	}

	// Scenario 3: both clones change the same record; only that record's file conflicts.
	blMustOK(t, r1, "update", "--uuid", seed["uuid"].(string), "--title", "title from r1")
	blSync(t, r1, "tmp")
	blGitMust(t, r1, "add", "-A")
	blGitMust(t, r1, "commit", "-q", "-m", "r1 retitles seed")

	blMustOK(t, r2, "update", "--uuid", seed["uuid"].(string), "--title", "title from r2")
	blSync(t, r2, "tmp")
	blGitMust(t, r2, "add", "-A")
	blGitMust(t, r2, "commit", "-q", "-m", "r2 retitles seed")

	out, code := blGit(t, r2, "pull", "--no-rebase", "--no-edit", r1, "main")
	if code == 0 {
		t.Fatalf("changing the same line of the same record must conflict:\n%s", out)
	}
	conflicted := strings.Fields(blGitMust(t, r2, "diff", "--name-only", "--diff-filter=U"))
	if len(conflicted) != 1 || conflicted[0] != "features/backlog/corpus/items/seed-record.json" {
		t.Fatalf("only the changed record may conflict, got %v", conflicted)
	}
}

func TestKdbBacklogMigratesLegacyChunkCorpus(t *testing.T) {
	src := newBacklogWorkspace(t, "features/backlog")
	var arr []any
	for i := 0; i < 3; i++ {
		it := blAdd(t, src, fmt.Sprintf("legacy %d", i), "--file-name", fmt.Sprintf("src-%d", i))
		delete(it, "file_name") // the old format has no file_name; local_id is kept
		arr = append(arr, it)
	}
	chunk, err := json.MarshalIndent(arr, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	chunk = append(chunk, '\n')
	sum := sha256.Sum256(chunk)
	chunkSHA := hex.EncodeToString(sum[:])
	hashOfHashes := sha256.Sum256([]byte(chunkSHA))
	manifest := map[string]any{
		"kdb": "backlog", "format_version": 1, "content_hash": hex.EncodeToString(hashOfHashes[:]),
		"generated_at": "2026-11-18T00:00:00Z", "chunk_size": 100,
		"chunks": []any{map[string]any{"path": "items/chunk-0000.json", "kind": "items", "count": 3, "sha256": chunkSHA}},
	}

	ws := newBacklogWorkspace(t, "features/backlog")
	corpus := blCorpusDir(ws)
	mustWrite(t, filepath.Join(corpus, "items", "chunk-0000.json"), string(chunk))
	blWriteJSON(t, filepath.Join(corpus, "manifest.json"), manifest)

	u := blData(blMustOK(t, ws, "unpack"))
	if u["item_count"] != float64(3) {
		t.Fatalf("unpack of a legacy corpus: %v", u)
	}
	dataRaw, _ := os.ReadFile(blDataJSONPath(ws))
	if strings.Contains(string(dataRaw), "local_id") {
		t.Fatalf("data/items.json must not carry local_id:\n%s", dataRaw)
	}
	var recs []map[string]any
	if err := json.Unmarshal(dataRaw, &recs); err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if r["file_name"] != r["uuid"] {
			t.Fatalf("a legacy record must get file_name == uuid: %v", r)
		}
	}
	blMustOK(t, ws, "restore")
	before := blMustOK(t, ws, "list", "--include-closed", "1")["total"]

	p := blData(blMustOK(t, ws, "pack"))
	if p["item_count"] != float64(3) || p["file_count"] != float64(3) {
		t.Fatalf("pack: %v", p)
	}
	if _, err := os.Stat(filepath.Join(corpus, "items", "chunk-0000.json")); err == nil {
		t.Fatalf("the legacy chunk file must be removed by pack")
	}
	got, _ := os.ReadFile(filepath.Join(corpus, "manifest.json"))
	if string(got) != blFixedManifest {
		t.Fatalf("manifest after migration:\n%q", got)
	}
	var uuids []string
	for _, r := range recs {
		uuids = append(uuids, r["uuid"].(string)+".json")
	}
	sort.Strings(uuids)
	if names := blCorpusFiles(t, ws); strings.Join(names, ",") != strings.Join(uuids, ",") {
		t.Fatalf("corpus/items = %v, want %v", names, uuids)
	}
	if p2 := blData(blMustOK(t, ws, "pack")); p2["written"] != float64(0) {
		t.Fatalf("second pack must write nothing: %v", p2)
	}
	st := blData(blMustOK(t, ws, "status"))
	if st["dirty"] != false || st["corpus_hash"] != st["db_hash"] {
		t.Fatalf("status after migration: %v", st)
	}
	if after := blMustOK(t, ws, "list", "--include-closed", "1")["total"]; after != before {
		t.Fatalf("item count changed by migration: %v -> %v", before, after)
	}
}

func TestKdbBacklogRejectsHandEditedRecordFiles(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	it := blAdd(t, ws, "hand edited", "--file-name", "hand-edited")
	blSync(t, ws, "")
	path := filepath.Join(blCorpusDir(ws), "items", "hand-edited.json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(original, &rec); err != nil {
		t.Fatal(err)
	}
	if rec["uuid"] != it["uuid"] {
		t.Fatalf("record file: %v", rec)
	}

	mutations := map[string]func(map[string]any){
		"file_name differs from the file name": func(m map[string]any) { m["file_name"] = "other-name" },
		"local_id was added":                   func(m map[string]any) { m["local_id"] = "000" },
	}
	for label, mutate := range mutations {
		edited := map[string]any{}
		for k, v := range rec {
			edited[k] = v
		}
		mutate(edited)
		blWriteJSON(t, path, edited)
		for _, op := range []string{"unpack", "status"} {
			m, raw, code := blRun(t, ws, op)
			if code != 1 || m["ok"] != false || !strings.Contains(m["error"].(string), "hand-edited.json") {
				t.Errorf("%s after %q: want exit 1 naming the file, got %d\n%s", op, label, code, raw)
			}
		}
		mustWrite(t, path, string(original))
	}
	blMustOK(t, ws, "status") // the untouched file is accepted again
}
