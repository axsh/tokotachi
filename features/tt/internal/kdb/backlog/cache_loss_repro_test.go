package backlog

// Reproduction tests for specification 033 (backlog cache loss), rewritten for
// specification 034 and plan 035.
//
// REPRO-PIN: the tests in this file pin the behavior that the work store and the
// corpus must have when the local SQLite work store is missing, or the corpus is
// damaged. Before 035 the same situations emptied the corpus; these tests keep the
// fixed behavior: a missing work store is imported from the corpus, a write-back
// refuses to run without an imported work store, and the corpus keeps its records.

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)


// reproRecords returns two valid records for a corpus (distinct uuid and file_name).
func reproRecords() []Record {
	return []Record{
		mkRecord("000-foundation", "main", "first-item", "first item"),
		mkRecord("000-foundation", "main", "second-item", "second item"),
	}
}

func requireNoFile(t *testing.T, path string) {
	t.Helper()
	_, err := os.Stat(path)
	require.True(t, os.IsNotExist(err), "%s must not exist", path)
}

func requireFile(t *testing.T, path string) {
	t.Helper()
	_, err := os.Stat(path)
	require.NoError(t, err, "%s must exist", path)
}

// reproLostStore returns an Ops whose corpus holds recs while the work store does not
// exist (a fresh git worktree, or a store that was deleted).
func reproLostStore(t *testing.T, recs []Record) Ops {
	t.Helper()
	o := newOps(t)
	seedCorpus(t, o, recs)
	requireNoFile(t, o.P.DBPath)
	return o
}

func TestCacheLossRepro_ReadOpsImportFromCorpus(t *testing.T) {
	// Fixed (R4): a missing work store is filled from the corpus and never read as empty.
	t.Run("list", func(t *testing.T) {
		o := reproLostStore(t, reproRecords())
		res, err := o.List(flagsOf(t, ListFlags))
		require.NoError(t, err)
		assert.Equal(t, 2, res["total"])
		requireFile(t, o.P.DBPath)
	})
	t.Run("get", func(t *testing.T) {
		recs := reproRecords()
		o := reproLostStore(t, recs)
		res, err := o.Get(flagsOf(t, GetFlags, "--uuid", recs[0].UUID))
		require.NoError(t, err)
		assert.Equal(t, recs[0].Title, res["item"].(Item).Title)
	})
	t.Run("status", func(t *testing.T) {
		o := reproLostStore(t, reproRecords())
		rep := statusOf(t, o)
		assert.Equal(t, 2, rep.ItemCount)
		assert.False(t, rep.Dirty, "reasons: %v", rep.Reasons)
		requireFile(t, o.P.DBPath)
	})
}

func TestCacheLossRepro_PackRefusesWithoutWorkStore(t *testing.T) {
	// Fixed (R5): the write-back refuses a missing work store, so no corpus file goes away.
	o := reproLostStore(t, reproRecords())
	before := listCorpusFiles(t, o.P.CorpusDir)
	require.Len(t, before, 2)

	_, err := o.Pack()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "work store not found")
	requireNoFile(t, o.P.DBPath)
	assert.Equal(t, before, listCorpusFiles(t, o.P.CorpusDir))
}

func TestCacheLossRepro_SyncOrderKeepsCorpus(t *testing.T) {
	// Fixed (R5, verification 4): systematize runs status (which imports) and then pack.
	// The corpus keeps both records and pack reports nothing removed.
	o := reproLostStore(t, reproRecords())
	statusOf(t, o)

	out, err := o.Pack()
	require.NoError(t, err)
	res := out["data"].(WriteBackResult)
	assert.Equal(t, 0, res.Removed)
	assert.Equal(t, 0, res.Written, "an unchanged store writes nothing")
	assert.Len(t, listCorpusFiles(t, o.P.CorpusDir), 2)
}

func TestCacheLossRepro_UnimportedStoreCannotPack(t *testing.T) {
	// Fixed (R5): a store that exists but was never imported has no base; pack refuses it.
	o := reproLostStore(t, reproRecords())
	s, err := Open(o.P.DBPath)
	require.NoError(t, err)
	require.NoError(t, s.Close())

	_, err = o.Pack()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not imported")
	assert.Len(t, listCorpusFiles(t, o.P.CorpusDir), 2)
}

func TestCacheLossRepro_CorruptCorpusLeavesNoStore(t *testing.T) {
	// Fixed (R4): an import that fails leaves no work store behind, so the next run
	// tries the import again instead of reusing an empty database.
	o := newOps(t)
	writeManifestVersion(t, o.P.CorpusDir, FormatVersion)
	writeRawAt(t, o.P.CorpusDir, shardRelOf(t, uuidN(1)), []byte("not json"))

	_, err := o.Status()
	require.Error(t, err)
	requireNoFile(t, o.P.DBPath)
}

func TestCacheLossRepro_DamagedFormat1IsRecovered(t *testing.T) {
	// Verification 16: v0.9.4 left a format_version 1 manifest with no chunks, next to the
	// record files. The first run migrates the corpus, and every record is recovered.
	o := newOps(t)
	var notes []string
	o.Notes = &notes
	recs := reproRecords()
	writeDamagedFormat1(t, o.P.CorpusDir, recs)

	rep := statusOf(t, o)
	assert.Equal(t, 2, rep.ItemCount, "the orphan record files are read, not lost")
	assert.False(t, rep.Dirty, "reasons: %v", rep.Reasons)
	assert.Contains(t, strings.Join(notes, "\n"), "migrated from format_version 1 to 3")
	for _, r := range recs {
		requireFile(t, filepath.Join(o.P.CorpusDir, filepath.FromSlash(shardRelOf(t, r.UUID))))
	}
	assert.Empty(t, listCorpusFilesAtTop(t, o.P.CorpusDir))
}

func TestCacheLossRepro_CorruptDatabaseFails(t *testing.T) {
	// REPRO-PIN: a file that is not a SQLite database is a failure, and it is left untouched.
	o := newOps(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(o.P.DBPath), 0o755))
	garbage := bytes.Repeat([]byte("x"), 1024)
	require.NoError(t, os.WriteFile(o.P.DBPath, garbage, 0o644))

	s, err := Open(o.P.DBPath)
	require.Error(t, err)
	if s != nil {
		s.Close()
	}
	assert.Contains(t, err.Error(), "failed to migrate the database")
	after, readErr := os.ReadFile(o.P.DBPath)
	require.NoError(t, readErr)
	assert.Equal(t, garbage, after)
}

func TestCacheLossRepro_LockedDatabaseFails(t *testing.T) {
	// REPRO-PIN: a database locked by another connection fails after the 5 s busy_timeout.
	// The wait is the product's busy_timeout; the test does not extend it (testing-rules case B).
	o := newOps(t)
	s, err := Open(o.P.DBPath)
	require.NoError(t, err)
	require.NoError(t, s.Close())

	ctx := context.Background()
	locker, err := sql.Open("sqlite", o.P.DBPath)
	require.NoError(t, err)
	defer locker.Close()
	conn, err := locker.Conn(ctx)
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.ExecContext(ctx, "BEGIN EXCLUSIVE")
	require.NoError(t, err)
	defer func() { _, _ = conn.ExecContext(ctx, "ROLLBACK") }()

	start := time.Now()
	locked, err := Open(o.P.DBPath)
	elapsed := time.Since(start)
	require.Error(t, err)
	if locked != nil {
		locked.Close()
	}
	assert.Contains(t, strings.ToLower(err.Error()), "locked")
	t.Logf("Open on a locked database failed after %s: %v", elapsed.Round(time.Millisecond), err)
}
