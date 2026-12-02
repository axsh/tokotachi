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
	ops := []string{"add", "list", "get", "update", "resolve", "status", "pack", "import-md", "migrate-uuids"}
	for _, op := range ops {
		if out := help(op); strings.Contains(strings.ToLower(out), "chunk") {
			t.Errorf("%s help must not describe the former chunk layout:\n%s", op, out)
		}
	}
	mustHave := map[string][]string{
		"":              {"backlog:<uuid>", "local_id"},
		"add":           {"--file-name", "unique", "serial number"},
		"get":           {"--file-name"},
		"update":        {"--uuid", "--file-name"},
		"resolve":       {"--uuid"},
		"list":          {"file_name"},
		"pack":          {"format_version", "items/<aa>/<bb>/<uuid>.json"},
		"status":        {"format_version 3", "notes"},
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

func TestKdbBacklogGitMergeNoConflict(t *testing.T) {
	requireGit(t)
	// origin: registry, .gitignore, and a packed corpus holding one seed record.
	origin := newBacklogWorkspace(t, "features/backlog")
	mustWrite(t, filepath.Join(origin, ".gitignore"), "features/backlog/data/\ntmp/\n")
	seed := blAdd(t, origin, "seed item", "--file-name", "seed-record")
	blMustOK(t, origin, "pack")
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
		return dir
	}
	r1, r2 := clone("r1"), clone("r2")

	// Scenario 1: records added in two clones never conflict. Each clone imports the
	// corpus on its first command and then writes only its own record.
	x := blAdd(t, r1, "item x", "--file-name", "item-x")
	blMustOK(t, r1, "pack")
	blGitMust(t, r1, "add", "-A")
	blGitMust(t, r1, "commit", "-q", "-m", "add x")

	y := blAdd(t, r2, "item y", "--file-name", "item-y")
	blMustOK(t, r2, "pack")
	blGitMust(t, r2, "add", "-A")
	blGitMust(t, r2, "commit", "-q", "-m", "add y")

	if out, code := blGit(t, r2, "pull", "--no-rebase", "--no-edit", r1, "main"); code != 0 || strings.Contains(out, "CONFLICT") {
		t.Fatalf("adding different records must merge cleanly: exit %d\n%s", code, out)
	}
	wantFiles := []string{
		blShardRel(seed["uuid"].(string)),
		blShardRel(x["uuid"].(string)),
		blShardRel(y["uuid"].(string)),
	}
	sort.Strings(wantFiles)
	if got := blCorpusFiles(t, r2); strings.Join(got, ",") != strings.Join(wantFiles, ",") {
		t.Fatalf("corpus files after merge = %v, want %v", got, wantFiles)
	}
	manifestAfter, _ := os.ReadFile(filepath.Join(blCorpusDir(r2), "manifest.json"))
	if string(manifestAfter) != string(manifestBefore) || string(manifestAfter) != blFixedManifest {
		t.Fatalf("manifest.json must not change:\n%q\n%q", manifestBefore, manifestAfter)
	}

	// Scenario 2: the work store of r2 was filled before the pull, so it does not hold x.
	// Removing it makes the next command import the merged corpus, with distinct local_id values.
	if err := os.RemoveAll(blStoreDir(r2)); err != nil {
		t.Fatal(err)
	}
	items := blItemMaps(t, blMustOK(t, r2, "list", "--include-closed", "1"))
	ids := map[string]bool{}
	for _, it := range items {
		ids[it["local_id"].(string)] = true
	}
	if len(items) != 3 || len(ids) != 3 {
		t.Fatalf("want three items with distinct local_id after import: %v", items)
	}

	// Scenario 3: both clones change the same record; only that record's file conflicts.
	blMustOK(t, r1, "update", "--uuid", seed["uuid"].(string), "--title", "title from r1")
	blMustOK(t, r1, "pack")
	blGitMust(t, r1, "add", "-A")
	blGitMust(t, r1, "commit", "-q", "-m", "r1 retitles seed")

	blMustOK(t, r2, "update", "--uuid", seed["uuid"].(string), "--title", "title from r2")
	blMustOK(t, r2, "pack")
	blGitMust(t, r2, "add", "-A")
	blGitMust(t, r2, "commit", "-q", "-m", "r2 retitles seed")

	out, code := blGit(t, r2, "pull", "--no-rebase", "--no-edit", r1, "main")
	if code == 0 {
		t.Fatalf("changing the same record in two clones must conflict:\n%s", out)
	}
	conflicted := strings.Fields(blGitMust(t, r2, "diff", "--name-only", "--diff-filter=U"))
	want := "features/backlog/corpus/" + blShardRel(seed["uuid"].(string))
	if len(conflicted) != 1 || conflicted[0] != want {
		t.Fatalf("only the changed record may conflict, want [%s], got %v", want, conflicted)
	}
}

func TestKdbBacklogMigratesLegacyChunkCorpus(t *testing.T) {
	src := newBacklogWorkspace(t, "features/backlog")
	var arr []any
	var uuids []string
	for i := 0; i < 3; i++ {
		it := blAdd(t, src, fmt.Sprintf("legacy %d", i), "--file-name", fmt.Sprintf("src-%d", i))
		delete(it, "file_name") // the old format has no file_name; local_id is kept
		arr = append(arr, it)
		uuids = append(uuids, it["uuid"].(string))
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

	// The first status migrates the corpus to the shard layout and imports it.
	m, raw, code := blRun(t, ws, "status")
	if code != 0 || m["ok"] != true {
		t.Fatalf("status over a legacy corpus: exit %d\n%s", code, raw)
	}
	if !blHasNote(m, "migrated from format_version 1 to 3") {
		t.Fatalf("status must report the migration under notes: %v", m["notes"])
	}
	st := blData(m)
	if st["dirty"] != false || st["item_count"] != float64(3) {
		t.Fatalf("status after migration: %v", st)
	}
	if _, err := os.Stat(filepath.Join(corpus, "items", "chunk-0000.json")); err == nil {
		t.Fatalf("the legacy chunk file must be removed by the migration")
	}
	got, _ := os.ReadFile(filepath.Join(corpus, "manifest.json"))
	if string(got) != blFixedManifest {
		t.Fatalf("manifest after migration:\n%q", got)
	}
	want := make([]string, 0, len(uuids))
	for _, u := range uuids {
		want = append(want, blShardRel(u))
	}
	sort.Strings(want)
	if names := blCorpusFiles(t, ws); strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("corpus files = %v, want %v", names, want)
	}

	// A second run has nothing left to migrate.
	m2 := blMustOK(t, ws, "status")
	if blHasNote(m2, "migrated") {
		t.Fatalf("the second status must not migrate again: %v", m2["notes"])
	}
	if n := blMustOK(t, ws, "list", "--include-closed", "1")["total"]; n != float64(3) {
		t.Fatalf("item count after migration = %v, want 3", n)
	}
}

// blHasNote reports whether one of the notes of a command result contains sub.
func blHasNote(m map[string]any, sub string) bool {
	notes, _ := m["notes"].([]any)
	for _, n := range notes {
		if s, ok := n.(string); ok && strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestKdbBacklogRejectsHandEditedRecordFiles(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	it := blAdd(t, ws, "hand edited", "--file-name", "hand-edited")
	uuid := it["uuid"].(string)
	blMustOK(t, ws, "pack")
	path := filepath.Join(blCorpusDir(ws), filepath.FromSlash(blShardRel(uuid)))
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal(original, &rec); err != nil {
		t.Fatal(err)
	}
	if rec["uuid"] != uuid {
		t.Fatalf("record file: %v", rec)
	}

	mutations := map[string]func(map[string]any){
		"local_id was added":                 func(m map[string]any) { m["local_id"] = "000" },
		"uuid does not match the shard path": func(m map[string]any) { m["uuid"] = "550e8400-e29b-41d4-a716-446655440000" },
	}
	for label, mutate := range mutations {
		edited := map[string]any{}
		for k, v := range rec {
			edited[k] = v
		}
		mutate(edited)
		blWriteJSON(t, path, edited)
		m, raw, code := blRun(t, ws, "status")
		if code != 1 || m["ok"] != false || !strings.Contains(m["error"].(string), uuid+".json") {
			t.Errorf("status after %q: want exit 1 naming the file, got %d\n%s", label, code, raw)
		}
		mustWrite(t, path, string(original))
	}
	blMustOK(t, ws, "status") // the untouched file is accepted again
}
