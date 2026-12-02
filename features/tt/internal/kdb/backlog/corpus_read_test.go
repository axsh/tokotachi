package backlog

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadCorpus_Format3RoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FormatVersion)
	recs := []Record{testRecord(uuidN(1), "alpha", "A"), testRecord(uuidN(2), "beta", "B")}
	for _, r := range recs {
		writeRecordAt(t, dir, shardRelOf(t, r.UUID), r)
	}

	got, hash, err := ReadCorpus(dir)
	require.NoError(t, err)
	assert.Len(t, got, 2)
	assert.Equal(t, ContentHashOf(recs), hash)
}

func TestReadCorpus_Format3ReadsCRLFCheckout(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FormatVersion)
	r := testRecord(uuidN(4), "crlf-name", "C")
	crlf := bytes.ReplaceAll(CanonicalRecordBytes(r), []byte("\n"), []byte("\r\n"))
	writeRawAt(t, dir, shardRelOf(t, r.UUID), crlf)

	got, _, err := ReadCorpus(dir)
	require.NoError(t, err, "an autocrlf checkout must still read")
	require.Len(t, got, 1)
	assert.Equal(t, r.Title, got[0].Title)
}

func TestReadCorpus_Format3RejectsWrongShard(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FormatVersion)
	r := testRecord(uuidN(5), "wrong-shard", "W")
	writeRecordAt(t, dir, "items/ff/ff/"+r.UUID+".json", r)

	_, _, err := ReadCorpus(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "shard")
}

func TestReadCorpus_Format3RejectsLocalID(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FormatVersion)
	r := testRecord(uuidN(6), "has-local-id", "L")
	raw := bytes.Replace(CanonicalRecordBytes(r), []byte("{\n"), []byte("{\n  \"local_id\": \"000\",\n"), 1)
	writeRawAt(t, dir, shardRelOf(t, r.UUID), raw)

	_, _, err := ReadCorpus(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "local_id")
}

func TestReadCorpus_Format2FlatRecords(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FlatFormatVersion)
	r := testRecord(uuidN(7), "flat-one", "F")
	writeRecordAt(t, dir, "items/flat-one.json", r)

	got, _, err := ReadCorpus(dir)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "flat-one", got[0].FileName)
}

func TestReadCorpus_DuplicateUUIDAcrossFlatFiles(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FlatFormatVersion)
	writeRecordAt(t, dir, "items/one.json", testRecord(uuidN(8), "one", "1"))
	writeRecordAt(t, dir, "items/two.json", testRecord(uuidN(8), "two", "2"))

	_, _, err := ReadCorpus(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate uuid")
}

func TestReadCorpus_FileNameConflictIgnoringCase(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FormatVersion)
	a := testRecord(uuidN(9), "Alpha", "A")
	b := testRecord(uuidN(10), "alpha", "B")
	writeRecordAt(t, dir, shardRelOf(t, a.UUID), a)
	writeRecordAt(t, dir, shardRelOf(t, b.UUID), b)

	_, _, err := ReadCorpus(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate file_name")
}

func TestReadCorpus_UnknownFormatRejected(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, 9)
	_, _, err := ReadCorpus(dir)
	require.Error(t, err)
}

func TestReadCorpus_MissingManifestRejected(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "corpus")
	_, _, err := ReadCorpus(dir)
	require.Error(t, err, "a corpus without manifest.json must never be read as empty")
}
