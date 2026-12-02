package backlog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mkRecord builds a valid record with a fresh uuid.
func mkRecord(phase, branch, fileName, title string) Record {
	return Record{
		Phase: phase, Branch: branch, FileName: fileName, Title: title,
		State: StateUnconfirmed, StateDate: StrPtr("2026-11-18"), Kind: "確認事項",
		Problem: "p <tag> & \"quote\"\nline2\ttab 日本語", CreatedAt: "2026-11-18", UpdatedAt: "2026-11-18",
		UUID: NewUUID(),
	}
}

// mkItem builds a valid DB item (record plus table primary key).
func mkItem(phase, branch, id, fileName, title string) Item {
	return mkRecord(phase, branch, fileName, title).ToItem(id)
}

// wantContentHash recomputes the documented content hash independently of ContentHashOf.
func wantContentHash(recs []Record) string {
	sorted := append([]Record{}, recs...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := strings.ToLower(sorted[i].FileName), strings.ToLower(sorted[j].FileName)
		if a != b {
			return a < b
		}
		return sorted[i].UUID < sorted[j].UUID
	})
	var b strings.Builder
	for _, r := range sorted {
		b.WriteString(r.FileName + "\n" + SHA256Hex(CanonicalRecordBytes(r)) + "\n")
	}
	return SHA256Hex([]byte(b.String()))
}

// writeLegacyCorpus writes a format_version 1 (chunked) corpus the way the former
// implementation did: records carry local_id and no file_name, 100 per chunk.
func writeLegacyCorpus(t *testing.T, dir string, recs []Record) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "items"), 0o755))
	type entry struct {
		Path   string `json:"path"`
		Kind   string `json:"kind"`
		Count  int    `json:"count"`
		SHA256 string `json:"sha256"`
	}
	var entries []entry
	var shas strings.Builder
	localByGroup := map[string]int{}
	for i := 0; i < len(recs); i += 100 {
		end := min(i+100, len(recs))
		var arr []map[string]any
		for _, r := range recs[i:end] {
			raw, err := json.Marshal(r)
			require.NoError(t, err)
			var m map[string]any
			require.NoError(t, json.Unmarshal(raw, &m))
			delete(m, "file_name")
			group := r.Phase + "/" + r.Branch
			m["local_id"] = fmt.Sprintf("%03d", localByGroup[group])
			localByGroup[group]++
			arr = append(arr, m)
		}
		data, err := json.MarshalIndent(arr, "", "  ")
		require.NoError(t, err)
		data = append(data, '\n')
		rel := fmt.Sprintf("items/chunk-%04d.json", i/100)
		require.NoError(t, os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), data, 0o644))
		sha := SHA256LF(data)
		shas.WriteString(sha)
		entries = append(entries, entry{Path: rel, Kind: "items", Count: end - i, SHA256: sha})
	}
	manifest := map[string]any{
		"kdb": "backlog", "format_version": 1, "content_hash": SHA256Hex([]byte(shas.String())),
		"generated_at": "2026-11-18T00:00:00Z", "chunk_size": 100, "chunks": entries,
	}
	if len(entries) == 0 {
		manifest["chunks"] = []entry{}
		manifest["content_hash"] = SHA256Hex(nil)
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.json"), append(raw, '\n'), 0o644))
}

func namedRecords(n int) []Record {
	recs := make([]Record, 0, n)
	for i := 0; i < n; i++ {
		recs = append(recs, mkRecord("000-foundation", "main", fmt.Sprintf("item-%03d", i), fmt.Sprintf("item %d", i)))
	}
	return recs
}

func listJSON(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestCollapse_ByUUID(t *testing.T) {
	a := mkRecord("p", "b", "a", "A")
	b := mkRecord("p", "b", "b", "B")
	b2 := b
	b2.Title = "B changed"

	out, collapsed, conflicts := Collapse([]Record{a, b, a, b2})
	assert.Equal(t, 1, collapsed, "the identical copy of a is dropped")
	assert.Equal(t, []string{strings.ToLower(b.UUID)}, conflicts, "same uuid, different content")
	require.Len(t, out, 3, "both conflicting records are kept")
	assert.Equal(t, "A", out[0].Title)
	assert.Equal(t, "B", out[1].Title)
	assert.Equal(t, "B changed", out[2].Title)

	// The same uuid in another letter case is the same identity.
	up := a
	up.UUID = strings.ToUpper(a.UUID)
	_, collapsed, conflicts = Collapse([]Record{a, up})
	assert.Equal(t, 0, collapsed, "records differ in uuid case, so they are not identical")
	assert.Equal(t, []string{strings.ToLower(a.UUID)}, conflicts)

	// Records without a uuid are never folded together.
	n1 := mkRecord("p", "b", "n", "N")
	n1.UUID = ""
	out, collapsed, conflicts = Collapse([]Record{n1, n1})
	assert.Equal(t, 0, collapsed)
	assert.Empty(t, conflicts)
	assert.Len(t, out, 2)
}

func TestFindProblems(t *testing.T) {
	ok := mkRecord("p", "b", "ok-name", "ok")
	badState := mkRecord("p", "b", "bad-state", "x")
	badState.State = "weird"
	emptyTitle := mkRecord("p", "b", "empty-title", "  ")
	badKind := mkRecord("p", "b", "bad-kind", "k")
	badKind.Kind = "zzz"
	noUUID := mkRecord("p", "b", "no-uuid", "n")
	noUUID.UUID = ""
	badUUID := mkRecord("p", "b", "bad-uuid", "u")
	badUUID.UUID = "abc"
	dup1 := mkRecord("p", "b", "dup-1", "d1")
	dup2 := mkRecord("p", "b", "dup-2", "d2")
	dup2.UUID = strings.ToUpper(dup1.UUID)
	noPhase := mkRecord("", "b", "no-phase", "np")
	emptyName := mkRecord("p", "b", "x", "en")
	emptyName.FileName = ""
	badName := mkRecord("p", "b", "a b", "bn")
	same1 := mkRecord("p", "b", "Same-Name", "s1")
	same2 := mkRecord("p", "b", "same-name", "s2")

	probs := FindProblems([]Record{ok, badState, emptyTitle, badKind, noUUID, badUUID, dup1, dup2, noPhase, emptyName, badName, same1, same2})
	var msgs []string
	for _, p := range probs {
		msgs = append(msgs, p.Key+" | "+p.Problem)
	}
	joined := strings.Join(msgs, "\n")
	for _, want := range []string{
		"bad-state | invalid state: weird", "empty-title | empty title", "bad-kind | invalid kind: zzz",
		"no-uuid | empty uuid", "bad-uuid | invalid uuid format: abc", "dup-1, dup-2 | duplicate uuid: ",
		"no-phase | empty phase or branch", "| empty file_name", "a b | invalid file_name:",
		same1.UUID + ", " + same2.UUID + " | duplicate file_name (case-insensitive): same-name",
	} {
		assert.Contains(t, joined, want)
	}
	assert.NotContains(t, joined, "ok-name", "a valid record is not reported")
	assert.Empty(t, FindProblems([]Record{ok}))
}

func TestFileNameConflicts(t *testing.T) {
	a := mkRecord("p", "b", "Abc", "first")
	b := mkRecord("p", "b", "abc", "second")
	c := mkRecord("p", "b", "other", "third")
	zz1 := mkRecord("p", "b", "ZZ", "z1")
	zz2 := mkRecord("p", "b", "zz", "z2")

	got := FileNameConflicts([]Record{zz1, a, c, b, zz2})
	require.Len(t, got, 2)
	assert.Equal(t, "abc", got[0].FileName, "sorted by the lower-cased name")
	assert.Equal(t, "zz", got[1].FileName)
	assert.Equal(t, []ConflictParty{
		{UUID: a.UUID, Title: "first", FileName: "Abc"},
		{UUID: b.UUID, Title: "second", FileName: "abc"},
	}, got[0].Items, "both sides are reported in input order")

	// The same uuid twice is not a file_name conflict.
	assert.Empty(t, FileNameConflicts([]Record{a, a}))
	assert.Empty(t, FileNameConflicts([]Record{a, c}))
	noName := mkRecord("p", "b", "", "none")
	noName2 := mkRecord("p", "b", "", "none2")
	assert.Empty(t, FileNameConflicts([]Record{noName, noName2}), "empty names are reported by FindProblems instead")
}

func TestCheckStorable(t *testing.T) {
	a := mkRecord("p", "b", "a", "A")
	b := mkRecord("p", "b", "b", "B")
	assert.NoError(t, CheckStorable([]Record{a, b}))

	bad := mkRecord("p", "b", "a b", "bad")
	err := CheckStorable([]Record{a, bad})
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	assert.Contains(t, err.Error(), "invalid file_name")

	dupUUID := b
	dupUUID.FileName = "other"
	err = CheckStorable([]Record{b, dupUUID})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate uuid")
	assert.Contains(t, err.Error(), "distill")

	x := mkRecord("p", "b", "Name", "X")
	y := mkRecord("p", "b", "name", "Y")
	err = CheckStorable([]Record{x, y})
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	assert.Contains(t, err.Error(), "duplicate file_name")
	assert.Contains(t, err.Error(), "update --uuid")
	var oe *OpError
	require.ErrorAs(t, err, &oe)
	assert.NotNil(t, oe.Extra["file_name_conflicts"])
}

// Golden: one record is rendered like Python json.dumps(indent=2, ensure_ascii=False).
func TestCanonicalRecordBytes_Golden(t *testing.T) {
	r := Record{Phase: "p", Branch: "b", FileName: "f", Title: "日本語 \"q\" <&>", State: "未確認", Problem: "a\nb\x01"}
	want := "{\n" +
		"  \"phase\": \"p\",\n  \"branch\": \"b\",\n  \"file_name\": \"f\",\n  \"slug\": \"\",\n" +
		"  \"title\": \"日本語 \\\"q\\\" <&>\",\n  \"state\": \"未確認\",\n  \"state_date\": null,\n" +
		"  \"kind\": \"\",\n  \"ask_to\": \"\",\n  \"due\": \"\",\n  \"origin\": \"\",\n  \"decision\": \"\",\n" +
		"  \"problem\": \"a\\nb\\u0001\",\n  \"current_handling\": \"\",\n  \"options\": \"\",\n" +
		"  \"questions\": \"\",\n  \"after_decision\": \"\",\n  \"history\": \"\",\n  \"created_at\": \"\",\n" +
		"  \"updated_at\": \"\",\n  \"uuid\": \"\"\n}\n"
	assert.Equal(t, want, string(CanonicalRecordBytes(r)))
	assert.NotContains(t, string(CanonicalRecordBytes(r)), "local_id")

	// The array form indents the same object by two more spaces.
	var arr strings.Builder
	arr.WriteString("[\n")
	for _, line := range strings.Split(strings.TrimSuffix(want, "\n"), "\n") {
		arr.WriteString("  " + line + "\n")
	}
	arr.WriteString("]\n")
	assert.Equal(t, arr.String(), string(CanonicalRecordArrayBytes([]Record{r})))
	assert.Equal(t, "[]\n", string(CanonicalRecordArrayBytes(nil)))

	// A present (even empty) state_date is a string, not null.
	r.StateDate = StrPtr("")
	assert.Contains(t, string(CanonicalRecordBytes(r)), "\"state_date\": \"\"")
}

func TestContentHashOf(t *testing.T) {
	a := mkRecord("p", "b", "Alpha", "A")
	b := mkRecord("p", "b", "beta", "B")
	c := mkRecord("p", "b", "gamma", "C")

	h := ContentHashOf([]Record{a, b, c})
	assert.Equal(t, wantContentHash([]Record{a, b, c}), h, "matches the documented definition")
	assert.Equal(t, h, ContentHashOf([]Record{c, a, b}), "independent of input order")

	b2 := b
	b2.Title = "B changed"
	assert.NotEqual(t, h, ContentHashOf([]Record{a, b2, c}), "a content change changes the hash")
	b3 := b
	b3.FileName = "beta2"
	assert.NotEqual(t, h, ContentHashOf([]Record{a, b3, c}), "a file_name change changes the hash")

	assert.Equal(t, SHA256Hex(nil), ContentHashOf(nil), "no records hash the empty string")
}

func TestPack_OneFilePerRecord(t *testing.T) {
	recs := namedRecords(205)
	dir := t.TempDir()
	res, err := Pack(recs, dir)
	require.NoError(t, err)
	assert.Equal(t, PackResult{ItemCount: 205, FileCount: 205, Written: 205, Removed: 0,
		ContentHash: wantContentHash(recs), Corpus: dir}, res)

	names := listJSON(t, filepath.Join(dir, "items"))
	assert.Len(t, names, 205)
	for _, n := range names {
		assert.False(t, strings.HasPrefix(n, "chunk-"), "no chunk files: %s", n)
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	require.NoError(t, err)
	assert.Equal(t, manifestV2, string(manifest), "the manifest is fixed content")

	for _, r := range recs {
		raw, err := os.ReadFile(filepath.Join(dir, "items", r.FileName+".json"))
		require.NoError(t, err)
		assert.Equal(t, string(CanonicalRecordBytes(r)), string(raw))
		assert.NotContains(t, string(raw), "local_id")
		var one map[string]any
		require.NoError(t, json.Unmarshal(raw, &one), "each file is a single JSON object")
		assert.Equal(t, r.UUID, one["uuid"])
	}
}

func TestPack_Idempotent(t *testing.T) {
	recs := namedRecords(5)
	dir := t.TempDir()
	r1, err := Pack(recs, dir)
	require.NoError(t, err)
	before := map[string]string{}
	stat := func(rel string) string {
		fi, err := os.Stat(filepath.Join(dir, rel))
		require.NoError(t, err)
		return fi.ModTime().String()
	}
	for _, n := range listJSON(t, filepath.Join(dir, "items")) {
		before["items/"+n] = stat("items/" + n)
	}
	before["manifest.json"] = stat("manifest.json")
	m1, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	require.NoError(t, err)

	reversed := make([]Record, 0, len(recs))
	for i := len(recs) - 1; i >= 0; i-- {
		reversed = append(reversed, recs[i])
	}
	r2, err := Pack(reversed, dir)
	require.NoError(t, err)
	assert.Equal(t, 0, r2.Written, "nothing is rewritten")
	assert.Equal(t, 0, r2.Removed)
	assert.Equal(t, r1.ContentHash, r2.ContentHash)
	for rel, mt := range before {
		assert.Equal(t, mt, stat(rel), "%s keeps its modification time", rel)
	}
	m2, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	require.NoError(t, err)
	assert.Equal(t, string(m1), string(m2))
}

func TestPack_AddingRecordTouchesOnlyThatFile(t *testing.T) {
	recs := namedRecords(4)
	dir := t.TempDir()
	_, err := Pack(recs[:3], dir)
	require.NoError(t, err)
	mtimes := map[string]string{}
	for _, n := range listJSON(t, filepath.Join(dir, "items")) {
		fi, err := os.Stat(filepath.Join(dir, "items", n))
		require.NoError(t, err)
		mtimes[n] = fi.ModTime().String()
	}
	m1, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))

	res, err := Pack(recs, dir)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Written, "only the new record is written")
	assert.Equal(t, 0, res.Removed)
	m2, _ := os.ReadFile(filepath.Join(dir, "manifest.json"))
	assert.Equal(t, string(m1), string(m2), "the manifest does not change when records are added")
	for n, mt := range mtimes {
		fi, err := os.Stat(filepath.Join(dir, "items", n))
		require.NoError(t, err)
		assert.Equal(t, mt, fi.ModTime().String(), "%s is untouched", n)
	}
	assert.Len(t, listJSON(t, filepath.Join(dir, "items")), 4)
}

func TestPack_RemovesStaleAndLegacyFiles(t *testing.T) {
	recs := namedRecords(2)
	dir := t.TempDir()
	items := filepath.Join(dir, "items")
	require.NoError(t, os.MkdirAll(items, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(items, "chunk-0000.json"), []byte("[]\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(items, "stale.json"), []byte("{}\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(items, "NOTES.txt"), []byte("keep me"), 0o644))

	res, err := Pack(recs, dir)
	require.NoError(t, err)
	assert.Equal(t, 2, res.Removed)
	assert.NoFileExists(t, filepath.Join(items, "chunk-0000.json"))
	assert.NoFileExists(t, filepath.Join(items, "stale.json"))
	assert.FileExists(t, filepath.Join(items, "NOTES.txt"), "files other than .json are never touched")
	assert.FileExists(t, filepath.Join(items, "item-000.json"))
}

func TestPack_RenameRemovesOldFile(t *testing.T) {
	r := mkRecord("p", "b", "Abc", "renamed")
	dir := t.TempDir()
	items := filepath.Join(dir, "items")
	_, err := Pack([]Record{r}, dir)
	require.NoError(t, err)
	assert.Equal(t, []string{"Abc.json"}, listJSON(t, items))

	// A change of letter case only: the real directory entry must carry the new case.
	r.FileName = "abc"
	res, err := Pack([]Record{r}, dir)
	require.NoError(t, err)
	assert.Equal(t, []string{"abc.json"}, listJSON(t, items), "same result on case-sensitive and case-insensitive file systems")
	assert.Equal(t, 1, res.Removed)
	assert.Equal(t, 1, res.Written)

	r.FileName = "xyz"
	_, err = Pack([]Record{r}, dir)
	require.NoError(t, err)
	assert.Equal(t, []string{"xyz.json"}, listJSON(t, items))
}

func TestPack_RejectsInvalidInputBeforeWriting(t *testing.T) {
	a := mkRecord("p", "b", "a", "A")
	sameUUIDOtherContent := a
	sameUUIDOtherContent.Title = "other"
	sameUUIDOtherContent.FileName = "a2"
	caseDup1 := mkRecord("p", "b", "Name", "X")
	caseDup2 := mkRecord("p", "b", "name", "Y")
	cases := map[string][]Record{
		"duplicate identical record":     {a, a},
		"same uuid with other content":   {a, sameUUIDOtherContent},
		"file_name differing in case":    {caseDup1, caseDup2},
		"invalid file_name (space)":      {mkRecord("p", "b", "a b", "bad")},
		"invalid file_name (device CON)": {mkRecord("p", "b", "CON", "bad")},
		"empty file_name":                {mkRecord("p", "b", "", "bad")},
	}
	for name, recs := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			_, err := Pack(recs, dir)
			require.Error(t, err)
			assert.Equal(t, 1, CodeOf(err))
			assert.NoFileExists(t, filepath.Join(dir, "manifest.json"))
			if _, statErr := os.Stat(filepath.Join(dir, "items")); statErr == nil {
				assert.Empty(t, listJSON(t, filepath.Join(dir, "items")), "validation happens before any file is written")
			}
		})
	}
}

func TestReadCorpus_V2RoundTrip(t *testing.T) {
	recs := namedRecords(7)
	recs[3].StateDate = nil
	recs[4].CreatedAt = "2026-01-01"
	dir := t.TempDir()
	packed, err := Pack(recs, dir)
	require.NoError(t, err)

	back, hash, err := ReadCorpus(dir)
	require.NoError(t, err)
	assert.Equal(t, SortRecords(recs), back, "uuid, file_name and null state_date survive the round trip")
	assert.Equal(t, packed.ContentHash, hash)
	assert.Equal(t, ContentHashOf(back), hash)

	out := filepath.Join(t.TempDir(), "data", "items.json")
	res, err := Unpack(dir, out)
	require.NoError(t, err)
	assert.Equal(t, 7, res.ItemCount)
	assert.Equal(t, packed.ContentHash, res.ContentHash)
	again, err := ReadRecords(out)
	require.NoError(t, err)
	assert.Equal(t, SortRecords(recs), again)
	raw, _ := os.ReadFile(out)
	assert.NotContains(t, string(raw), "local_id")
}

func TestReadCorpus_RejectsBadV2Files(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(t *testing.T, items string)
		wantErr string
	}{
		{"file_name differs from the file name", func(t *testing.T, items string) {
			replaceInFile(t, filepath.Join(items, "f1.json"), `"file_name": "f1"`, `"file_name": "zzz"`)
		}, "f1.json"},
		{"local_id is stored", func(t *testing.T, items string) {
			replaceInFile(t, filepath.Join(items, "f1.json"), "{\n", "{\n  \"local_id\": \"000\",\n")
		}, "local_id"},
		{"top level is an array", func(t *testing.T, items string) {
			require.NoError(t, os.WriteFile(filepath.Join(items, "f1.json"), []byte("[]\n"), 0o644))
		}, "f1.json"},
		{"invalid JSON", func(t *testing.T, items string) {
			require.NoError(t, os.WriteFile(filepath.Join(items, "f1.json"), []byte("{"), 0o644))
		}, "f1.json"},
		{"another file has the same uuid", func(t *testing.T, items string) {
			raw, err := os.ReadFile(filepath.Join(items, "f1.json"))
			require.NoError(t, err)
			var one map[string]any
			require.NoError(t, json.Unmarshal(raw, &one))
			replaceInFile(t, filepath.Join(items, "f2.json"), `"uuid": "`+readUUID(t, filepath.Join(items, "f2.json"))+`"`, `"uuid": "`+one["uuid"].(string)+`"`)
		}, "duplicate uuid"},
		{"file name breaks the file_name rule", func(t *testing.T, items string) {
			require.NoError(t, os.WriteFile(filepath.Join(items, "bad name.json"),
				CanonicalRecordBytes(mkRecord("p", "b", "bad name", "bad")), 0o644))
		}, "bad name.json"},
		{"a legacy chunk file is left in a v2 corpus", func(t *testing.T, items string) {
			require.NoError(t, os.WriteFile(filepath.Join(items, "chunk-0000.json"), []byte("[]\n"), 0o644))
		}, "legacy chunk file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			_, err := Pack([]Record{mkRecord("p", "b", "f1", "one"), mkRecord("p", "b", "f2", "two")}, dir)
			require.NoError(t, err)
			c.mutate(t, filepath.Join(dir, "items"))
			_, _, err = ReadCorpus(dir)
			require.Error(t, err)
			assert.Equal(t, 1, CodeOf(err))
			assert.Contains(t, err.Error(), c.wantErr)
			_, err = Unpack(dir, filepath.Join(t.TempDir(), "o.json"))
			assert.Error(t, err, "unpack refuses the same corpus")
		})
	}
}

func readUUID(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var one map[string]any
	require.NoError(t, json.Unmarshal(raw, &one))
	return one["uuid"].(string)
}

func replaceInFile(t *testing.T, path, old, repl string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(raw), old)
	require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(raw), old, repl, 1)), 0o644))
}

// File systems that ignore letter case cannot hold "Abc.json" and "abc.json" together,
// so the duplicate checks of the loaded record set are tested without the file system.
func TestCheckLoadedRecordFiles(t *testing.T) {
	a := mkRecord("p", "b", "Abc", "a")
	b := mkRecord("p", "b", "abc", "b")
	err := checkLoadedRecordFiles([]loadedRecord{{File: "Abc.json", Rec: a}, {File: "abc.json", Rec: b}})
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	assert.Contains(t, err.Error(), "Abc.json")
	assert.Contains(t, err.Error(), "abc.json")
	assert.Contains(t, err.Error(), "file_name")

	c := mkRecord("p", "b", "other", "c")
	c.UUID = strings.ToUpper(a.UUID)
	err = checkLoadedRecordFiles([]loadedRecord{{File: "Abc.json", Rec: a}, {File: "other.json", Rec: c}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "uuid")
	assert.Contains(t, err.Error(), "other.json")

	assert.NoError(t, checkLoadedRecordFiles([]loadedRecord{{File: "Abc.json", Rec: a}, {File: "x.json", Rec: mkRecord("p", "b", "x", "x")}}))
}

func TestReadCorpus_ManifestProblems(t *testing.T) {
	write := func(t *testing.T, content string) string {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(content), 0o644))
		return dir
	}
	_, _, err := ReadCorpus(t.TempDir())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "manifest not found")

	_, _, err = ReadCorpus(write(t, `{"kdb":"other","format_version":2}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not backlog")

	for _, v := range []string{"0", "3", "99"} {
		_, _, err = ReadCorpus(write(t, `{"kdb":"backlog","format_version":`+v+`}`))
		require.Error(t, err, v)
		assert.Contains(t, err.Error(), "unsupported corpus format_version")
	}

	_, _, err = ReadCorpus(write(t, `{`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid manifest.json")

	// A v2 corpus without an items directory has no records.
	recs, _, err := ReadCorpus(write(t, manifestV2))
	require.NoError(t, err)
	assert.Empty(t, recs)
}

func TestReadCorpus_CRLFCheckoutStillReads(t *testing.T) {
	recs := namedRecords(3)
	dir := t.TempDir()
	_, err := Pack(recs, dir)
	require.NoError(t, err)
	for _, n := range listJSON(t, filepath.Join(dir, "items")) {
		p := filepath.Join(dir, "items", n)
		raw, _ := os.ReadFile(p)
		require.NoError(t, os.WriteFile(p, []byte(strings.ReplaceAll(string(raw), "\n", "\r\n")), 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.json"),
		[]byte(strings.ReplaceAll(manifestV2, "\n", "\r\n")), 0o644))

	back, hash, err := ReadCorpus(dir)
	require.NoError(t, err)
	assert.Equal(t, SortRecords(recs), back)
	assert.Equal(t, wantContentHash(recs), hash)

	res, err := Pack(recs, dir)
	require.NoError(t, err)
	assert.Equal(t, 0, res.Written, "a CRLF checkout is not rewritten")
}

func TestReadCorpus_LegacyV1(t *testing.T) {
	recs := make([]Record, 0, 205)
	for i := 0; i < 205; i++ {
		recs = append(recs, mkRecord("000-foundation", "main", "ignored", fmt.Sprintf("old %d", i)))
	}
	dir := t.TempDir()
	writeLegacyCorpus(t, dir, recs)

	back, hash, err := ReadCorpus(dir)
	require.NoError(t, err)
	require.Len(t, back, 205)
	for _, r := range back {
		assert.Equal(t, r.UUID, r.FileName, "a legacy record has no file name, so its uuid is used")
	}
	assert.Equal(t, ContentHashOf(back), hash)

	// Tampering with the legacy files is detected exactly as before.
	chunk := filepath.Join(dir, "items", "chunk-0000.json")
	good, _ := os.ReadFile(chunk)
	require.NoError(t, os.WriteFile(chunk, []byte(strings.Replace(string(good), `"old 0"`, `"changed"`, 1)), 0o644))
	_, _, err = ReadCorpus(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sha256 mismatch")
	require.NoError(t, os.WriteFile(chunk, good, 0o644))

	manifestPath := filepath.Join(dir, "manifest.json")
	goodManifest, _ := os.ReadFile(manifestPath)
	require.NoError(t, os.WriteFile(manifestPath, []byte(strings.Replace(string(goodManifest), `"count": 100`, `"count": 99`, 1)), 0o644))
	_, _, err = ReadCorpus(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "count mismatch")

	var man map[string]any
	require.NoError(t, json.Unmarshal(goodManifest, &man))
	man["content_hash"] = strings.Repeat("0", 64)
	bad, _ := json.Marshal(man)
	require.NoError(t, os.WriteFile(manifestPath, bad, 0o644))
	_, _, err = ReadCorpus(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "content_hash does not match")
	require.NoError(t, os.WriteFile(manifestPath, goodManifest, 0o644))

	// Pack migrates the legacy corpus into one file per record.
	res, err := Pack(back, dir)
	require.NoError(t, err)
	assert.Equal(t, 205, res.FileCount)
	assert.Equal(t, 3, res.Removed, "the three chunk files are removed")
	for _, n := range listJSON(t, filepath.Join(dir, "items")) {
		assert.False(t, strings.HasPrefix(n, "chunk-"), n)
	}
	manifest, _ := os.ReadFile(manifestPath)
	assert.Equal(t, manifestV2, string(manifest))
	assert.Len(t, listJSON(t, filepath.Join(dir, "items")), 205)
	for _, r := range back {
		assert.FileExists(t, filepath.Join(dir, "items", r.UUID+".json"))
	}
	again, hash2, err := ReadCorpus(dir)
	require.NoError(t, err)
	assert.Equal(t, back, again)
	assert.Equal(t, hash, hash2, "the content hash does not change by the migration")
}

func TestMergeRecords_UnionAndPrefer(t *testing.T) {
	a := mkRecord("p", "b", "local", "local")
	aData := a
	aData.Title = "corpus"
	onlyTmp := mkRecord("p", "b", "only-tmp", "only tmp")
	onlyData := mkRecord("p", "b", "only-data", "only data")
	data := []Record{aData, onlyData}
	tmp := []Record{a, onlyTmp}

	merged, sum, err := MergeRecords(data, tmp, "")
	require.NoError(t, err)
	assert.Equal(t, 1, sum.ConflictCount)
	assert.Equal(t, []string{strings.ToLower(a.UUID)}, sum.Conflicts)
	assert.Empty(t, sum.FileNameConflicts)
	assert.Len(t, merged, 4, "conflicting records are both kept")

	merged, sum, err = MergeRecords(data, tmp, "tmp")
	require.NoError(t, err)
	assert.Equal(t, 0, sum.ConflictCount)
	assert.Equal(t, "tmp", sum.Prefer)
	require.Len(t, merged, 3)
	assert.Equal(t, "local", merged[0].Title, "sorted by date then file_name when conflict-free")
	assert.Equal(t, "only-data", merged[1].FileName)
	assert.Equal(t, "only-tmp", merged[2].FileName)

	merged, _, err = MergeRecords(data, tmp, "data")
	require.NoError(t, err)
	assert.Equal(t, "corpus", merged[0].Title)

	_, _, err = MergeRecords(data, tmp, "bogus")
	require.Error(t, err)
	assert.Equal(t, 2, CodeOf(err))
}

func TestMergeRecords_IdenticalCollapsed(t *testing.T) {
	a := mkRecord("p", "b", "same", "same")
	merged, sum, err := MergeRecords([]Record{a}, []Record{a}, "")
	require.NoError(t, err)
	assert.Len(t, merged, 1)
	assert.Equal(t, 1, sum.Collapsed)
	assert.Equal(t, 0, sum.ConflictCount)
	assert.Equal(t, []string{}, sum.Conflicts, "an empty list is [] in JSON, never null")
	assert.Equal(t, []FileNameConflict{}, sum.FileNameConflicts)
}

func TestMergeRecords_SameUUIDDifferentFileName(t *testing.T) {
	a := mkRecord("p", "b", "old-name", "x")
	b := a
	b.FileName = "new-name"
	merged, sum, err := MergeRecords([]Record{b}, []Record{a}, "")
	require.NoError(t, err)
	assert.Len(t, merged, 2, "both are kept")
	assert.Equal(t, []string{strings.ToLower(a.UUID)}, sum.Conflicts, "a uuid conflict, not a file_name conflict")
	assert.Empty(t, sum.FileNameConflicts)

	merged, sum, err = MergeRecords([]Record{b}, []Record{a}, "tmp")
	require.NoError(t, err)
	require.Len(t, merged, 1)
	assert.Equal(t, "old-name", merged[0].FileName, "--prefer resolves a uuid conflict")
	assert.Equal(t, 0, sum.ConflictCount)
}

func TestMergeRecords_DifferentUUIDSameFileName(t *testing.T) {
	x := mkRecord("p", "b", "X", "from tmp")
	y := mkRecord("p", "b", "x", "from data")
	for _, prefer := range []string{"", "tmp", "data"} {
		merged, sum, err := MergeRecords([]Record{y}, []Record{x}, prefer)
		require.NoError(t, err)
		assert.Len(t, merged, 2, "both are kept (prefer=%q)", prefer)
		assert.Equal(t, 1, sum.ConflictCount, "prefer=%q does not resolve a file_name conflict", prefer)
		assert.Empty(t, sum.Conflicts)
		require.Len(t, sum.FileNameConflicts, 1)
		assert.Equal(t, "x", sum.FileNameConflicts[0].FileName)
		assert.ElementsMatch(t, []ConflictParty{
			{UUID: x.UUID, Title: "from tmp", FileName: "X"},
			{UUID: y.UUID, Title: "from data", FileName: "x"},
		}, sum.FileNameConflicts[0].Items)
	}
}

func TestMergeRecords_NoLocalIDInvolved(t *testing.T) {
	a := mkRecord("p", "b", "first", "first")
	b := mkRecord("p", "b", "second", "second")
	merged, sum, err := MergeRecords([]Record{a}, []Record{b}, "")
	require.NoError(t, err)
	assert.Len(t, merged, 2)
	assert.Equal(t, 0, sum.ConflictCount, "records of the same phase and branch never clash by position")
}

func TestMergeFiles_ConflictWritesAndReturnsErr(t *testing.T) {
	dir := t.TempDir()
	a := mkRecord("p", "b", "x", "x")
	b := a
	b.Title = "y"
	require.NoError(t, WriteRecords(filepath.Join(dir, "tmp.json"), []Record{a}))
	require.NoError(t, WriteRecords(filepath.Join(dir, "data.json"), []Record{b}))
	sum, err := MergeFiles(filepath.Join(dir, "tmp.json"), filepath.Join(dir, "data.json"), filepath.Join(dir, "data.json"), "")
	assert.ErrorIs(t, err, ErrMergeConflict)
	assert.Equal(t, 1, sum.ConflictCount)
	got, err := ReadRecords(filepath.Join(dir, "data.json"))
	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestReadRecords_BOMEmptyAndMissing(t *testing.T) {
	dir := t.TempDir()
	recs, err := ReadRecords(filepath.Join(dir, "missing.json"))
	require.NoError(t, err)
	assert.Empty(t, recs)

	p := filepath.Join(dir, "bom.json")
	u := "550e8400-e29b-41d4-a716-446655440000"
	require.NoError(t, os.WriteFile(p, append([]byte{0xEF, 0xBB, 0xBF},
		[]byte(`[{"phase":"p","branch":"b","local_id":"001","title":"t","uuid":"`+u+`"}]`)...), 0o644))
	recs, err = ReadRecords(p)
	require.NoError(t, err)
	require.Len(t, recs, 1, "an old element with local_id is read; the key is dropped")
	assert.Equal(t, StateUnconfirmed, recs[0].State)
	assert.Equal(t, u, recs[0].FileName)

	require.NoError(t, os.WriteFile(p, []byte("  \n"), 0o644))
	recs, err = ReadRecords(p)
	require.NoError(t, err)
	assert.Empty(t, recs)

	require.NoError(t, os.WriteFile(p, []byte(`{"a":1}`), 0o644))
	_, err = ReadRecords(p)
	assert.Error(t, err, "a single object is not an array")
	require.NoError(t, os.WriteFile(p, []byte(`[1]`), 0o644))
	_, err = ReadRecords(p)
	assert.Error(t, err, "an element that is not an object")
	require.NoError(t, os.WriteFile(p, []byte(`[[1]]`), 0o644))
	_, err = ReadRecords(p)
	assert.Error(t, err, "an element that is an array")
}

func TestParseRecordObject(t *testing.T) {
	m, err := ParseRecordObject(append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"a":1}`)...), "src.json")
	require.NoError(t, err)
	assert.Contains(t, m, "a")

	for _, bad := range []string{`[]`, `1`, `{"a":1} {"b":2}`, `{`, ``} {
		_, err := ParseRecordObject([]byte(bad), "src.json")
		require.Error(t, err, bad)
		assert.Equal(t, 1, CodeOf(err))
		assert.Contains(t, err.Error(), "src.json")
	}
}

func TestListFilter(t *testing.T) {
	mk := func(id, fileName, title, problem, updated string) Item {
		it := mkItem("p", "b", id, fileName, title)
		it.Problem, it.UpdatedAt = problem, updated
		return it
	}
	items := []Item{
		mk("003", "a-alpha", "Alpha", "about RLS", "2026-01-03"),
		mk("001", "B-beta", "Beta", "other", "2026-01-01"),
		mk("002", "needle-gamma", "Gamma", "rls again", "2026-01-02"),
	}
	page, err := ListFilter(items, ListOptions{Match: "rls"})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total, "case-insensitive match on problem")

	page, err = ListFilter(items, ListOptions{Match: "NEEDLE"})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total, "--match also searches file_name")
	assert.Equal(t, "Gamma", page.Items[0].Title)

	page, err = ListFilter(items, ListOptions{})
	require.NoError(t, err)
	var titles []string
	for _, it := range page.Items {
		titles = append(titles, it.Title)
	}
	assert.Equal(t, []string{"Alpha", "Beta", "Gamma"}, titles, "default order: created_at, then file_name")

	page, err = ListFilter(items, ListOptions{Order: "desc"})
	require.NoError(t, err)
	assert.Equal(t, "Gamma", page.Items[0].Title, "desc reverses the default order")

	page, err = ListFilter(items, ListOptions{Sort: "file_name"})
	require.NoError(t, err)
	assert.Equal(t, "a-alpha", page.Items[0].FileName)
	assert.Equal(t, "B-beta", page.Items[1].FileName, "file_name sorts ignoring case")
	assert.Equal(t, "needle-gamma", page.Items[2].FileName)

	page, err = ListFilter(items, ListOptions{Sort: "local_id"})
	require.NoError(t, err)
	assert.Equal(t, "001", page.Items[0].LocalID, "local_id sorts by (phase, branch, local_id)")
	assert.Equal(t, "003", page.Items[2].LocalID)

	page, err = ListFilter(items, ListOptions{Sort: "updated_at", Order: "desc", Limit: "2", Offset: "1"})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total, "total is before limit/offset")
	require.Len(t, page.Items, 2)
	assert.Equal(t, "Gamma", page.Items[0].Title)
	assert.Equal(t, "Beta", page.Items[1].Title)
	require.NotNil(t, page.Limit)
	assert.Equal(t, 2, *page.Limit)

	page, err = ListFilter(items, ListOptions{Offset: "10"})
	require.NoError(t, err)
	assert.Empty(t, page.Items)
	assert.Nil(t, page.Limit)

	for _, bad := range []ListOptions{
		{Match: "("}, {Order: "up"}, {Sort: "nope"}, {Limit: "0"}, {Limit: "x"}, {Offset: "-1"},
	} {
		_, err := ListFilter(items, bad)
		require.Error(t, err, "%+v", bad)
		assert.Equal(t, 2, CodeOf(err))
	}
}
