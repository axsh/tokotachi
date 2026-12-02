package integration_test

// Reproduction tests for specification 033 (backlog cache loss), CLI level.
//
// The file names are kept from 033 for continuity. Specification 034 changed the behavior:
// a missing work store is imported from the corpus (it is never created empty), pack
// refuses without an imported work store, and a failed import leaves no store behind.
// Every test here pins that new expected behavior and fails when it regresses.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	reproModule      = "shared/kdb/backlog"
	reproCorpusPath  = "shared/kdb/backlog/corpus"
	reproMissingUUID = "00000000-0000-4000-8000-000000000000"
)

// reproDBPath is the work store of blBranch in the shared/kdb/backlog layout.
func reproDBPath(ws string) string {
	return filepath.Join(ws, "shared", "kdb", "backlog", "data", blBranchDir(), "backlog.sqlite")
}

func reproItemsDir(ws string) string {
	return filepath.Join(ws, "shared", "kdb", "backlog", "corpus", "items")
}

// reproRecordFiles lists the *.json files under dir (recursively) relative to dir, with
// slashes. It returns nil when dir does not exist.
func reproRecordFiles(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".json") {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return names
}

func reproFileSHA256(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func reproRequireFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%s must exist: %v", path, err)
	}
}

func reproRequireNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("%s must not exist (stat error: %v)", path, err)
	}
}

// runKdbTTIn runs tt with an explicit working directory (runKdbTT pins it to a temp dir).
func runKdbTTIn(t *testing.T, dir string, env []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(ttBinary(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	code := 0
	if err != nil {
		if cmd.ProcessState == nil {
			t.Fatalf("run %v: %v", args, err)
		}
		code = cmd.ProcessState.ExitCode()
	}
	return o.String(), e.String(), code
}

// reproFirstJSON parses the first JSON line of stdout on success and of stderr on failure.
func reproFirstJSON(t *testing.T, stdout, stderr string, code int) map[string]any {
	t.Helper()
	src := stdout
	if code != 0 {
		src = stderr
		if strings.TrimSpace(src) == "" {
			src = stdout
		}
	}
	return firstLineJSON(t, src)
}

// reproReasons returns the "reasons" strings of a status data object.
func reproReasons(data map[string]any) []string {
	var out []string
	raw, _ := data["reasons"].([]any)
	for _, r := range raw {
		if s, ok := r.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func reproHasReason(data map[string]any, want string) bool {
	for _, r := range reproReasons(data) {
		if r == want {
			return true
		}
	}
	return false
}

// reproSystematize runs `tt kdb-track systematize --workspace ws` from a neutral directory.
func reproSystematize(t *testing.T, ws string) (map[string]any, int) {
	t.Helper()
	out, stderr, code := runKdbTT(t, blEnv(), "kdb-track", "systematize", "--workspace", ws)
	t.Logf("systematize --workspace %s: exit %d\nstdout: %s\nstderr: %s", ws, code, out, stderr)
	return reproFirstJSON(t, out, stderr, code), code
}

// reproBacklogEntry returns entries[0] of a systematize result.
func reproBacklogEntry(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	entries, _ := m["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("want exactly one entry, got %v", m["entries"])
	}
	return entries[0].(map[string]any)
}

// reproAssertNoCacheWord checks that the output does not describe a cache. The
// word "deleted" is not checked: status reports a count of deleted items.
func reproAssertNoCacheWord(t *testing.T, label, raw string) {
	t.Helper()
	low := strings.ToLower(raw)
	for _, w := range []string{"cache", "lost"} {
		if strings.Contains(low, w) {
			t.Fatalf("%s output unexpectedly mentions %q:\n%s", label, w, raw)
		}
	}
}

// reproPorcelain returns the non-empty lines of `git status --porcelain [-- paths]`.
func reproPorcelain(t *testing.T, dir string, paths ...string) []string {
	t.Helper()
	args := []string{"status", "--porcelain"}
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	var lines []string
	for _, l := range strings.Split(blGitMust(t, dir, args...), "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, strings.TrimRight(l, "\r"))
		}
	}
	return lines
}

// newSharedRepo builds a git repository whose corpus holds two committed items.
// .gitignore holds "tmp/" and "shared/kdb/*/data/" as the real repository does, so the
// work stores are untracked.
func newSharedRepo(t *testing.T) string {
	t.Helper()
	requireGit(t)
	ws := newBacklogWorkspace(t, reproModule)
	blGitMust(t, ws, "init", "-q")
	mustWrite(t, filepath.Join(ws, ".gitignore"), "tmp/\nshared/kdb/*/data/\n")
	blAdd(t, ws, "first item")
	blAdd(t, ws, "second item")
	blMustOK(t, ws, "pack")
	blGitMust(t, ws, "add", "-A")
	blGitMust(t, ws, "commit", "-q", "-m", "shared corpus")
	if lines := reproPorcelain(t, ws); len(lines) != 0 {
		t.Fatalf("the repository must be clean after the commit, got %v", lines)
	}
	if n := len(reproRecordFiles(t, reproItemsDir(ws))); n != 2 {
		t.Fatalf("corpus must hold 2 record files, got %d", n)
	}
	return ws
}

// newWorktree adds a detached git worktree of repo. It has the committed corpus but no
// work store (the store is untracked in the repository).
func newWorktree(t *testing.T, repo string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), "wt")
	blGitMust(t, repo, "worktree", "add", "-q", "--detach", wt)
	reproRequireNoFile(t, reproDBPath(wt))
	reproRequireNoFile(t, filepath.Dir(reproDBPath(wt)))
	if n := len(reproRecordFiles(t, reproItemsDir(wt))); n != 2 {
		t.Fatalf("the worktree must hold the 2 committed records, got %d", n)
	}
	return wt
}

func TestKdbReproMissingStoreIsImportedNotEmpty(t *testing.T) {
	// A fresh worktree has no work store. Reads must import the corpus, never answer
	// from an empty store.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)

	m, raw, code := blRun(t, wt, "list")
	if code != 0 || m["ok"] != true || m["total"] != float64(2) {
		t.Fatalf("list in a fresh worktree: exit %d, %v\n%s", code, m, raw)
	}
	reproRequireFile(t, reproDBPath(wt))
	reproAssertNoCacheWord(t, "list", raw)

	m, raw, code = blRun(t, wt, "get", "--uuid", reproMissingUUID)
	errMsg, _ := m["error"].(string)
	if code != 1 || m["ok"] != false || !strings.Contains(errMsg, "item not found") {
		t.Fatalf("get: exit %d, %v\n%s", code, m, raw)
	}
	reproAssertNoCacheWord(t, "get", raw)
	t.Logf("list in a fresh worktree: total=2 after the import; get of a missing uuid: exit %d, error=%q", code, errMsg)
}

func TestKdbReproWorktreeStatusImportsCorpus(t *testing.T) {
	// A fresh worktree: status imports the corpus, so the store is clean and holds both items.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)

	m, raw, code := blRun(t, wt, "status")
	if code != 0 || m["ok"] != true {
		t.Fatalf("status: exit %d, %v\n%s", code, m, raw)
	}
	data := blData(m)
	if data["dirty"] != false || data["item_count"] != float64(2) || len(reproReasons(data)) != 0 {
		t.Fatalf("status data after the import: %v", data)
	}
	reproAssertNoCacheWord(t, "status", raw)
}

func TestKdbReproWorktreeSystematizeKeepsCorpus(t *testing.T) {
	// The former failure: systematize in a fresh worktree emptied the committed corpus.
	// Now the store is imported first, so nothing is written and nothing is deleted.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)

	m, code := reproSystematize(t, wt)
	if code != 0 || m["ok"] != true {
		t.Fatalf("systematize: exit %d, %v", code, m)
	}
	entry := reproBacklogEntry(t, m)
	if entry["id"] != "backlog" || entry["ok"] != true || entry["action"] != "skip" {
		t.Fatalf("entry must be a skip after the import: %v", entry)
	}
	if cands, _ := m["add_candidates"].([]any); len(cands) != 0 {
		t.Fatalf("add_candidates must be empty: %v", m["add_candidates"])
	}
	if n := len(reproRecordFiles(t, reproItemsDir(wt))); n != 2 {
		t.Fatalf("worktree corpus must keep 2 records, got %d", n)
	}
	if lines := reproPorcelain(t, wt, reproCorpusPath); len(lines) != 0 {
		t.Fatalf("worktree corpus must stay unchanged, git status lists %v", lines)
	}
	if lines := reproPorcelain(t, repo); len(lines) != 0 {
		t.Fatalf("original repository must stay clean, got %v", lines)
	}
}

func TestKdbReproPackRefusesWithoutStore(t *testing.T) {
	// pack without a work store must refuse and delete nothing from the corpus.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)

	m, raw, code := blRun(t, wt, "pack")
	errMsg, _ := m["error"].(string)
	if code != 1 || m["ok"] != false || !strings.Contains(errMsg, "work store not found") {
		t.Fatalf("pack without a work store: exit %d, %v\n%s", code, m, raw)
	}
	reproRequireNoFile(t, reproDBPath(wt))
	if n := len(reproRecordFiles(t, reproItemsDir(wt))); n != 2 {
		t.Fatalf("pack without a work store must not delete records, %d left", n)
	}
	if lines := reproPorcelain(t, wt, reproCorpusPath); len(lines) != 0 {
		t.Fatalf("pack without a work store must not touch the corpus: %v", lines)
	}
}

func TestKdbReproCorruptRecordFailsWithoutStore(t *testing.T) {
	// A corrupt committed record fails the import, and the failed import leaves no store.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)
	files := reproRecordFiles(t, reproItemsDir(wt))
	broken := filepath.Join(reproItemsDir(wt), filepath.FromSlash(files[0]))
	mustWrite(t, broken, "{broken")

	m, raw, code := blRun(t, wt, "list")
	if code != 1 || m["ok"] != false {
		t.Fatalf("list over a corrupt record: exit %d, %v\n%s", code, m, raw)
	}
	reproRequireNoFile(t, reproDBPath(wt))
	after, err := os.ReadFile(broken)
	if err != nil || string(after) != "{broken" {
		t.Fatalf("the corrupt record must stay untouched (%v)", err)
	}
}

func TestKdbReproCwdSelectsWorkspace(t *testing.T) {
	// Without --workspace the working directory is the workspace, so running from a
	// sub-directory creates a separate work store and corpus there. The root is untouched.
	repo := newSharedRepo(t)
	sub := filepath.Join(repo, "features", "x")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	rootDBHash := reproFileSHA256(t, reproDBPath(repo))

	out, stderr, code := runKdbTTIn(t, sub, blEnv(), "kdb", "backlog", "status")
	m := reproFirstJSON(t, out, stderr, code)
	if code != 0 || m["ok"] != true {
		t.Fatalf("status from sub-directory: exit %d, %v\n%s%s", code, m, out, stderr)
	}
	data := blData(m)
	if data["item_count"] != float64(0) || !reproHasReason(data, "corpus manifest missing") {
		t.Fatalf("status data in the sub-directory: %v", data)
	}
	reproRequireFile(t, reproDBPath(sub))
	if got := reproFileSHA256(t, reproDBPath(repo)); got != rootDBHash {
		t.Fatalf("the root work store must not change")
	}

	out, stderr, code = runKdbTTIn(t, sub, blEnv(), "kdb-track", "systematize")
	m = reproFirstJSON(t, out, stderr, code)
	t.Logf("systematize from %s: exit %d\nstdout: %s\nstderr: %s", sub, code, out, stderr)
	if code != 0 || m["ok"] != true {
		t.Fatalf("systematize from sub-directory: exit %d, %v", code, m)
	}
	reproRequireFile(t, filepath.Join(sub, "shared", "kdb", "backlog", "corpus", "manifest.json"))
	if n := len(reproRecordFiles(t, reproItemsDir(repo))); n != 2 {
		t.Fatalf("root corpus must keep 2 records, got %d", n)
	}
	if lines := reproPorcelain(t, repo, reproCorpusPath); len(lines) != 0 {
		t.Fatalf("root corpus must stay clean, got %v", lines)
	}
}

func TestKdbReproUnpackedItemNotInCorpusIsDroppedWithStore(t *testing.T) {
	// An item that was never packed exists only in the work store. Deleting the store
	// rebuilds it from the corpus, so the item is gone. This is the expected result:
	// the corpus is the source of truth, and pack is the only way to put an item there.
	ws := newBacklogWorkspace(t, reproModule)
	blAdd(t, ws, "never packed")
	if m := blMustOK(t, ws, "list"); m["total"] != float64(1) {
		t.Fatalf("list before the removal: %v", m)
	}
	if err := os.RemoveAll(filepath.Dir(reproDBPath(ws))); err != nil {
		t.Fatal(err)
	}

	m, raw, code := blRun(t, ws, "status")
	if code != 0 || blData(m)["item_count"] != float64(0) || !reproHasReason(blData(m), "corpus manifest missing") {
		t.Fatalf("status after the removal: exit %d, %v\n%s", code, m, raw)
	}
	reproAssertNoCacheWord(t, "status", raw)
	if l := blMustOK(t, ws, "list"); l["total"] != float64(0) {
		t.Fatalf("list after the removal: %v", l)
	}
	reproRequireNoFile(t, filepath.Join(ws, "shared", "kdb", "backlog", "corpus", "manifest.json"))
}

func TestKdbReproCorruptDatabaseFails(t *testing.T) {
	// A corrupt work store is reported as a failure and left untouched.
	ws := newBacklogWorkspace(t, reproModule)
	garbage := strings.Repeat("x", 1024)
	mustWrite(t, reproDBPath(ws), garbage)

	m, raw, code := blRun(t, ws, "list")
	errMsg, _ := m["error"].(string)
	if code != 1 || m["ok"] != false || !strings.Contains(errMsg, "failed to migrate the database") {
		t.Fatalf("list on a corrupt database: exit %d, %v\n%s", code, m, raw)
	}
	after, err := os.ReadFile(reproDBPath(ws))
	if err != nil || string(after) != garbage {
		t.Fatalf("the corrupt database file must stay untouched (%v)", err)
	}
}

func TestKdbReproFlatCorpusMigratesInWorktree(t *testing.T) {
	// A worktree still holds the format_version 2 layout (flat items/<file_name>.json).
	// The first status migrates it to the shard layout, and the store is imported.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)
	itemsDir := reproItemsDir(wt)
	for _, rel := range reproRecordFiles(t, itemsDir) {
		path := filepath.Join(itemsDir, filepath.FromSlash(rel))
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var rec map[string]any
		if err := json.Unmarshal(body, &rec); err != nil {
			t.Fatal(err)
		}
		mustWrite(t, filepath.Join(itemsDir, rec["file_name"].(string)+".json"), string(body))
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	manifestPath := filepath.Join(wt, "shared", "kdb", "backlog", "corpus", "manifest.json")
	mustWrite(t, manifestPath, strings.Replace(blFixedManifest, `"format_version": 3`, `"format_version": 2`, 1))

	m, raw, code := blRun(t, wt, "status")
	if code != 0 || m["ok"] != true {
		t.Fatalf("status over a flat corpus: exit %d, %v\n%s", code, m, raw)
	}
	notes, _ := m["notes"].([]any)
	if len(notes) == 0 || !strings.Contains(notes[0].(string), "from format_version 2 to 3") {
		t.Fatalf("the migration must be reported under notes: %v", m["notes"])
	}
	if st := blData(m); st["dirty"] != false || st["item_count"] != float64(2) {
		t.Fatalf("status after migration: %v", st)
	}
	entries, err := os.ReadDir(itemsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			t.Fatalf("a flat record file must not remain at the top of items/: %s", e.Name())
		}
	}
	for _, rel := range reproRecordFiles(t, itemsDir) {
		// rel is relative to items/, so the shard form is <aa>/<bb>/<uuid>.json.
		if strings.Count(rel, "/") != 2 {
			t.Fatalf("record %s is not at items/<aa>/<bb>/<uuid>.json", rel)
		}
	}
	if got, _ := os.ReadFile(manifestPath); string(got) != blFixedManifest {
		t.Fatalf("manifest after migration:\n%q", got)
	}
}
