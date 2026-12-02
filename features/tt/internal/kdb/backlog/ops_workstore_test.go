package backlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedCorpus writes recs as a format 3 corpus with the write-back itself.
func seedCorpus(t *testing.T, o Ops, recs []Record) {
	t.Helper()
	_, err := WriteBack(o.P.CorpusDir, recs, map[string]string{})
	require.NoError(t, err)
}

// statusOf runs Status and returns the report.
func statusOf(t *testing.T, o Ops) StatusReport {
	t.Helper()
	out, err := o.Status()
	require.NoError(t, err)
	return out["data"].(StatusReport)
}

// deleteFromStore removes one item from the work store, as a local deletion would.
func deleteFromStore(t *testing.T, o Ops, uuid string) {
	t.Helper()
	s, err := o.openExistingStore()
	require.NoError(t, err)
	defer s.Close()
	_, err = s.db.Exec("DELETE FROM items WHERE uuid = ?", uuid)
	require.NoError(t, err)
}

func TestOps_StatusImportsWhenStoreMissing(t *testing.T) {
	o := newOps(t)
	seedCorpus(t, o, []Record{testRecord(uuidN(1), "alpha", "A"), testRecord(uuidN(2), "beta", "B")})

	rep := statusOf(t, o)
	assert.Equal(t, 2, rep.ItemCount)
	assert.False(t, rep.Dirty, "a fresh import equals the base, so nothing is dirty")
	assert.True(t, fileExists(o.P.DBPath), "the work store is created by the import")
}

func TestOps_ImportFailureCreatesNoStore(t *testing.T) {
	o := newOps(t)
	writeManifestVersion(t, o.P.CorpusDir, FormatVersion)
	writeRawAt(t, o.P.CorpusDir, shardRelOf(t, uuidN(3)), []byte("not json"))

	_, err := o.Status()
	require.Error(t, err)
	assert.False(t, fileExists(o.P.DBPath), "a failed import must not leave an empty work store behind")
}

func TestOps_PackRefusesWhenStoreMissing(t *testing.T) {
	o := newOps(t)
	seedCorpus(t, o, []Record{testRecord(uuidN(4), "keep-a", "A"), testRecord(uuidN(5), "keep-b", "B")})
	before := len(listCorpusFiles(t, o.P.CorpusDir))

	_, err := o.Pack()
	require.Error(t, err, "without a work store the write-back must refuse")
	assert.False(t, fileExists(o.P.DBPath), "pack must not create a work store")
	assert.Equal(t, before, len(listCorpusFiles(t, o.P.CorpusDir)), "no corpus file may be removed")
}

func TestOps_PackRefusesUnimportedStore(t *testing.T) {
	o := newOps(t)
	seedCorpus(t, o, []Record{testRecord(uuidN(6), "keep", "K")})
	s, err := Open(o.P.DBPath)
	require.NoError(t, err)
	require.NoError(t, s.Close())

	_, err = o.Pack()
	require.Error(t, err, "a store that was never imported has no base and must not write back")
	assert.Len(t, listCorpusFiles(t, o.P.CorpusDir), 1)
}

func TestOps_PackRemovesOnlyDeletedBaseRecord(t *testing.T) {
	o := newOps(t)
	mine := testRecord(uuidN(7), "mine", "M")
	gone := testRecord(uuidN(8), "gone", "G")
	seedCorpus(t, o, []Record{mine, gone})
	statusOf(t, o) // import

	deleteFromStore(t, o, gone.UUID)
	other := testRecord(uuidN(9), "other-branch", "O")
	writeRecordAt(t, o.P.CorpusDir, shardRelOf(t, other.UUID), other)

	out, err := o.Pack()
	require.NoError(t, err)
	res := out["data"].(WriteBackResult)
	assert.Equal(t, 1, res.Removed)
	assert.False(t, fileExists(filepath.Join(o.P.CorpusDir, filepath.FromSlash(shardRelOf(t, gone.UUID)))))
	assert.True(t, fileExists(filepath.Join(o.P.CorpusDir, filepath.FromSlash(shardRelOf(t, other.UUID)))),
		"a record another branch added after the import must stay")
	assert.True(t, fileExists(filepath.Join(o.P.CorpusDir, filepath.FromSlash(shardRelOf(t, mine.UUID)))))
}

func TestOps_PackAfterRenameWritesNewContent(t *testing.T) {
	o := newOps(t)
	r := testRecord(uuidN(10), "old-name", "R")
	seedCorpus(t, o, []Record{r})
	statusOf(t, o)

	_, err := o.Update(flagsOf(t, UpdateFlags, "--uuid", r.UUID, "--file-name", "renamed-name"))
	require.NoError(t, err)
	_, err = o.Pack()
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(o.P.CorpusDir, filepath.FromSlash(shardRelOf(t, r.UUID))))
	require.NoError(t, err)
	assert.Contains(t, string(raw), "renamed-name", "the uuid keeps the file; the content carries the new name")
}

func TestOps_PackWritesOnlyChangedRecords(t *testing.T) {
	o := newOps(t)
	recs := []Record{testRecord(uuidN(11), "one", "1"), testRecord(uuidN(12), "two", "2"), testRecord(uuidN(13), "three", "3")}
	seedCorpus(t, o, recs)
	statusOf(t, o)

	_, err := o.Update(flagsOf(t, UpdateFlags, "--uuid", recs[1].UUID, "--title", "changed"))
	require.NoError(t, err)
	out, err := o.Pack()
	require.NoError(t, err)
	assert.Equal(t, 1, out["data"].(WriteBackResult).Written)
}

func TestOps_StatusCountsAddedChangedDeleted(t *testing.T) {
	o := newOps(t)
	recs := []Record{testRecord(uuidN(14), "a", "A"), testRecord(uuidN(15), "b", "B"), testRecord(uuidN(16), "c", "C")}
	seedCorpus(t, o, recs)
	statusOf(t, o)

	_, err := o.Update(flagsOf(t, UpdateFlags, "--uuid", recs[0].UUID, "--title", "A2"))
	require.NoError(t, err)
	deleteFromStore(t, o, recs[1].UUID)
	s, err := o.openExistingStore()
	require.NoError(t, err)
	require.NoError(t, s.Insert(mkItem("000-foundation", "main", "900", "added-one", "X")))
	require.NoError(t, s.Close())

	rep := statusOf(t, o)
	assert.True(t, rep.Dirty)
	assert.Equal(t, 1, rep.Added)
	assert.Equal(t, 1, rep.Changed)
	assert.Equal(t, 1, rep.Deleted)
}

func TestOps_StatusReportsCorpusChangedSinceImport(t *testing.T) {
	o := newOps(t)
	recs := []Record{testRecord(uuidN(17), "first", "1")}
	seedCorpus(t, o, recs)
	statusOf(t, o)

	extra := testRecord(uuidN(18), "from-other", "2")
	_, err := WriteBack(o.P.CorpusDir, append(recs, extra), map[string]string{})
	require.NoError(t, err)

	rep := statusOf(t, o)
	assert.True(t, rep.CorpusChangedSinceImport)
	assert.False(t, rep.Dirty, "a change made upstream alone is not a local change")
}

func TestOps_NotesReportMigration(t *testing.T) {
	o := newOps(t)
	var notes []string
	o.Notes = &notes
	writeManifestVersion(t, o.P.CorpusDir, FlatFormatVersion)
	writeRecordAt(t, o.P.CorpusDir, "items/flat.json", testRecord(uuidN(19), "flat", "F"))

	statusOf(t, o)
	require.NotEmpty(t, notes)
	assert.True(t, strings.Contains(strings.Join(notes, "\n"), "migrated from format_version 2"), "notes: %v", notes)
}

func TestOps_WarnsAboutLegacyDataFiles(t *testing.T) {
	o := newOps(t)
	seedCorpus(t, o, []Record{testRecord(uuidN(20), "x", "X")})
	dataRoot := filepath.Dir(o.P.DataDir)
	writeRawAt(t, dataRoot, "items.json", []byte("[]\n"))

	rep := statusOf(t, o)
	require.NotEmpty(t, rep.Warnings)
	assert.Contains(t, strings.Join(rep.Warnings, "\n"), "items.json")
}

func TestOps_BranchesDoNotShareStore(t *testing.T) {
	o1 := newOps(t)
	seedCorpus(t, o1, []Record{testRecord(uuidN(21), "shared", "S")})
	statusOf(t, o1)
	s, err := o1.openExistingStore()
	require.NoError(t, err)
	require.NoError(t, s.Insert(mkItem("000-foundation", "main", "901", "only-main", "M")))
	require.NoError(t, s.Close())

	o2 := newClone(t, o1)
	o2.P.Branch = "feature/other"
	rep := statusOf(t, o2)
	assert.Equal(t, 1, rep.ItemCount, "a work store of another branch must not contain this branch's local item")
}

// listCorpusFiles returns every .json file under corpusDir.
func listCorpusFiles(t *testing.T, corpusDir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(corpusDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".json") && !strings.HasSuffix(path, "manifest.json") {
			out = append(out, path)
		}
		return nil
	})
	require.NoError(t, err)
	return out
}
