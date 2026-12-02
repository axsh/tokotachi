package integration_test

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// blFixedManifest is the whole manifest.json of a format_version 3 corpus.
const blFixedManifest = "{\n  \"kdb\": \"backlog\",\n  \"format_version\": 3\n}\n"

const blPhase = "000-foundation"
const blBranch = "main"

// backlogRegistry returns a registry containing only the builtin backlog entry
// rooted at module (for example "features/backlog" or "scripts/kdb/backlog").
// The registry format still requires the distill, dump and merge commands for every
// entry; the builtin backlog ignores them.
func backlogRegistry(module string) string {
	return "version: 1\nkdbs:\n" +
		"  - id: backlog\n" +
		"    module_path: " + module + "\n" +
		"    corpus_path: " + module + "/corpus\n" +
		"    status_cmd: echo unused\n" +
		"    distill_cmd: echo unused\n" +
		"    dump_cmd: echo unused\n" +
		"    merge_cmd: echo unused\n" +
		"    pack_cmd: echo unused\n"
}

func newBacklogWorkspace(t *testing.T, module string) string {
	t.Helper()
	ws := t.TempDir()
	mustWrite(t, filepath.Join(ws, "shared", "kdb", "registry.yaml"), backlogRegistry(module))
	return ws
}

// blEnv is the process environment with BL_* overrides removed and BL_TODAY pinned.
func blEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "BL_") || strings.HasPrefix(kv, "KDB_REGISTRY=") || strings.HasPrefix(kv, "TT_WORKSPACE=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "BL_TODAY=2026-11-18", "BL_BRANCH="+blBranch)
}

// blRun runs `tt kdb backlog <args...> --workspace ws` and returns the first JSON line.
func blRun(t *testing.T, ws string, args ...string) (map[string]any, string, int) {
	t.Helper()
	return blRunEnv(t, blEnv(), ws, args...)
}

func blRunEnv(t *testing.T, env []string, ws string, args ...string) (map[string]any, string, int) {
	t.Helper()
	full := append([]string{"kdb", "backlog"}, args...)
	full = append(full, "--workspace", ws)
	out, stderr, code := runKdbTT(t, env, full...)
	jsonSrc := out
	if code != 0 {
		jsonSrc = stderr
		if strings.TrimSpace(jsonSrc) == "" {
			jsonSrc = out
		}
	}
	return firstLineJSON(t, jsonSrc), out + stderr, code
}

func blMustOK(t *testing.T, ws string, args ...string) map[string]any {
	t.Helper()
	m, raw, code := blRun(t, ws, args...)
	if code != 0 || m["ok"] != true {
		t.Fatalf("backlog %v: exit %d\n%s", args, code, raw)
	}
	return m
}

// blFileNameFor derives a stable, valid file_name from a title.
func blFileNameFor(title string) string {
	sum := sha1.Sum([]byte(title))
	return "t-" + hex.EncodeToString(sum[:])[:12]
}

// blAdd adds an item. When extra has no --file-name, a name derived from the
// title is passed (the flag is required).
func blAdd(t *testing.T, ws, title string, extra ...string) map[string]any {
	t.Helper()
	args := append([]string{"add", "--phase", blPhase, "--branch", blBranch, "--title", title, "--kind", "確認事項"}, extra...)
	hasName := false
	for _, a := range extra {
		if a == "--file-name" {
			hasName = true
		}
	}
	if !hasName {
		args = append(args, "--file-name", blFileNameFor(title))
	}
	return blMustOK(t, ws, args...)["item"].(map[string]any)
}

// blAddArgs is the argument list of a bare add with an explicit file name.
func blAddArgs(title, fileName string) []string {
	return []string{"add", "--phase", blPhase, "--branch", blBranch, "--title", title, "--kind", "確認事項", "--file-name", fileName}
}

// blBranchDir is the work-store folder of blBranch: the name itself (it has no
// characters to replace) followed by "-" and the first 8 hex digits of its SHA-256.
func blBranchDir() string {
	sum := sha256.Sum256([]byte(blBranch))
	return blBranch + "-" + hex.EncodeToString(sum[:])[:8]
}

// blStoreDir is the work-store folder of blBranch in the default features/backlog layout.
func blStoreDir(ws string) string {
	return filepath.Join(ws, "features", "backlog", "data", blBranchDir())
}

// blShardRel is the corpus path of a record: items/<aa>/<bb>/<uuid>.json, where aa and
// bb are the first four hex digits of the uuid.
func blShardRel(uuid string) string {
	return "items/" + uuid[0:2] + "/" + uuid[2:4] + "/" + uuid + ".json"
}

// blCorpusFiles lists every file under corpus/items of the default layout, relative to
// the corpus directory with slashes, sorted.
func blCorpusFiles(t *testing.T, ws string) []string {
	t.Helper()
	root := blCorpusDir(ws)
	var names []string
	err := filepath.WalkDir(filepath.Join(root, "items"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk corpus/items: %v", err)
	}
	sort.Strings(names)
	return names
}

func blKeyArgs(it map[string]any) []string {
	return []string{"--phase", it["phase"].(string), "--branch", it["branch"].(string), "--id", it["local_id"].(string)}
}

func blData(m map[string]any) map[string]any { return m["data"].(map[string]any) }

func TestKdbBacklogHelpWithoutDB(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	ops := []string{"add", "list", "get", "update", "resolve", "status", "pack", "import-md", "migrate-uuids"}
	for _, op := range ops {
		for _, via := range [][]string{
			{"kdb", "backlog", op, "help", "--workspace", ws},
			{"kdb", "backlog", op, "--help", "--workspace", ws},
			{"help", "kdb", "backlog", op},
		} {
			out, stderr, code := runKdbTT(t, blEnv(), via...)
			if code != 0 {
				t.Fatalf("%v: exit %d\n%s\n%s", via, code, out, stderr)
			}
			for _, h := range []string{"## Purpose", "## When to use", "## When not to use", "## Preconditions",
				"## Input and output", "## Exit codes", "## Read next"} {
				if !strings.Contains(out, h) {
					t.Errorf("%v: missing %s", via, h)
				}
			}
			if !strings.Contains(out, "# tt kdb backlog "+op) {
				t.Errorf("%v: wrong page title:\n%s", via, out)
			}
			if strings.Contains(strings.ToLower(out), "python3") {
				t.Errorf("%v: help must not require Python:\n%s", via, out)
			}
		}
	}
	out, _, code := runKdbTT(t, blEnv(), "kdb", "backlog", "help", "--workspace", ws)
	if code != 0 || !strings.Contains(out, "# tt kdb backlog") {
		t.Fatalf("parent help: exit %d\n%s", code, out)
	}
	// Help must work even without a registry and must not create a database.
	empty := t.TempDir()
	if _, _, code := runKdbTT(t, blEnv(), "kdb", "backlog", "add", "help", "--workspace", empty); code != 0 {
		t.Fatalf("help without registry: exit %d", code)
	}
	for _, dir := range []string{ws, empty} {
		matches, _ := filepath.Glob(filepath.Join(dir, "features", "backlog", "data", "*"))
		if len(matches) != 0 {
			t.Fatalf("help created files: %v", matches)
		}
	}
}

func TestKdbBacklogFailureJSONHasOpHelpHint(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	m, raw, code := blRun(t, ws, "add", "--phase", blPhase, "--bogus", "x")
	if code != 2 || m["ok"] != false {
		t.Fatalf("want exit 2 ok=false, got %d\n%s", code, raw)
	}
	if m["help"] != "tt kdb backlog add help" {
		t.Fatalf("help hint = %v", m["help"])
	}
	m, _, code = blRun(t, ws, "add", "--phase", blPhase)
	if code != 2 || !strings.Contains(m["error"].(string), "missing required flag --branch") {
		t.Fatalf("missing flag: %d %v", code, m)
	}
	m, _, code = blRun(t, ws, "nope")
	if code != 2 || m["help"] != "tt kdb backlog help" {
		t.Fatalf("unknown op: %d %v", code, m)
	}
}

func TestKdbBacklogCRUD(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")

	a := blAdd(t, ws, "first question", "--problem", "RLS?", "--slug", "rls")
	if a["local_id"] != "000" || a["state"] != "未確認" || a["state_date"] != "2026-11-18" ||
		a["created_at"] != "2026-11-18" || a["updated_at"] != "2026-11-18" || a["problem"] != "RLS?" {
		t.Fatalf("add defaults wrong: %v", a)
	}
	uuid, _ := a["uuid"].(string)
	if len(uuid) != 36 {
		t.Fatalf("uuid = %q", uuid)
	}
	b := blAdd(t, ws, "second", "--kind", "先送り")
	if b["local_id"] != "001" {
		t.Fatalf("auto id: %v", b)
	}

	if a["file_name"] != blFileNameFor("first question") || b["file_name"] != blFileNameFor("second") {
		t.Fatalf("file_name not stored as given: %v %v", a["file_name"], b["file_name"])
	}

	// Duplicate explicit id fails with exit 1.
	m, _, code := blRun(t, ws, "add", "--phase", blPhase, "--branch", blBranch, "--title", "dup", "--kind", "先送り",
		"--id", "000", "--file-name", "dup-by-id")
	if code != 1 || m["ok"] != false {
		t.Fatalf("duplicate id: %d %v", code, m)
	}

	// --file-name is required, and a malformed one is a usage error.
	if _, _, code := blRun(t, ws, "add", "--phase", blPhase, "--branch", blBranch, "--title", "x", "--kind", "先送り"); code != 2 {
		t.Fatalf("add without --file-name: want exit 2, got %d", code)
	}
	for _, bad := range []string{"has space", "日本語", ".hidden", "trailing.", "CON", "a/b"} {
		if _, _, code := blRun(t, ws, blAddArgs("bad name", bad)...); code != 2 {
			t.Fatalf("file_name %q: want exit 2, got %d", bad, code)
		}
	}

	// The unique constraint ignores case; the failure JSON names the existing item.
	m, raw, code := blRun(t, ws, blAddArgs("third", strings.ToUpper(blFileNameFor("second")))...)
	if code != 1 || m["ok"] != false {
		t.Fatalf("file_name clash: want exit 1, got %d\n%s", code, raw)
	}
	conflict, _ := m["conflict"].(map[string]any)
	if conflict["file_name"] != b["file_name"] || conflict["uuid"] != b["uuid"] || conflict["title"] != "second" ||
		m["requested_file_name"] != strings.ToUpper(blFileNameFor("second")) ||
		!strings.Contains(m["error"].(string), "unique") {
		t.Fatalf("clash report: %v", m)
	}
	if n := blMustOK(t, ws, "list")["total"]; n != float64(2) {
		t.Fatalf("a failed add must not insert: total=%v", n)
	}

	// get by file name (ignoring case).
	gn := blMustOK(t, ws, "get", "--file-name", strings.ToUpper(a["file_name"].(string)))["item"].(map[string]any)
	if gn["uuid"] != a["uuid"] {
		t.Fatalf("get --file-name: %v", gn)
	}

	// list
	l := blMustOK(t, ws, "list")
	if l["total"] != float64(2) || len(l["items"].([]any)) != 2 || l["limit"] != nil || l["offset"] != float64(0) {
		t.Fatalf("list: %v", l)
	}

	// get by key
	g := blMustOK(t, ws, append([]string{"get"}, blKeyArgs(a)...)...)["item"].(map[string]any)
	if g["uuid"] != uuid || g["title"] != "first question" {
		t.Fatalf("get: %v", g)
	}

	// update: replace + append-history
	u := blMustOK(t, ws, append(append([]string{"update"}, blKeyArgs(a)...),
		"--state", "確認中", "--history", "h1")...)["item"].(map[string]any)
	if u["state"] != "確認中" || u["history"] != "h1" || u["uuid"] != uuid {
		t.Fatalf("update: %v", u)
	}
	u = blMustOK(t, ws, append(append([]string{"update"}, blKeyArgs(a)...), "--append-history", "h2")...)["item"].(map[string]any)
	if u["history"] != "h1\nh2" {
		t.Fatalf("append-history: %v", u["history"])
	}
	// Rename by uuid; renaming onto an existing name (ignoring case) is refused.
	u = blMustOK(t, ws, "update", "--uuid", uuid, "--file-name", "first-question-renamed")["item"].(map[string]any)
	if u["file_name"] != "first-question-renamed" || u["uuid"] != uuid {
		t.Fatalf("rename: %v", u)
	}
	if _, _, code := blRun(t, ws, "update", "--uuid", uuid, "--file-name", strings.ToUpper(b["file_name"].(string))); code != 1 {
		t.Fatalf("rename onto an existing name: want exit 1, got %d", code)
	}
	// update must not close, and --history/--append-history are exclusive.
	for _, bad := range [][]string{{"--state", "決着"}, {"--history", "x", "--append-history", "y"}, {}} {
		_, _, code := blRun(t, ws, append(append([]string{"update"}, blKeyArgs(a)...), bad...)...)
		if code != 2 {
			t.Fatalf("update %v: want exit 2, got %d", bad, code)
		}
	}

	// resolve
	r := blMustOK(t, ws, "resolve", "--uuid", uuid, "--state", "決着", "--decision", "no RLS")["item"].(map[string]any)
	if r["state"] != "決着" || r["decision"] != "no RLS" || r["state_date"] != "2026-11-18" {
		t.Fatalf("resolve: %v", r)
	}
	if _, _, code := blRun(t, ws, append(append([]string{"resolve"}, blKeyArgs(b)...), "--state", "確認中")...); code != 2 {
		t.Fatalf("resolve with open state must exit 2, got %d", code)
	}
	if _, _, code := blRun(t, ws, "get", "--phase", blPhase, "--branch", blBranch, "--id", "404"); code != 1 {
		t.Fatalf("missing item must exit 1, got %d", code)
	}
}

func TestKdbBacklogListFilters(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	a := blAdd(t, ws, "Alpha rule", "--problem", "about RLS", "--file-name", "zeta-needle-alpha")
	blAdd(t, ws, "Beta", "--kind", "先送り")
	c := blAdd(t, ws, "Gamma")
	blMustOK(t, ws, append(append([]string{"resolve"}, blKeyArgs(c)...), "--state", "取り下げ")...)

	total := func(args ...string) float64 {
		return blMustOK(t, ws, append([]string{"list"}, args...)...)["total"].(float64)
	}
	if n := total(); n != 2 {
		t.Fatalf("closed must be excluded by default, total=%v", n)
	}
	if n := total("--include-closed", "1"); n != 3 {
		t.Fatalf("include-closed total=%v", n)
	}
	if n := total("--state", "取り下げ"); n != 1 {
		t.Fatalf("explicit --state total=%v", n)
	}
	if n := total("--match", "rls"); n != 1 {
		t.Fatalf("match total=%v", n)
	}
	if n := total("--kind", "先送り"); n != 1 {
		t.Fatalf("kind total=%v", n)
	}
	page := blMustOK(t, ws, "list", "--include-closed", "1", "--sort", "title", "--order", "desc", "--limit", "1", "--offset", "1")
	items := page["items"].([]any)
	if page["total"] != float64(3) || page["limit"] != float64(1) || page["offset"] != float64(1) || len(items) != 1 ||
		items[0].(map[string]any)["title"] != "Beta" {
		t.Fatalf("paging: %v", page)
	}
	// --match also searches file_name.
	if n := total("--match", "ZETA-NEEDLE"); n != 1 {
		t.Fatalf("match on file_name: total=%v", n)
	}
	// --sort file_name (ignoring case) and --sort local_id.
	byName := blMustOK(t, ws, "list", "--include-closed", "1", "--sort", "file_name", "--order", "desc", "--limit", "1")
	if byName["items"].([]any)[0].(map[string]any)["uuid"] != a["uuid"] {
		t.Fatalf("sort file_name desc: %v", byName)
	}
	byID := blMustOK(t, ws, "list", "--include-closed", "1", "--sort", "local_id", "--order", "desc", "--limit", "1")
	if byID["items"].([]any)[0].(map[string]any)["local_id"] != "002" {
		t.Fatalf("sort local_id desc: %v", byID)
	}
	// The default order is the date order; all three share a date, so file_name decides.
	def := blMustOK(t, ws, "list", "--include-closed", "1")["items"].([]any)
	var names []string
	for _, it := range def {
		names = append(names, strings.ToLower(it.(map[string]any)["file_name"].(string)))
	}
	if !sort.StringsAreSorted(names) {
		t.Fatalf("default order must be created_at then file_name: %v", names)
	}
	m := blMustOK(t, ws, "list", "--match", "alpha")
	if m["items"].([]any)[0].(map[string]any)["uuid"] != a["uuid"] {
		t.Fatalf("match picked wrong item: %v", m)
	}
	for _, bad := range [][]string{{"--match", "("}, {"--limit", "0"}, {"--sort", "nope"}, {"--order", "up"}, {"--state", "bad"}} {
		if _, _, code := blRun(t, ws, append([]string{"list"}, bad...)...); code != 2 {
			t.Fatalf("list %v: want exit 2, got %d", bad, code)
		}
	}
}

func TestKdbBacklogGetByUUID(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	a := blAdd(t, ws, "first")
	b := blAdd(t, ws, "second")

	g := blMustOK(t, ws, "get", "--uuid", a["uuid"].(string))["item"].(map[string]any)
	if g["local_id"] != a["local_id"] {
		t.Fatalf("get by uuid: %v", g)
	}
	g = blMustOK(t, ws, "get", "--uuid", strings.ToUpper(a["uuid"].(string)))["item"].(map[string]any)
	if g["uuid"] != a["uuid"] {
		t.Fatalf("upper-case uuid: %v", g)
	}
	args := append([]string{"get", "--uuid", a["uuid"].(string)}, blKeyArgs(b)...)
	m, _, code := blRun(t, ws, args...)
	if code != 1 || !strings.Contains(m["error"].(string), "does not match") {
		t.Fatalf("mismatch: %d %v", code, m)
	}
	if _, _, code := blRun(t, ws, "get", "--uuid", "not-a-uuid"); code != 2 {
		t.Fatalf("invalid uuid must exit 2, got %d", code)
	}
	if _, _, code := blRun(t, ws, "get", "--uuid", "550e8400-e29b-41d4-a716-446655440000"); code != 1 {
		t.Fatalf("unknown uuid must exit 1, got %d", code)
	}
}

func TestKdbBacklogRoundTrip(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	a := blAdd(t, ws, "first", "--problem", "日本語 <tag> & \"quote\"\nline2")
	b := blAdd(t, ws, "second")

	p1 := blData(blMustOK(t, ws, "pack"))
	hash := p1["content_hash"].(string)
	if len(hash) != 64 || p1["item_count"] != float64(2) || p1["written"] != float64(2) || p1["removed"] != float64(0) {
		t.Fatalf("pack: %v", p1)
	}
	manifestPath := filepath.Join(blCorpusDir(ws), "manifest.json")
	manifest1, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	// The manifest is fixed: it carries no count, hash or time, so two clones
	// that add different records never both change it.
	if string(manifest1) != blFixedManifest {
		t.Fatalf("manifest is not the fixed content:\n%q", manifest1)
	}

	// One file per record at its shard path, with no local_id.
	wantFiles := []string{blShardRel(a["uuid"].(string)), blShardRel(b["uuid"].(string))}
	sort.Strings(wantFiles)
	if got := blCorpusFiles(t, ws); strings.Join(got, ",") != strings.Join(wantFiles, ",") {
		t.Fatalf("corpus files = %v, want %v", got, wantFiles)
	}
	for _, rel := range wantFiles {
		body, err := os.ReadFile(filepath.Join(blCorpusDir(ws), filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		var rec map[string]any
		if err := json.Unmarshal(body, &rec); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		if _, has := rec["local_id"]; has || blShardRel(rec["uuid"].(string)) != rel {
			t.Fatalf("%s: record must have no local_id and must sit at its shard path: %v", rel, rec)
		}
	}
	if _, err := os.Stat(filepath.Join(ws, "features", "backlog", "data", "items.json")); err == nil {
		t.Fatalf("data/items.json must not be written any more")
	}

	// Pack again: nothing is written and the manifest bytes stay.
	p2 := blData(blMustOK(t, ws, "pack"))
	if p2["content_hash"] != hash || p2["written"] != float64(0) || p2["removed"] != float64(0) {
		t.Fatalf("re-pack must not rewrite anything: %v", p2)
	}
	manifest2, _ := os.ReadFile(manifestPath)
	if string(manifest2) != string(manifest1) {
		t.Fatalf("manifest changed although content did not:\n%s\n%s", manifest1, manifest2)
	}
	st := blData(blMustOK(t, ws, "status"))
	if st["dirty"] != false || st["db_hash"] != hash || st["corpus_hash"] != hash {
		t.Fatalf("status after pack: %v", st)
	}

	// Drop the work store: the next status imports every record from the corpus.
	if err := os.RemoveAll(blStoreDir(ws)); err != nil {
		t.Fatal(err)
	}
	st = blData(blMustOK(t, ws, "status"))
	if st["dirty"] != false || st["item_count"] != float64(2) || st["db_hash"] != hash {
		t.Fatalf("status must import the corpus into a missing work store: %v", st)
	}
	for _, it := range []map[string]any{a, b} {
		g := blMustOK(t, ws, "get", "--uuid", it["uuid"].(string))["item"].(map[string]any)
		if g["title"] != it["title"] || g["problem"] != it["problem"] {
			t.Fatalf("item lost after import: %v vs %v", g, it)
		}
	}

	// A local change makes the work store dirty; pack writes only that record.
	blMustOK(t, ws, "update", "--uuid", a["uuid"].(string), "--title", "changed")
	st = blData(blMustOK(t, ws, "status"))
	if st["dirty"] != true || st["changed"] != float64(1) || st["added"] != float64(0) || st["db_hash"] == hash {
		t.Fatalf("status after update: %v", st)
	}
	p3 := blData(blMustOK(t, ws, "pack"))
	if p3["written"] != float64(1) || p3["removed"] != float64(0) {
		t.Fatalf("pack after one update: %v", p3)
	}
	if st = blData(blMustOK(t, ws, "status")); st["dirty"] != false {
		t.Fatalf("status after pack: %v", st)
	}
}

func TestKdbBacklogNoPythonNoSqliteCLI(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	// An empty PATH removes python, python3, sqlite3 and git entirely. BL_BRANCH names the
	// branch, so tt does not need git to resolve it.
	env := []string{"PATH=", "BL_TODAY=2026-11-18", "BL_BRANCH=" + blBranch, "SystemRoot=" + os.Getenv("SystemRoot"),
		"TEMP=" + os.TempDir(), "TMP=" + os.TempDir(), "HOME=" + os.TempDir(), "USERPROFILE=" + os.TempDir()}
	for _, name := range []string{"python", "python3", "sqlite3"} {
		if _, err := exec.LookPath(name); err == nil {
			// Present on the developer PATH is fine: the child never sees it.
			t.Logf("%s exists on the test runner PATH but is hidden from tt", name)
		}
	}
	run := func(args ...string) map[string]any {
		t.Helper()
		m, raw, code := blRunEnv(t, env, ws, args...)
		if code != 0 || m["ok"] != true {
			t.Fatalf("%v with empty PATH: exit %d\n%s", args, code, raw)
		}
		return m
	}
	a := run("add", "--phase", blPhase, "--branch", blBranch, "--title", "t", "--kind", "確認事項", "--file-name", "t-one")["item"].(map[string]any)
	run("list", "--match", "t")
	run("get", "--uuid", a["uuid"].(string))
	run("pack")
	run("status")
}

func TestKdbTrackSystematizeBacklog(t *testing.T) {
	requireGit(t)
	ws := newBacklogWorkspace(t, "features/backlog")
	if out, err := exec.Command("git", "-C", ws, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	a := blAdd(t, ws, "dirty item")

	// status-all sees the builtin backlog as dirty.
	out, stderr, code := runKdbTT(t, blEnv(), "kdb-track", "status-all", "--workspace", ws)
	if code != 0 {
		t.Fatalf("status-all: exit %d\n%s\n%s", code, out, stderr)
	}
	statuses := firstLineJSON(t, out)["statuses"].([]any)
	if len(statuses) != 1 || statuses[0].(map[string]any)["dirty"] != true {
		t.Fatalf("backlog must be dirty: %v", statuses)
	}

	out, stderr, code = runKdbTT(t, blEnv(), "kdb-track", "systematize", "--id", "backlog", "--workspace", ws)
	if code != 0 {
		t.Fatalf("systematize: exit %d\n%s\n%s", code, out, stderr)
	}
	m := firstLineJSON(t, out)
	if m["ok"] != true {
		t.Fatalf("systematize ok != true: %v", m)
	}
	cands, _ := m["add_candidates"].([]any)
	if len(cands) != 1 || cands[0] != "features/backlog/corpus" {
		t.Fatalf("add_candidates = %v", m["add_candidates"])
	}
	entries := m["entries"].([]any)
	if entries[0].(map[string]any)["action"] != "systematized" {
		t.Fatalf("entry: %v", entries[0])
	}
	if !strings.Contains(out, "ADD_CANDIDATE: features/backlog/corpus\n") {
		t.Fatalf("missing ADD_CANDIDATE line:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(ws, "features", "backlog", "corpus", "manifest.json")); err != nil {
		t.Fatalf("corpus not packed: %v", err)
	}

	// Status is clean afterwards and the item survived.
	st := blData(blMustOK(t, ws, "status"))
	if st["dirty"] != false || st["item_count"] != float64(1) {
		t.Fatalf("status after systematize: %v", st)
	}
	blMustOK(t, ws, "get", "--uuid", a["uuid"].(string))
}

func TestKdbTrackSystematizeBacklogFailsOnInvalidItem(t *testing.T) {
	requireGit(t)
	ws := newBacklogWorkspace(t, "features/backlog")
	if out, err := exec.Command("git", "-C", ws, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	// A corpus record that is not valid JSON cannot be imported. The status step of
	// systematize fails, and the failed import must leave no work store behind.
	const uuid = "550e8400-e29b-41d4-a716-446655440000"
	mustWrite(t, filepath.Join(blCorpusDir(ws), filepath.FromSlash(blShardRel(uuid))), "{not json")

	out, stderr, code := runKdbTT(t, blEnv(), "kdb-track", "systematize", "--id", "backlog", "--workspace", ws)
	if code != 1 {
		t.Fatalf("want exit 1, got %d\n%s\n%s", code, out, stderr)
	}
	m := firstLineJSON(t, stderr)
	entries, _ := m["entries"].([]any)
	if len(entries) != 1 {
		t.Fatalf("systematize must report one entry on failure: %v\n%s\n%s", m, out, stderr)
	}
	entry := entries[0].(map[string]any)
	if m["ok"] != false || entry["stage"] != "status" || entry["error"] == nil {
		t.Fatalf("the failed import must be reported at the status stage: %v", m)
	}
	if _, err := os.Stat(blStoreDir(ws)); !os.IsNotExist(err) {
		t.Fatalf("a failed import must leave no work store (stat error: %v)", err)
	}
}

func TestKdbPathsScriptsLayout(t *testing.T) {
	ws := newBacklogWorkspace(t, "scripts/kdb/backlog")
	it := blAdd(t, ws, "layout item")
	blMustOK(t, ws, "pack")

	base := filepath.Join(ws, "scripts", "kdb", "backlog")
	for _, path := range []string{
		filepath.Join(base, "data", blBranchDir(), "backlog.sqlite"),
		filepath.Join(base, "corpus", "manifest.json"),
		filepath.Join(base, "corpus", filepath.FromSlash(blShardRel(it["uuid"].(string)))),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected %s: %v", path, err)
		}
	}
	for _, path := range []string{
		filepath.Join(base, "data", "items.json"),
		filepath.Join(base, "corpus", "items", "chunk-0000.json"),
		filepath.Join(ws, "features", "backlog"),
	} {
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s must not be created for the scripts layout", path)
		}
	}
}

func TestKdbBacklogPathEnvOverrides(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	custom := filepath.Join(t.TempDir(), "custom")
	env := append(blEnv(),
		"BL_DB_PATH="+filepath.Join(custom, "db", "x.sqlite"),
		"BL_CORPUS_DIR="+filepath.Join(custom, "corpus"),
		"BL_DATA_DIR="+filepath.Join(custom, "data"))
	run := func(args ...string) map[string]any {
		t.Helper()
		m, raw, code := blRunEnv(t, env, ws, args...)
		if code != 0 || m["ok"] != true {
			t.Fatalf("%v: exit %d\n%s", args, code, raw)
		}
		return m
	}
	it := run("add", "--phase", blPhase, "--branch", blBranch, "--title", "t", "--kind", "確認事項", "--file-name", "t-one")["item"].(map[string]any)
	run("pack")
	for _, rel := range []string{"db/x.sqlite", "corpus/manifest.json", "corpus/" + blShardRel(it["uuid"].(string))} {
		if _, err := os.Stat(filepath.Join(custom, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(ws, "features", "backlog", "corpus")); err == nil {
		t.Errorf("the default corpus must not be written when BL_CORPUS_DIR is set")
	}
}

// TestKdbBacklogRemovedOpsAreUnknown pins that the operations of the former
// dump/merge/restore flow are gone: they are usage errors (exit 2) now.
func TestKdbBacklogRemovedOpsAreUnknown(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	for _, op := range []string{"distill", "dump", "merge", "unpack", "restore"} {
		m, raw, code := blRun(t, ws, op)
		if code != 2 || m["ok"] != false || !strings.Contains(m["error"].(string), "unknown backlog operation") {
			t.Errorf("%s: want exit 2 with unknown operation, got %d\n%s", op, code, raw)
		}
	}
}

func TestKdbBacklogImportMDAndMigrateUUIDs(t *testing.T) {
	ws := newBacklogWorkspace(t, "features/backlog")
	dir := filepath.Join(ws, "prompts", "phases", blPhase, "branches", blBranch, "backlogs")
	mustWrite(t, filepath.Join(dir, "007-Rls.md"),
		"# 007 RLS policy\n\n- 状態: 確認中（2026-05-02）\n- 種類: 確認事項\n\n## 何が問題か\n\nUndecided.\n\n## 経緯\n\n- 2026-05-01 created\n")
	m := blMustOK(t, ws, "import-md", dir)
	if m["imported"] != float64(1) || m["files"] != float64(1) {
		t.Fatalf("import-md: %v", m)
	}
	g := blMustOK(t, ws, "get", "--phase", blPhase, "--branch", blBranch, "--id", "007")["item"].(map[string]any)
	if g["title"] != "RLS policy" || g["state"] != "確認中" || g["state_date"] != "2026-05-02" || g["created_at"] != "2026-05-01" {
		t.Fatalf("imported item: %v", g)
	}
	if g["file_name"] != g["uuid"] {
		t.Fatalf("an imported item gets its uuid as file_name: %v", g)
	}
	if _, _, code := blRun(t, ws, "import-md", filepath.Join(ws, "missing")); code != 2 {
		t.Fatalf("missing path must exit 2, got %d", code)
	}

	legacy := filepath.Join(ws, "legacy.json")
	mustWrite(t, legacy, `[{"phase":"p","branch":"b","local_id":"001","title":"t","logical_uuid":"x"}]`)
	mu := blMustOK(t, ws, "migrate-uuids", "--in", legacy)
	if mu["assigned"] != float64(1) || mu["logical_uuid_removed"] != float64(1) || mu["count"] != float64(1) {
		t.Fatalf("migrate-uuids: %v", mu)
	}
	raw, _ := os.ReadFile(legacy)
	if strings.Contains(string(raw), "logical_uuid") || !strings.Contains(string(raw), `"uuid": "`) {
		t.Fatalf("legacy file not migrated:\n%s", raw)
	}
	var migrated []map[string]any
	if err := json.Unmarshal(raw, &migrated); err != nil || len(migrated) != 1 {
		t.Fatalf("migrated file: %v\n%s", err, raw)
	}
	if _, has := migrated[0]["local_id"]; has || migrated[0]["file_name"] != migrated[0]["uuid"] {
		t.Fatalf("migrated record must have no local_id and file_name == uuid: %v", migrated[0])
	}
}
