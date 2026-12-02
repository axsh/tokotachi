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
	assert.Contains(t, err.Error(), "duplicate uuid")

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
