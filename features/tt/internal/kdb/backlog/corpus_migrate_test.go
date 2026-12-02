package backlog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// damagedFormat1 writes what v0.9.4 leaves behind after systematize: a format_version 1
// manifest with no chunks, while the per-record files are still in items/.
func writeDamagedFormat1(t *testing.T, dir string, recs []Record) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "items"), 0o755))
	manifest := "{\n  \"kdb\": \"backlog\",\n  \"format_version\": 1,\n" +
		"  \"content_hash\": \"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855\",\n" +
		"  \"generated_at\": \"2026-12-02T17:46:25Z\",\n  \"chunk_size\": 100,\n  \"chunks\": []\n}\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644))
	for _, r := range recs {
		writeRawAt(t, dir, "items/"+r.FileName+".json", CanonicalRecordBytes(r))
	}
}

func TestMigrate_LegacyChunksToSharded(t *testing.T) {
	dir := t.TempDir()
	recs := []Record{
		testRecord(uuidN(1), "one", "1"), testRecord(uuidN(2), "two", "2"),
		testRecord(uuidN(3), "three", "3"), testRecord(uuidN(4), "four", "4"),
		testRecord(uuidN(5), "five", "5"),
	}
	writeLegacyCorpus(t, dir, recs)

	rep, err := MigrateCorpus(dir)
	require.NoError(t, err)
	require.NotNil(t, rep)
	assert.Equal(t, LegacyFormatVersion, rep.FromFormat)
	assert.Equal(t, 5, rep.Records)
	assert.False(t, fileExists(filepath.Join(dir, "items", "chunk-0000.json")), "legacy chunk must be removed")

	// A legacy record has no file_name; it takes its uuid (R5 of spec 032).
	named := make([]Record, 0, len(recs))
	for _, r := range recs {
		r.FileName = r.UUID
		named = append(named, r)
	}
	got, hash, err := ReadCorpus(dir)
	require.NoError(t, err)
	assert.Len(t, got, 5)
	assert.Equal(t, ContentHashOf(named), hash)
	for _, r := range recs {
		assert.True(t, fileExists(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, r.UUID)))))
	}
	manifest, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	require.NoError(t, err)
	assert.Equal(t, manifestV3, string(manifest))
}

func TestMigrate_DamagedFormat1WithOrphanRecordFiles(t *testing.T) {
	dir := t.TempDir()
	recs := []Record{testRecord(uuidN(6), "orphan-a", "A"), testRecord(uuidN(7), "orphan-b", "B")}
	writeDamagedFormat1(t, dir, recs)

	rep, err := MigrateCorpus(dir)
	require.NoError(t, err)
	require.NotNil(t, rep)
	assert.Equal(t, 2, rep.Records, "the orphan record files are valid and must be recovered")
	assert.False(t, fileExists(filepath.Join(dir, "items", "orphan-a.json")))

	got, _, err := ReadCorpus(dir)
	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestMigrate_FlatFormat2(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FlatFormatVersion)
	recs := []Record{testRecord(uuidN(8), "flat-a", "A"), testRecord(uuidN(9), "flat-b", "B")}
	for _, r := range recs {
		writeRecordAt(t, dir, "items/"+r.FileName+".json", r)
	}

	rep, err := MigrateCorpus(dir)
	require.NoError(t, err)
	require.NotNil(t, rep)
	assert.Equal(t, FlatFormatVersion, rep.FromFormat)
	assert.Equal(t, 2, rep.Records)
	assert.Equal(t, 2, rep.Removed)
	assert.False(t, fileExists(filepath.Join(dir, "items", "flat-a.json")))
	for _, r := range recs {
		assert.True(t, fileExists(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, r.UUID)))))
	}
}

func TestMigrate_IsIdempotent(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FlatFormatVersion)
	writeRecordAt(t, dir, "items/once.json", testRecord(uuidN(10), "once", "O"))

	first, err := MigrateCorpus(dir)
	require.NoError(t, err)
	require.NotNil(t, first)

	second, err := MigrateCorpus(dir)
	require.NoError(t, err)
	assert.Nil(t, second, "a migrated corpus needs no second migration")
}

func TestMigrate_AlreadyShardedDoesNothing(t *testing.T) {
	dir := t.TempDir()
	writeManifestVersion(t, dir, FormatVersion)
	writeRecordAt(t, dir, shardRelOf(t, uuidN(11)), testRecord(uuidN(11), "sharded", "S"))

	rep, err := MigrateCorpus(dir)
	require.NoError(t, err)
	assert.Nil(t, rep)
}

func TestMigrate_NoManifestDoesNothing(t *testing.T) {
	dir := t.TempDir()
	rep, err := MigrateCorpus(dir)
	require.NoError(t, err)
	assert.Nil(t, rep)
	assert.False(t, fileExists(filepath.Join(dir, "items")))
}

func TestMigrate_FailsWithoutWritingOnBadChunk(t *testing.T) {
	dir := t.TempDir()
	recs := []Record{testRecord(uuidN(12), "bad-a", "A")}
	writeLegacyCorpus(t, dir, recs)
	chunk := filepath.Join(dir, "items", "chunk-0000.json")
	require.NoError(t, os.WriteFile(chunk, []byte("[]\n"), 0o644))

	_, err := MigrateCorpus(dir)
	require.Error(t, err)
	assert.True(t, fileExists(chunk), "the legacy chunk must stay when verification fails")
	assert.False(t, fileExists(filepath.Join(dir, filepath.FromSlash(shardRelOf(t, recs[0].UUID)))),
		"nothing is written in the new layout when verification fails")
}
