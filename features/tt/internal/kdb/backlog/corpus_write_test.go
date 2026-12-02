package backlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// baseOf returns the base table that a work store holding recs would have after an import.
func baseOf(recs []Record) map[string]string {
	base := make(map[string]string, len(recs))
	for _, r := range recs {
		base[r.UUID] = RecordHash(r)
	}
	return base
}

func TestWriteBack_NewRecordsGoToShardFiles(t *testing.T) {
	dir := t.TempDir()
	recs := []Record{testRecord(uuidN(1), "alpha", "A"), testRecord(uuidN(2), "beta", "B")}

	res, err := WriteBack(dir, recs, map[string]string{})
	require.NoError(t, err)
	assert.Equal(t, 2, res.Written)
	assert.Equal(t, 0, res.Removed)
	assert.Equal(t, 2, res.ItemCount)
	for _, r := range recs {
		assert.True(t, fileExists(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, r.UUID)))))
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	require.NoError(t, err)
	assert.Equal(t, manifestV3, string(manifest))
	assert.Equal(t, ContentHashOf(recs), res.ContentHash)
}

func TestWriteBack_UnchangedRecordIsNotTouched(t *testing.T) {
	dir := t.TempDir()
	r := testRecord(uuidN(3), "same", "S")
	writeRecordAt(t, dir, shardRelOf(t, r.UUID), r)
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, filepath.FromSlash(shardRelOf(t, r.UUID)))
	require.NoError(t, os.Chtimes(path, old, old))

	res, err := WriteBack(dir, []Record{r}, baseOf([]Record{r}))
	require.NoError(t, err)
	assert.Equal(t, 0, res.Written, "a record whose content equals its base is not written")
	st, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, st.ModTime().Equal(old), "the file's modification time must not change")
}

func TestWriteBack_ChangedRecordIsRewritten(t *testing.T) {
	dir := t.TempDir()
	before := testRecord(uuidN(4), "name", "old title")
	writeRecordAt(t, dir, shardRelOf(t, before.UUID), before)
	after := before
	after.Title = "new title"

	res, err := WriteBack(dir, []Record{after}, baseOf([]Record{before}))
	require.NoError(t, err)
	assert.Equal(t, 1, res.Written)
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, before.UUID))))
	require.NoError(t, err)
	assert.Contains(t, string(raw), "new title")
}

func TestWriteBack_DoesNotOverwriteUpstreamChangeOfUnchangedRecord(t *testing.T) {
	dir := t.TempDir()
	local := testRecord(uuidN(5), "shared", "local copy")
	upstream := local
	upstream.Title = "changed on main"
	writeRecordAt(t, dir, shardRelOf(t, local.UUID), upstream)

	res, err := WriteBack(dir, []Record{local}, baseOf([]Record{local}))
	require.NoError(t, err)
	assert.Equal(t, 0, res.Written)
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, local.UUID))))
	require.NoError(t, err)
	assert.Contains(t, string(raw), "changed on main", "another branch's change must survive a write-back")
}

func TestWriteBack_RemovesOnlyBaseRecords(t *testing.T) {
	dir := t.TempDir()
	mine := testRecord(uuidN(6), "mine", "M")
	deleted := testRecord(uuidN(7), "deleted", "D")
	other := testRecord(uuidN(8), "other-branch", "O")
	for _, r := range []Record{mine, deleted, other} {
		writeRecordAt(t, dir, shardRelOf(t, r.UUID), r)
	}

	res, err := WriteBack(dir, []Record{mine}, baseOf([]Record{mine, deleted}))
	require.NoError(t, err)
	assert.Equal(t, 1, res.Removed, "only the base record that left the work store is removed")
	assert.False(t, fileExists(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, deleted.UUID)))))
	assert.True(t, fileExists(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, other.UUID)))),
		"a record added by another branch (not in base) must stay")
}

func TestWriteBack_RejectsInvalidInputBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	a := testRecord(uuidN(9), "dup-a", "A")
	b := testRecord(uuidN(9), "dup-b", "B")

	_, err := WriteBack(dir, []Record{a, b}, map[string]string{})
	require.Error(t, err)
	assert.False(t, fileExists(filepath.Join(dir, "manifest.json")), "nothing is written for invalid input")
	assert.False(t, fileExists(filepath.Join(dir, "items")))
}

func TestWriteBack_FilesHaveNoLocalID(t *testing.T) {
	dir := t.TempDir()
	recs := []Record{testRecord(uuidN(10), "no-local", "N")}
	_, err := WriteBack(dir, recs, map[string]string{})
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, recs[0].UUID))))
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(raw), "local_id"))
}

func TestWriteBack_ReadBackMatchesContentHash(t *testing.T) {
	dir := t.TempDir()
	recs := []Record{testRecord(uuidN(11), "x-one", "1"), testRecord(uuidN(12), "x-two", "2")}
	_, err := WriteBack(dir, recs, map[string]string{})
	require.NoError(t, err)

	got, hash, err := ReadCorpus(dir)
	require.NoError(t, err)
	assert.Len(t, got, 2)
	assert.Equal(t, ContentHashOf(recs), hash)
}
