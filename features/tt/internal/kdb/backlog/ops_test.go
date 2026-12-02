package backlog

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/axsh/tokotachi/features/tt/internal/kdb/paths"
)

func newOps(t *testing.T) Ops {
	t.Helper()
	root := t.TempDir()
	return Ops{P: paths.Paths{
		Workspace: root,
		CorpusDir: filepath.Join(root, "features", "backlog", "corpus"),
		DataDir:   filepath.Join(root, "features", "backlog", "data"),
		DBPath:    filepath.Join(root, "features", "backlog", "data", "backlog.sqlite"),
		TmpDir:    filepath.Join(root, "tmp", "kdb", "backlog"),
		DataJSON:  filepath.Join(root, "features", "backlog", "data", "items.json"),
		TmpJSON:   filepath.Join(root, "tmp", "kdb", "backlog", "items.json"),
		Today:     "2026-11-18",
	}}
}

// newClone returns an Ops with its own database, data and tmp that shares corpusDir
// with other (a second clone of the same Git repository).
func newClone(t *testing.T, other Ops) Ops {
	t.Helper()
	o := newOps(t)
	o.P.CorpusDir = other.P.CorpusDir
	return o
}

// testFileName derives a valid file_name from a title ("Alpha rule" -> "t-alpha-rule").
func testFileName(title string) string {
	var b strings.Builder
	b.WriteString("t")
	dash := false
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash || b.Len() == 1 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			continue
		}
		dash = true
	}
	return b.String()
}

func hasArg(args []string, name string) bool {
	for _, a := range args {
		if a == name {
			return true
		}
	}
	return false
}

func addItem(t *testing.T, o Ops, title string, extra ...string) Item {
	t.Helper()
	args := append([]string{"--phase", "000-foundation", "--branch", "main", "--title", title, "--kind", "確認事項"}, extra...)
	if !hasArg(args, "--file-name") {
		args = append(args, "--file-name", testFileName(title))
	}
	f, _, err := ParseFlags(AddFlags, args)
	require.NoError(t, err)
	res, err := o.Add(f)
	require.NoError(t, err)
	return res["item"].(Item)
}

func flagsOf(t *testing.T, allowed []string, args ...string) Flags {
	t.Helper()
	f, _, err := ParseFlags(allowed, args)
	require.NoError(t, err)
	return f
}

func keyArgs(it Item) []string {
	return []string{"--phase", it.Phase, "--branch", it.Branch, "--id", it.LocalID}
}

func TestParseFlags(t *testing.T) {
	f, pos, err := ParseFlags([]string{"a", "b"}, []string{"--a", "1", "--b=2", "x"})
	require.NoError(t, err)
	assert.Equal(t, "1", f.Get("a"))
	assert.Equal(t, "2", f.Get("b"))
	assert.Equal(t, []string{"x"}, pos)

	_, _, err = ParseFlags([]string{"a"}, []string{"--zzz", "1"})
	assert.Equal(t, 2, CodeOf(err))
	assert.Contains(t, err.Error(), "unknown flag --zzz")
	_, _, err = ParseFlags([]string{"a"}, []string{"--a"})
	assert.Contains(t, err.Error(), "requires a value")
	f, _, err = ParseFlags([]string{"a"}, []string{"--a", ""})
	require.NoError(t, err)
	assert.True(t, f.Has("a"))
	assert.Error(t, f.Need("a"), "empty value fails Need")
}

func TestFlagSetsMentionFileNameAndUUID(t *testing.T) {
	assert.Contains(t, AddFlags, "file-name")
	assert.Contains(t, GetFlags, "file-name")
	assert.Contains(t, GetFlags, "uuid")
	assert.Contains(t, UpdateFlags, "file-name")
	assert.Contains(t, UpdateFlags, "uuid")
	assert.Contains(t, ResolveFlags, "uuid")
}

func TestOps_AddDefaultsAndAutoID(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "first", "--file-name", "First-Item")
	b := addItem(t, o, "second", "--problem", "p")
	assert.Equal(t, "000", a.LocalID)
	assert.Equal(t, "001", b.LocalID)
	assert.Equal(t, "First-Item", a.FileName, "the file_name is stored as given")
	assert.Equal(t, "t-second", b.FileName)
	assert.Equal(t, StateUnconfirmed, a.State)
	require.NotNil(t, a.StateDate)
	assert.Equal(t, "2026-11-18", *a.StateDate)
	assert.Equal(t, "2026-11-18", a.CreatedAt)
	assert.Equal(t, "2026-11-18", a.UpdatedAt)
	assert.True(t, ValidUUID(a.UUID))
	assert.NotEqual(t, a.UUID, b.UUID)
	assert.Equal(t, "p", b.Problem)

	// Explicit duplicate id fails with exit 1.
	f := flagsOf(t, AddFlags, "--phase", "000-foundation", "--branch", "main", "--title", "x", "--kind", "先送り",
		"--id", "000", "--file-name", "other-name")
	_, err := o.Add(f)
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
}

func TestOps_AddRequiresFileName(t *testing.T) {
	o := newOps(t)
	f := flagsOf(t, AddFlags, "--phase", "p", "--branch", "b", "--title", "t", "--kind", "確認事項")
	_, err := o.Add(f)
	require.Error(t, err)
	assert.Equal(t, 2, CodeOf(err))
	assert.Contains(t, err.Error(), "--file-name")
}

func TestOps_AddInvalidFileNames(t *testing.T) {
	o := newOps(t)
	for _, bad := range []string{"日本語", "a b", ".x", "x.", strings.Repeat("a", 129), "CON"} {
		f := flagsOf(t, AddFlags, "--phase", "p", "--branch", "b", "--title", "t", "--kind", "確認事項", "--file-name", bad)
		_, err := o.Add(f)
		require.Error(t, err, bad)
		assert.Equal(t, 2, CodeOf(err), bad)
	}
}

func TestOps_AddFileNameConflict(t *testing.T) {
	o := newOps(t)
	first := addItem(t, o, "first", "--file-name", "Acs-Tag")

	f := flagsOf(t, AddFlags, "--phase", "000-foundation", "--branch", "main", "--title", "second", "--kind", "確認事項",
		"--file-name", "acs-tag")
	_, err := o.Add(f)
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	var oe *OpError
	require.True(t, errors.As(err, &oe))
	conflict, ok := oe.Extra["conflict"].(map[string]any)
	require.True(t, ok, "a failed add carries the existing item under conflict")
	assert.Equal(t, "Acs-Tag", conflict["file_name"])
	assert.Equal(t, first.UUID, conflict["uuid"])
	assert.Equal(t, "first", conflict["title"])
	assert.Equal(t, "acs-tag", oe.Extra["requested_file_name"])
	assert.Contains(t, err.Error(), "unique")
	assert.Contains(t, err.Error(), "serial number", "the message tells not to append a serial number")

	res, err := o.List(flagsOf(t, ListFlags, "--include-closed", "1"))
	require.NoError(t, err)
	assert.Equal(t, 1, res["total"], "the second item was not created")

	third := addItem(t, o, "third")
	assert.Equal(t, "001", third.LocalID, "the failed add did not consume a local_id")
}

func TestOps_AddUsageErrors(t *testing.T) {
	o := newOps(t)
	cases := [][]string{
		{"--branch", "b", "--title", "t", "--kind", "確認事項", "--file-name", "n"},                       // phase missing
		{"--phase", "p", "--branch", "b", "--title", "t", "--kind", "bad", "--file-name", "n"},           // bad kind
		{"--phase", "p q", "--branch", "b", "--title", "t", "--kind", "確認事項", "--file-name", "n"},      // bad name
		{"--phase", "p", "--branch", "b", "--title", "t", "--kind", "確認事項", "--file-name", "n", "--state", "x"},
		{"--phase", "p", "--branch", "b", "--title", "t", "--kind", "確認事項", "--file-name", "n", "--state-date", "2026"},
		{"--phase", "p", "--branch", "b", "--title", "t", "--kind", "確認事項", "--file-name", "n", "--id", "1"},
	}
	for _, args := range cases {
		f := flagsOf(t, AddFlags, args...)
		_, err := o.Add(f)
		require.Error(t, err, "%v", args)
		assert.Equal(t, 2, CodeOf(err), "%v", args)
	}
}

func TestOps_GetByUUIDAndKey(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "first")
	other := addItem(t, o, "second")

	res, err := o.Get(flagsOf(t, GetFlags, "--uuid", a.UUID))
	require.NoError(t, err)
	assert.Equal(t, a, res["item"])

	res, err = o.Get(flagsOf(t, GetFlags, keyArgs(a)...))
	require.NoError(t, err)
	assert.Equal(t, a, res["item"])

	// Upper-case uuid is accepted (lower-cased for lookup).
	res, err = o.Get(flagsOf(t, GetFlags, "--uuid", upper(a.UUID)))
	require.NoError(t, err)
	assert.Equal(t, a, res["item"])

	// uuid and key of different items -> exit 1.
	_, err = o.Get(flagsOf(t, GetFlags, append([]string{"--uuid", a.UUID}, keyArgs(other)...)...))
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	assert.Contains(t, err.Error(), "does not match")

	_, err = o.Get(flagsOf(t, GetFlags))
	assert.Equal(t, 2, CodeOf(err))
	_, err = o.Get(flagsOf(t, GetFlags, "--uuid", "nope"))
	assert.Equal(t, 2, CodeOf(err))
	_, err = o.Get(flagsOf(t, GetFlags, "--phase", "p"))
	assert.Equal(t, 2, CodeOf(err), "incomplete key")
	_, err = o.Get(flagsOf(t, GetFlags, "--uuid", "550e8400-e29b-41d4-a716-446655440000"))
	assert.Equal(t, 1, CodeOf(err), "unknown uuid")
}

func TestOps_GetByFileName(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "first", "--file-name", "My-Item")
	other := addItem(t, o, "second")

	res, err := o.Get(flagsOf(t, GetFlags, "--file-name", "my-ITEM"))
	require.NoError(t, err)
	assert.Equal(t, a, res["item"], "lookup ignores case")

	_, err = o.Get(flagsOf(t, GetFlags, "--uuid", other.UUID, "--file-name", "My-Item"))
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	assert.Contains(t, err.Error(), "does not match")

	res, err = o.Get(flagsOf(t, GetFlags, "--uuid", a.UUID, "--file-name", "My-Item"))
	require.NoError(t, err)
	assert.Equal(t, a, res["item"], "selectors that agree are accepted")

	_, err = o.Get(flagsOf(t, GetFlags, "--file-name", "no-such-name"))
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	_, err = o.Get(flagsOf(t, GetFlags, "--file-name", "a b"))
	assert.Equal(t, 2, CodeOf(err))
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'f' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func TestOps_UpdateTransitions(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "first", "--history", "h1")
	key := keyArgs(a)
	upd := func(extra ...string) (map[string]any, error) {
		return o.Update(flagsOf(t, UpdateFlags, append(append([]string{}, key...), extra...)...))
	}

	res, err := upd("--state", "確認中", "--append-history", "h2")
	require.NoError(t, err)
	it := res["item"].(Item)
	assert.Equal(t, "確認中", it.State)
	assert.Equal(t, "h1\nh2", it.History)
	assert.Equal(t, a.UUID, it.UUID, "uuid never changes")
	assert.Equal(t, a.FileName, it.FileName, "file_name is untouched unless asked")

	// append-history on empty history does not add a leading newline.
	b := addItem(t, o, "second")
	res, err = o.Update(flagsOf(t, UpdateFlags, append(keyArgs(b), "--append-history", "first")...))
	require.NoError(t, err)
	assert.Equal(t, "first", res["item"].(Item).History)

	// state-date empty clears to null.
	res, err = upd("--state-date", "")
	require.NoError(t, err)
	assert.Nil(t, res["item"].(Item).StateDate)

	for _, bad := range [][]string{
		{"--state", "決着"},
		{"--state", "取り下げ"},
		{"--history", "x", "--append-history", "y"},
		{"--title", ""},
		{},
		{"--kind", "nope"},
		{"--state-date", "bad"},
	} {
		_, err := upd(bad...)
		require.Error(t, err, "%v", bad)
		assert.Equal(t, 2, CodeOf(err), "%v", bad)
	}

	_, err = o.Update(flagsOf(t, UpdateFlags, "--phase", "x", "--branch", "y", "--id", "001", "--title", "t"))
	assert.Equal(t, 1, CodeOf(err), "missing item")
}

func TestOps_UpdateAndResolveByUUID(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "first")
	other := addItem(t, o, "second")

	res, err := o.Update(flagsOf(t, UpdateFlags, "--uuid", a.UUID, "--title", "changed"))
	require.NoError(t, err, "no --phase/--branch/--id needed")
	assert.Equal(t, "changed", res["item"].(Item).Title)
	assert.Equal(t, a.UUID, res["item"].(Item).UUID)

	_, err = o.Update(flagsOf(t, UpdateFlags, append([]string{"--uuid", a.UUID, "--title", "x"}, keyArgs(other)...)...))
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err), "a uuid and the key of another item do not match")
	assert.Contains(t, err.Error(), "does not match")

	_, err = o.Update(flagsOf(t, UpdateFlags, "--title", "x"))
	assert.Equal(t, 2, CodeOf(err), "an item must be selected")
	_, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", "nope", "--title", "x"))
	assert.Equal(t, 2, CodeOf(err))
	_, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", "550e8400-e29b-41d4-a716-446655440000", "--title", "x"))
	assert.Equal(t, 1, CodeOf(err))

	res, err = o.Resolve(flagsOf(t, ResolveFlags, "--uuid", upper(a.UUID), "--state", "決着", "--decision", "go"))
	require.NoError(t, err)
	assert.Equal(t, "決着", res["item"].(Item).State)
	assert.Equal(t, "go", res["item"].(Item).Decision)
	_, err = o.Resolve(flagsOf(t, ResolveFlags, "--state", "決着"))
	assert.Equal(t, 2, CodeOf(err))
}

func TestOps_UpdateFileName(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "first", "--file-name", "first-name")
	other := addItem(t, o, "second", "--file-name", "Taken-Name")

	res, err := o.Update(flagsOf(t, UpdateFlags, "--uuid", a.UUID, "--file-name", "renamed-item", "--title", "retitled"))
	require.NoError(t, err)
	it := res["item"].(Item)
	assert.Equal(t, "renamed-item", it.FileName)
	assert.Equal(t, "retitled", it.Title, "--file-name can be combined with other fields")

	_, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", a.UUID, "--file-name", "taken-name"))
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	var oe *OpError
	require.True(t, errors.As(err, &oe))
	conflict := oe.Extra["conflict"].(map[string]any)
	assert.Equal(t, other.UUID, conflict["uuid"])
	assert.Equal(t, "Taken-Name", conflict["file_name"])
	assert.Equal(t, "taken-name", oe.Extra["requested_file_name"])
	got, err := o.Get(flagsOf(t, GetFlags, "--uuid", a.UUID))
	require.NoError(t, err)
	assert.Equal(t, "renamed-item", got["item"].(Item).FileName, "a failed rename changes nothing")

	// A change of letter case only is the same item, so it is allowed.
	res, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", a.UUID, "--file-name", "RENAMED-item"))
	require.NoError(t, err)
	assert.Equal(t, "RENAMED-item", res["item"].(Item).FileName)

	_, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", a.UUID, "--file-name", "not valid"))
	assert.Equal(t, 2, CodeOf(err))
	_, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", a.UUID, "--file-name", ""))
	assert.Equal(t, 2, CodeOf(err), "an empty file_name is invalid")
}

func TestOps_Resolve(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "first")
	key := keyArgs(a)

	_, err := o.Resolve(flagsOf(t, ResolveFlags, append(key, "--state", "確認中")...))
	assert.Equal(t, 2, CodeOf(err), "resolve only closes")

	res, err := o.Resolve(flagsOf(t, ResolveFlags, append(key, "--state", "決着", "--decision", "go")...))
	require.NoError(t, err)
	it := res["item"].(Item)
	assert.Equal(t, "決着", it.State)
	assert.Equal(t, "go", it.Decision)
	assert.Equal(t, "2026-11-18", *it.StateDate)

	// Without --decision the column is left unchanged.
	res, err = o.Resolve(flagsOf(t, ResolveFlags, append(key, "--state", "取り下げ")...))
	require.NoError(t, err)
	assert.Equal(t, "go", res["item"].(Item).Decision)
	assert.Equal(t, "取り下げ", res["item"].(Item).State)

	_, err = o.Resolve(flagsOf(t, ResolveFlags, "--phase", "x", "--branch", "y", "--id", "001", "--state", "決着"))
	assert.Equal(t, 1, CodeOf(err))
}

func TestOps_ListFilters(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "Alpha rule")
	addItem(t, o, "Beta", "--kind", "先送り")
	c := addItem(t, o, "Gamma")
	_, err := o.Resolve(flagsOf(t, ResolveFlags, append(keyArgs(c), "--state", "決着")...))
	require.NoError(t, err)

	total := func(args ...string) (int, []Item) {
		res, err := o.List(flagsOf(t, ListFlags, args...))
		require.NoError(t, err)
		return res["total"].(int), res["items"].([]Item)
	}
	n, _ := total()
	assert.Equal(t, 2, n, "closed items are excluded by default")
	n, _ = total("--include-closed", "1")
	assert.Equal(t, 3, n)
	n, items := total("--state", "決着")
	assert.Equal(t, 1, n, "explicit --state returns closed items")
	assert.Equal(t, c.UUID, items[0].UUID)
	n, items = total("--match", "RULE")
	assert.Equal(t, 1, n)
	assert.Equal(t, a.UUID, items[0].UUID)
	n, items = total("--match", "t-beta")
	assert.Equal(t, 1, n, "--match searches file_name too")
	assert.Equal(t, "Beta", items[0].Title)
	n, _ = total("--kind", "先送り")
	assert.Equal(t, 1, n)
	n, items = total("--include-closed", "1", "--limit", "1", "--offset", "1", "--sort", "title", "--order", "desc")
	assert.Equal(t, 3, n)
	require.Len(t, items, 1)
	assert.Equal(t, "Beta", items[0].Title)
	_, items = total("--include-closed", "1", "--sort", "file_name")
	assert.Equal(t, "t-alpha-rule", items[0].FileName)

	_, err = o.List(flagsOf(t, ListFlags, "--state", "bad"))
	assert.Equal(t, 2, CodeOf(err))
	_, err = o.List(flagsOf(t, ListFlags, "--match", "("))
	assert.Equal(t, 2, CodeOf(err))
}

// Full pipeline: distill -> dump -> merge -> pack -> unpack -> restore keeps uuids and
// file names, one file per record is written, and the content hash is stable.
func TestOps_PipelineRoundTrip(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "first", "--file-name", "first-item")
	b := addItem(t, o, "second", "--file-name", "second-item")

	_, err := o.Distill()
	require.NoError(t, err)
	_, err = o.Dump()
	require.NoError(t, err)
	res, err := o.Merge("")
	require.NoError(t, err)
	data := res["data"].(map[string]any)
	assert.Equal(t, true, data["restored"])
	assert.Equal(t, 0, data["merge"].(MergeSummary).ConflictCount)

	res, err = o.Pack()
	require.NoError(t, err)
	packed := res["data"].(PackResult)
	hash1 := packed.ContentHash
	assert.Equal(t, 2, packed.FileCount)
	assert.Equal(t, 2, packed.Written)
	res, err = o.Pack()
	require.NoError(t, err)
	assert.Equal(t, hash1, res["data"].(PackResult).ContentHash)
	assert.Equal(t, 0, res["data"].(PackResult).Written, "the second pack writes nothing")

	items := filepath.Join(o.P.CorpusDir, "items")
	assert.ElementsMatch(t, []string{"first-item.json", "second-item.json"}, listJSON(t, items))
	manifest, err := os.ReadFile(filepath.Join(o.P.CorpusDir, "manifest.json"))
	require.NoError(t, err)
	assert.Equal(t, manifestV2, string(manifest))
	raw, err := os.ReadFile(filepath.Join(items, "first-item.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "local_id", "the table primary key is not stored in the corpus")
	assert.Contains(t, string(raw), a.UUID)

	rep, err := o.StatusReport()
	require.NoError(t, err)
	assert.False(t, rep.Dirty, "reasons: %v", rep.Reasons)
	assert.Equal(t, hash1, rep.CorpusHash)
	assert.Equal(t, hash1, rep.DBHash)
	assert.Equal(t, 2, rep.ItemCount)

	// Local change makes the status dirty.
	_, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", a.UUID, "--title", "changed"))
	require.NoError(t, err)
	rep, err = o.StatusReport()
	require.NoError(t, err)
	assert.True(t, rep.Dirty)
	assert.NotEmpty(t, rep.Reasons)

	// A rename followed by pack replaces the old corpus file with the new one.
	_, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", a.UUID, "--file-name", "first-renamed"))
	require.NoError(t, err)
	_, err = o.Dump()
	require.NoError(t, err)
	_, err = o.Merge("tmp") // the database is the newer side
	require.NoError(t, err)
	res, err = o.Pack()
	require.NoError(t, err)
	assert.Equal(t, 1, res["data"].(PackResult).Removed)
	assert.ElementsMatch(t, []string{"first-renamed.json", "second-item.json"}, listJSON(t, items))
	rep, err = o.StatusReport()
	require.NoError(t, err)
	assert.False(t, rep.Dirty, "reasons: %v", rep.Reasons)

	// Wipe the cache + data, then rebuild from the corpus: uuid, file_name and hash survive.
	require.NoError(t, os.Remove(o.P.DataJSON))
	require.NoError(t, os.Remove(o.P.DBPath))
	_, err = o.Unpack()
	require.NoError(t, err)
	res, err = o.Restore()
	require.NoError(t, err)
	assert.Equal(t, 2, res["data"].(map[string]any)["restored"])
	got, err := o.Get(flagsOf(t, GetFlags, "--uuid", b.UUID))
	require.NoError(t, err)
	assert.Equal(t, b.Record(), got["item"].(Item).Record())
	got, err = o.Get(flagsOf(t, GetFlags, "--file-name", "first-renamed"))
	require.NoError(t, err)
	assert.Equal(t, a.UUID, got["item"].(Item).UUID)
	rep, err = o.StatusReport()
	require.NoError(t, err)
	assert.False(t, rep.Dirty, "reasons: %v", rep.Reasons)
}

func TestOps_RestoreReassignsLocalIDs(t *testing.T) {
	o := newOps(t)
	mk := func(branch, name, created string) Record {
		r := mkRecord("p", branch, name, name)
		r.CreatedAt = created
		return r
	}
	recs := []Record{
		mk("b", "late", "2026-11-03"), mk("b", "early", "2026-11-01"),
		mk("b", "middle", "2026-11-02"), mk("c", "solo", "2026-11-05"),
	}
	require.NoError(t, WriteRecords(o.P.DataJSON, recs))
	_, err := o.Restore()
	require.NoError(t, err)

	want := map[string]string{"early": "000", "middle": "001", "late": "002", "solo": "000"}
	for _, r := range recs {
		got, err := o.Get(flagsOf(t, GetFlags, "--uuid", r.UUID))
		require.NoError(t, err)
		assert.Equal(t, want[r.FileName], got["item"].(Item).LocalID, r.FileName)
	}
}

// Two clones add different records at the same time. Both get local_id 000 in their own
// database, yet the corpus has no clash: one file per record, an unchanged manifest.
func TestOps_TwoClonesNoCorpusConflict(t *testing.T) {
	a := newOps(t)
	b := newClone(t, a)
	itemA := addItem(t, a, "from a", "--file-name", "record-from-a")
	itemB := addItem(t, b, "from b", "--file-name", "record-from-b")
	assert.Equal(t, "000", itemA.LocalID)
	assert.Equal(t, "000", itemB.LocalID, "the same table key in both databases")

	_, err := a.Dump()
	require.NoError(t, err)
	_, err = a.Merge("")
	require.NoError(t, err)
	_, err = a.Pack()
	require.NoError(t, err)
	manifestA, err := os.ReadFile(filepath.Join(a.P.CorpusDir, "manifest.json"))
	require.NoError(t, err)

	// Clone B pulls A's corpus: unpack, then merge its own dump.
	_, err = b.Dump()
	require.NoError(t, err)
	_, err = b.Unpack()
	require.NoError(t, err)
	res, err := b.Merge("")
	require.NoError(t, err)
	data := res["data"].(map[string]any)
	assert.Equal(t, 0, data["merge"].(MergeSummary).ConflictCount)
	assert.Equal(t, true, data["restored"])
	_, err = b.Pack()
	require.NoError(t, err)

	list, err := b.List(flagsOf(t, ListFlags))
	require.NoError(t, err)
	assert.Equal(t, 2, list["total"])
	seen := map[string]bool{}
	for _, it := range list["items"].([]Item) {
		k := KeyOf(it).String()
		assert.False(t, seen[k], "table key %s is unique after the restore", k)
		seen[k] = true
	}
	assert.ElementsMatch(t, []string{"record-from-a.json", "record-from-b.json"}, listJSON(t, filepath.Join(b.P.CorpusDir, "items")))
	manifestB, err := os.ReadFile(filepath.Join(b.P.CorpusDir, "manifest.json"))
	require.NoError(t, err)
	assert.Equal(t, string(manifestA), string(manifestB), "the manifest never changes")
}

func TestOps_MergeFileNameConflict(t *testing.T) {
	o := newOps(t)
	local := addItem(t, o, "local", "--file-name", "x")
	_, err := o.Dump()
	require.NoError(t, err)
	remote := mkRecord("000-foundation", "main", "X", "remote")
	require.NoError(t, WriteRecords(o.P.DataJSON, []Record{remote}))

	res, err := o.Merge("")
	require.NoError(t, err, "merge CLI contract: conflicts are not an error")
	data := res["data"].(map[string]any)
	assert.Equal(t, false, data["restored"])
	sum := data["merge"].(MergeSummary)
	assert.Equal(t, 1, sum.ConflictCount)
	require.Len(t, sum.FileNameConflicts, 1)
	assert.ElementsMatch(t, []ConflictParty{
		{UUID: local.UUID, Title: "local", FileName: "x"},
		{UUID: remote.UUID, Title: "remote", FileName: "X"},
	}, sum.FileNameConflicts[0].Items)
	_, err = o.MergeResult("")
	assert.ErrorIs(t, err, ErrMergeConflict)
	_, err = o.MergeResult("tmp")
	assert.ErrorIs(t, err, ErrMergeConflict, "--prefer does not resolve a file_name conflict")

	// distill and pack refuse the data that still holds both records.
	_, err = o.Distill()
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	var oe *OpError
	require.True(t, errors.As(err, &oe))
	reports := oe.Extra["reports"].([]any)
	var texts []string
	for _, r := range reports {
		for _, p := range r.(DistillReport).Problems {
			texts = append(texts, p.Problem)
		}
	}
	assert.Contains(t, strings.Join(texts, "\n"), "duplicate file_name")
	_, err = o.Pack()
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	assert.Contains(t, err.Error(), "file_name")

	// Recovery: rename the local record, dump again, restore the remote side, merge.
	_, err = o.Update(flagsOf(t, UpdateFlags, "--uuid", local.UUID, "--file-name", "x-local"))
	require.NoError(t, err)
	_, err = o.Dump()
	require.NoError(t, err)
	require.NoError(t, WriteRecords(o.P.DataJSON, []Record{remote}))
	res, err = o.Merge("")
	require.NoError(t, err)
	data = res["data"].(map[string]any)
	assert.Equal(t, true, data["restored"])
	assert.Equal(t, 0, data["merge"].(MergeSummary).ConflictCount)
	list, err := o.List(flagsOf(t, ListFlags))
	require.NoError(t, err)
	assert.Equal(t, 2, list["total"])
}

func TestOps_MergeConflictAbsorbed(t *testing.T) {
	o := newOps(t)
	a := addItem(t, o, "local")
	_, err := o.Dump()
	require.NoError(t, err)
	// The corpus side has the same uuid with different content.
	other := a.Record()
	other.Title = "from corpus"
	require.NoError(t, WriteRecords(o.P.DataJSON, []Record{other}))

	res, err := o.Merge("")
	require.NoError(t, err, "merge CLI contract: conflicts are not an error")
	data := res["data"].(map[string]any)
	assert.Equal(t, false, data["restored"])
	assert.Equal(t, 1, data["merge"].(MergeSummary).ConflictCount)

	// The internal runner reports the conflict (used by systematize).
	_, err = o.MergeResult("")
	assert.ErrorIs(t, err, ErrMergeConflict)

	// distill and pack now refuse the conflicting data/items.json.
	_, err = o.Distill()
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	_, err = o.Pack()
	require.Error(t, err)

	// The conflicting merge left both records in data/items.json; the documented
	// recovery is to restore data (unpack) and merge with --prefer.
	require.NoError(t, WriteRecords(o.P.DataJSON, []Record{other}))
	res, err = o.Merge("data")
	require.NoError(t, err)
	assert.Equal(t, true, res["data"].(map[string]any)["restored"])
	got, err := o.Get(flagsOf(t, GetFlags, "--uuid", a.UUID))
	require.NoError(t, err)
	assert.Equal(t, "from corpus", got["item"].(Item).Title)
}

func TestOps_MergeRequiresDump(t *testing.T) {
	o := newOps(t)
	_, err := o.Merge("")
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	assert.Contains(t, err.Error(), "dump not found")
	_, err = o.Merge("bogus")
	assert.Equal(t, 2, CodeOf(err))
}

func TestOps_DistillCollapsesIdenticalDuplicatesInData(t *testing.T) {
	o := newOps(t)
	r := mkRecord("p", "b", "x-name", "x")
	require.NoError(t, WriteRecords(o.P.DataJSON, []Record{r, r}))
	res, err := o.Distill()
	require.NoError(t, err)
	rep := res["data"].(map[string]any)["data_json"].(DistillReport)
	assert.Equal(t, 1, rep.Collapsed)
	assert.True(t, rep.Rewritten)
	back, err := ReadRecords(o.P.DataJSON)
	require.NoError(t, err)
	assert.Len(t, back, 1)
	raw, _ := os.ReadFile(o.P.DataJSON)
	assert.NotContains(t, string(raw), "local_id")
}

func TestOps_RestoreAndPackNeedDataJSON(t *testing.T) {
	o := newOps(t)
	_, err := o.Restore()
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	_, err = o.Pack()
	require.Error(t, err)
	_, err = o.Unpack()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "manifest not found")
}

func TestOps_StatusWithLegacyCorpus(t *testing.T) {
	o := newOps(t)
	var recs []Record
	for i := 0; i < 3; i++ {
		recs = append(recs, mkRecord("000-foundation", "main", "ignored", "legacy item"))
	}
	writeLegacyCorpus(t, o.P.CorpusDir, recs)

	_, err := o.Unpack()
	require.NoError(t, err)
	_, err = o.Restore()
	require.NoError(t, err)
	rep, err := o.StatusReport()
	require.NoError(t, err)
	assert.False(t, rep.Dirty, "reasons: %v", rep.Reasons)
	assert.Equal(t, rep.CorpusHash, rep.DBHash, "a legacy corpus hashes to the same value as the database")
	assert.Equal(t, 3, rep.ItemCount)
}

func TestOps_MigrateUUIDs(t *testing.T) {
	o := newOps(t)
	in := filepath.Join(t.TempDir(), "legacy.json")
	valid := "550e8400-e29b-41d4-a716-446655440000"
	require.NoError(t, os.WriteFile(in, []byte(`[
	  {"phase":"p","branch":"b","local_id":"001","title":"a","uuid":"`+valid+`","logical_uuid":"old"},
	  {"phase":"p","branch":"b","local_id":"002","title":"b"},
	  {"phase":"p","branch":"b","local_id":"003","title":"c","uuid":"garbage"}
	]`), 0o644))
	res, err := o.MigrateUUIDs(flagsOf(t, []string{"in", "out"}, "--in", in))
	require.NoError(t, err)
	assert.Equal(t, 3, res["count"])
	assert.Equal(t, 2, res["assigned"])
	assert.Equal(t, 1, res["logical_uuid_removed"])
	recs, err := ReadRecords(in)
	require.NoError(t, err)
	assert.Equal(t, valid, recs[0].UUID, "valid uuid is kept")
	assert.True(t, ValidUUID(recs[1].UUID))
	assert.True(t, ValidUUID(recs[2].UUID))
	for _, r := range recs {
		assert.Equal(t, r.UUID, r.FileName, "file_name is the uuid")
	}
	assert.Empty(t, FindProblems(recs))
	raw, _ := os.ReadFile(in)
	var generic []map[string]any
	require.NoError(t, json.Unmarshal(raw, &generic))
	assert.NotContains(t, generic[0], "logical_uuid")
	assert.NotContains(t, generic[0], "local_id", "the table primary key is not written")

	_, err = o.MigrateUUIDs(flagsOf(t, []string{"in", "out"}, "--in", in, "--out", "-"))
	assert.Equal(t, 2, CodeOf(err))
	_, err = o.MigrateUUIDs(flagsOf(t, []string{"in", "out"}))
	assert.Equal(t, 2, CodeOf(err))
}

func TestAdapters_StatusAndPipeline(t *testing.T) {
	o := newOps(t)
	addItem(t, o, "first")
	ctx := context.Background()

	raw, err := statusAdapter{}.Status(ctx, o.P)
	require.NoError(t, err)
	var st struct {
		OK   bool `json:"ok"`
		Data struct {
			Dirty bool `json:"dirty"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(raw, &st))
	assert.True(t, st.OK)
	assert.True(t, st.Data.Dirty, "no corpus yet")

	var pa pipelineAdapter
	require.NoError(t, pa.Distill(ctx, o.P))
	require.NoError(t, pa.Dump(ctx, o.P))
	require.NoError(t, pa.Merge(ctx, o.P, ""))
	require.NoError(t, pa.Pack(ctx, o.P))

	raw, err = statusAdapter{}.Status(ctx, o.P)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &st))
	assert.False(t, st.Data.Dirty)
}

func TestAdapters_DistillProblemsInMessage(t *testing.T) {
	o := newOps(t)
	s, err := Open(o.P.DBPath)
	require.NoError(t, err)
	bad := mkItem("p", "b", "001", "bad-state", "x")
	bad.State = "weird"
	require.NoError(t, s.Insert(bad))
	s.Close()
	err = pipelineAdapter{}.Distill(context.Background(), o.P)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid state: weird")
}
