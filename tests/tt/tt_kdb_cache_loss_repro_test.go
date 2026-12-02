package integration_test

// Reproduction tests for specification 033 (backlog cache loss), CLI level.
//
// REPRO-PIN: every test in this file pins the CURRENT behavior of `tt kdb backlog` and
// `tt kdb-track systematize` when the local SQLite cache and data/items.json are missing
// (for example in a fresh git worktree). They are not a statement of the desired behavior.
// When the behavior is fixed, flip the expectations.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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

func reproDBPath(ws string) string {
	return filepath.Join(ws, "shared", "kdb", "backlog", "data", "backlog.sqlite")
}

func reproDataJSON(ws string) string {
	return filepath.Join(ws, "shared", "kdb", "backlog", "data", "items.json")
}

func reproItemsDir(ws string) string {
	return filepath.Join(ws, "shared", "kdb", "backlog", "corpus", "items")
}

// reproListJSON returns the *.json file names of dir (nil when dir does not exist).
func reproListJSON(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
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

func reproAssertNoCacheWord(t *testing.T, label, raw string) {
	t.Helper()
	low := strings.ToLower(raw)
	for _, w := range []string{"cache", "lost", "deleted"} {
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
// cache and data/items.json are untracked.
func newSharedRepo(t *testing.T) string {
	t.Helper()
	requireGit(t)
	ws := newBacklogWorkspace(t, reproModule)
	blGitMust(t, ws, "init", "-q")
	mustWrite(t, filepath.Join(ws, ".gitignore"), "tmp/\nshared/kdb/*/data/\n")
	blAdd(t, ws, "first item")
	blAdd(t, ws, "second item")
	blSync(t, ws, "") // dump, merge, pack
	blGitMust(t, ws, "add", "-A")
	blGitMust(t, ws, "commit", "-q", "-m", "shared corpus")
	if lines := reproPorcelain(t, ws); len(lines) != 0 {
		t.Fatalf("the repository must be clean after the commit, got %v", lines)
	}
	if n := len(reproListJSON(t, reproItemsDir(ws))); n != 2 {
		t.Fatalf("corpus must hold 2 items, got %d", n)
	}
	return ws
}

// newWorktree adds a detached git worktree of repo. It has the committed corpus but neither
// backlog.sqlite nor data/ (both untracked in the repository).
func newWorktree(t *testing.T, repo string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), "wt")
	blGitMust(t, repo, "worktree", "add", "-q", "--detach", wt)
	reproRequireNoFile(t, reproDBPath(wt))
	reproRequireNoFile(t, filepath.Dir(reproDBPath(wt)))
	if n := len(reproListJSON(t, reproItemsDir(wt))); n != 2 {
		t.Fatalf("the worktree must hold the 2 committed items, got %d", n)
	}
	return wt
}

func TestKdbReproLostCacheReadCommands(t *testing.T) {
	// REPRO-PIN: with no cache, list/status succeed, get fails with a plain "item not found",
	// no output mentions the cache, and every command creates an empty database file.
	ws := newBacklogWorkspace(t, reproModule)
	reproRequireNoFile(t, reproDBPath(ws))

	m, raw, code := blRun(t, ws, "list")
	if code != 0 || m["ok"] != true || m["total"] != float64(0) {
		t.Fatalf("list: exit %d, %v\n%s", code, m, raw)
	}
	reproRequireFile(t, reproDBPath(ws))
	reproAssertNoCacheWord(t, "list", raw)
	t.Logf("list: exit %d, total=%v; the database file was created", code, m["total"])

	if err := os.Remove(reproDBPath(ws)); err != nil {
		t.Fatal(err)
	}
	m, raw, code = blRun(t, ws, "status")
	if code != 0 || m["ok"] != true {
		t.Fatalf("status: exit %d, %v\n%s", code, m, raw)
	}
	data := blData(m)
	if data["item_count"] != float64(0) || !reproHasReason(data, "corpus manifest missing") {
		t.Fatalf("status data: %v", data)
	}
	reproRequireFile(t, reproDBPath(ws))
	reproAssertNoCacheWord(t, "status", raw)
	t.Logf("status: exit %d, item_count=%v reasons=%v; the database file was created", code, data["item_count"], reproReasons(data))

	if err := os.Remove(reproDBPath(ws)); err != nil {
		t.Fatal(err)
	}
	m, raw, code = blRun(t, ws, "get", "--uuid", reproMissingUUID)
	errMsg, _ := m["error"].(string)
	if code != 1 || m["ok"] != false || !strings.Contains(errMsg, "item not found") {
		t.Fatalf("get: exit %d, %v\n%s", code, m, raw)
	}
	reproRequireFile(t, reproDBPath(ws))
	reproAssertNoCacheWord(t, "get", raw)
	t.Logf("get: exit %d, error=%q; the database file was created", code, errMsg)
}

func TestKdbReproLostCacheStatusInWorktree(t *testing.T) {
	// REPRO-PIN: in a fresh worktree status reports only a content difference, not the missing cache.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)

	m, raw, code := blRun(t, wt, "status")
	if code != 0 || m["ok"] != true {
		t.Fatalf("status: exit %d, %v\n%s", code, m, raw)
	}
	data := blData(m)
	if data["dirty"] != true || data["item_count"] != float64(0) || !reproHasReason(data, "db content differs from corpus") {
		t.Fatalf("status data: %v", data)
	}
	reproAssertNoCacheWord(t, "status", raw)
	t.Logf("status in a fresh worktree: dirty=%v item_count=%v reasons=%v", data["dirty"], data["item_count"], reproReasons(data))
}

func TestKdbReproLostCacheRestoreAndMerge(t *testing.T) {
	// REPRO-PIN: restore fails for a missing data/items.json while merge treats it as empty.
	ws := newBacklogWorkspace(t, reproModule)

	m, raw, code := blRun(t, ws, "restore")
	errMsg, _ := m["error"].(string)
	if code != 1 || !strings.Contains(errMsg, "data/items.json not found") {
		t.Fatalf("restore: exit %d, %v\n%s", code, m, raw)
	}
	t.Logf("restore without data/items.json: exit %d, error=%q", code, errMsg)

	blMustOK(t, ws, "dump")
	reproRequireNoFile(t, reproDataJSON(ws))
	mg := blData(blMustOK(t, ws, "merge"))
	if mg["restored"] != true {
		t.Fatalf("merge: %v", mg)
	}
	body, err := os.ReadFile(reproDataJSON(ws))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(body)) != "[]" {
		t.Fatalf("data/items.json = %q, want []", body)
	}
	t.Logf("merge without data/items.json succeeded (restored=%v) and wrote %q", mg["restored"], strings.TrimSpace(string(body)))
}

func TestKdbReproWorktreeSystematizeEmptiesCorpus(t *testing.T) {
	// REPRO-PIN: systematize in a fresh worktree (no cache, no data/items.json) reports success
	// and deletes every committed corpus item of that worktree.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)

	m, code := reproSystematize(t, wt)
	if code != 0 || m["ok"] != true {
		t.Fatalf("systematize: exit %d, %v", code, m)
	}
	entry := reproBacklogEntry(t, m)
	if entry["id"] != "backlog" || entry["ok"] != true || entry["action"] != "systematized" {
		t.Fatalf("entry: %v", entry)
	}
	cands, _ := m["add_candidates"].([]any)
	if len(cands) != 1 || cands[0] != reproCorpusPath {
		t.Fatalf("add_candidates = %v", m["add_candidates"])
	}

	if left := reproListJSON(t, reproItemsDir(wt)); len(left) != 0 {
		t.Fatalf("worktree corpus must be emptied, still has %v", left)
	}
	deleted := 0
	for _, l := range reproPorcelain(t, wt) {
		if strings.HasPrefix(l, " D") {
			deleted++
		}
	}
	if deleted != 2 {
		t.Fatalf("git status must list 2 deleted files, got %d: %v", deleted, reproPorcelain(t, wt))
	}
	manifest, err := os.ReadFile(filepath.Join(wt, "shared", "kdb", "backlog", "corpus", "manifest.json"))
	if err != nil || string(manifest) != blFixedManifest {
		t.Fatalf("manifest must stay the fixed content: %q (%v)", manifest, err)
	}

	// The original repository (which still has its cache) is untouched.
	if n := len(reproListJSON(t, reproItemsDir(repo))); n != 2 {
		t.Fatalf("original corpus must keep 2 items, got %d", n)
	}
	if lines := reproPorcelain(t, repo); len(lines) != 0 {
		t.Fatalf("original repository must stay clean, got %v", lines)
	}
	t.Logf("systematize in a fresh worktree: ok=%v action=%v; %d of 2 committed corpus files are now deleted; the original repository is unchanged",
		m["ok"], entry["action"], deleted)
}

func TestKdbReproCwdSelectsWorkspace(t *testing.T) {
	// REPRO-PIN: without --workspace the working directory becomes the workspace, so running
	// from a sub-directory creates a separate empty cache (and, with systematize, a separate empty corpus).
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
		t.Fatalf("status data: %v", data)
	}
	reproRequireFile(t, reproDBPath(sub))
	if got := reproFileSHA256(t, reproDBPath(repo)); got != rootDBHash {
		t.Fatalf("the root database must not change")
	}
	t.Logf("status from %s: item_count=%v reasons=%v; a separate cache was created there", sub, data["item_count"], reproReasons(data))

	out, stderr, code = runKdbTTIn(t, sub, blEnv(), "kdb-track", "systematize")
	m = reproFirstJSON(t, out, stderr, code)
	t.Logf("systematize from %s: exit %d\nstdout: %s\nstderr: %s", sub, code, out, stderr)
	if code != 0 || m["ok"] != true {
		t.Fatalf("systematize from sub-directory: exit %d, %v", code, m)
	}
	reproRequireFile(t, filepath.Join(sub, "shared", "kdb", "backlog", "corpus", "manifest.json"))
	if n := len(reproListJSON(t, reproItemsDir(repo))); n != 2 {
		t.Fatalf("root corpus must keep 2 items, got %d", n)
	}
	if lines := reproPorcelain(t, repo, reproCorpusPath); len(lines) != 0 {
		t.Fatalf("root corpus must stay clean, got %v", lines)
	}
}

func TestKdbReproUnsharedItemsLostWithCache(t *testing.T) {
	// REPRO-PIN: an item that was never packed disappears with the cache and nothing reports the loss.
	ws := newBacklogWorkspace(t, reproModule)
	blAdd(t, ws, "never shared")
	if m := blMustOK(t, ws, "list"); m["total"] != float64(1) {
		t.Fatalf("list before the loss: %v", m)
	}
	if err := os.Remove(reproDBPath(ws)); err != nil {
		t.Fatal(err)
	}

	m, raw, code := blRun(t, ws, "status")
	if code != 0 || blData(m)["item_count"] != float64(0) {
		t.Fatalf("status: exit %d, %v\n%s", code, m, raw)
	}
	reproAssertNoCacheWord(t, "status", raw)
	m2, raw2, code2 := blRun(t, ws, "list")
	if code2 != 0 || m2["total"] != float64(0) {
		t.Fatalf("list: exit %d, %v\n%s", code2, m2, raw2)
	}
	reproAssertNoCacheWord(t, "list", raw2)
	reproRequireNoFile(t, reproDataJSON(ws))
	reproRequireNoFile(t, filepath.Join(ws, "tmp", "kdb", "backlog", "items.json"))
	t.Logf("after the cache was removed: status item_count=%v, list total=%v; no data/items.json or dump holds the item",
		blData(m)["item_count"], m2["total"])
}

func TestKdbReproCorruptDatabaseFails(t *testing.T) {
	// REPRO-PIN (control): a corrupt database is reported as a failure and left untouched.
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
	t.Logf("list on a corrupt database: exit %d, error=%q", code, errMsg)
}

func TestKdbReproWorktreeRecoveryByUnpackRestore(t *testing.T) {
	// REPRO-PIN (control): unpack then restore rebuilds the cache, after which systematize skips;
	// a repository that still has its cache also skips. Nothing is deleted.
	repo := newSharedRepo(t)
	wt := newWorktree(t, repo)

	blMustOK(t, wt, "unpack")
	blMustOK(t, wt, "restore")
	if st := blData(blMustOK(t, wt, "status")); st["dirty"] != false || st["item_count"] != float64(2) {
		t.Fatalf("status after recovery: %v", st)
	}
	if l := blMustOK(t, wt, "list"); l["total"] != float64(2) {
		t.Fatalf("list after recovery: %v", l)
	}

	m, code := reproSystematize(t, wt)
	if code != 0 || m["ok"] != true {
		t.Fatalf("systematize in the recovered worktree: exit %d, %v", code, m)
	}
	if entry := reproBacklogEntry(t, m); entry["action"] != "skip" {
		t.Fatalf("recovered worktree entry: %v", entry)
	}
	if cands, _ := m["add_candidates"].([]any); len(cands) != 0 {
		t.Fatalf("add_candidates must be empty: %v", cands)
	}
	if n := len(reproListJSON(t, reproItemsDir(wt))); n != 2 {
		t.Fatalf("recovered worktree must keep 2 items, got %d", n)
	}

	m, code = reproSystematize(t, repo)
	if code != 0 || m["ok"] != true {
		t.Fatalf("systematize in the original repository: exit %d, %v", code, m)
	}
	if entry := reproBacklogEntry(t, m); entry["action"] != "skip" {
		t.Fatalf("original repository entry: %v", entry)
	}
	if lines := reproPorcelain(t, repo); len(lines) != 0 {
		t.Fatalf("original repository must stay clean, got %v", lines)
	}
	t.Logf("recovery by unpack and restore: systematize skips in both the worktree and the original repository; corpus untouched")
}
