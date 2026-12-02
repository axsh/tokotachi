package backlog

// Reproduction tests for specification 033 (backlog cache loss).
//
// REPRO-PIN: every test in this file pins the CURRENT behavior of the backlog when the
// local SQLite cache, data/items.json or the tmp dump are missing. They are not a
// statement of the desired behavior. When the behavior is fixed, flip the expectations.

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

const reproMissingUUID = "00000000-0000-4000-8000-000000000000"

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
	require.True(t, os.IsNotExist(err), "%s must not exist yet", path)
}

func requireFile(t *testing.T, path string) {
	t.Helper()
	_, err := os.Stat(path)
	require.NoError(t, err, "%s must exist", path)
}

// reproLostCache returns an Ops whose corpus holds reproRecords() while the cache,
// data/items.json and the tmp dump do not exist (a fresh git worktree).
func reproLostCache(t *testing.T) Ops {
	t.Helper()
	o := newOps(t)
	_, err := Pack(reproRecords(), o.P.CorpusDir)
	require.NoError(t, err)
	requireNoFile(t, o.P.DBPath)
	requireNoFile(t, o.P.DataJSON)
	requireNoFile(t, o.P.TmpJSON)
	return o
}

func TestCacheLossRepro_OpenCreatesMissingDatabase(t *testing.T) {
	// REPRO-PIN: Open does not fail for a missing file; it creates an empty cache.
	o := newOps(t)
	requireNoFile(t, o.P.DBPath)

	s, err := Open(o.P.DBPath)
	require.NoError(t, err)
	defer s.Close()

	requireFile(t, o.P.DBPath)
	n, err := s.Count()
	require.NoError(t, err)
	assert.Equal(t, 0, n)
	t.Logf("Open on a missing path succeeded silently and created %s with %d rows", o.P.DBPath, n)
}

func TestCacheLossRepro_ReadOpsCreateMissingDatabase(t *testing.T) {
	// REPRO-PIN: read-only operations also create the cache as a side effect.
	t.Run("list", func(t *testing.T) {
		o := newOps(t)
		requireNoFile(t, o.P.DBPath)
		res, err := o.List(flagsOf(t, ListFlags))
		require.NoError(t, err)
		assert.Equal(t, 0, res["total"])
		requireFile(t, o.P.DBPath)
		t.Logf("list on a missing cache: total=%v and the database file was created", res["total"])
	})
	t.Run("get", func(t *testing.T) {
		o := newOps(t)
		requireNoFile(t, o.P.DBPath)
		_, err := o.Get(flagsOf(t, GetFlags, "--uuid", reproMissingUUID))
		require.Error(t, err)
		assert.Equal(t, 1, CodeOf(err))
		assert.Contains(t, err.Error(), "item not found")
		assert.NotContains(t, strings.ToLower(err.Error()), "cache")
		requireFile(t, o.P.DBPath)
		t.Logf("get on a missing cache: %v (exit code %d); the database file was created", err, CodeOf(err))
	})
	t.Run("status", func(t *testing.T) {
		o := newOps(t)
		requireNoFile(t, o.P.DBPath)
		rep, err := o.StatusReport()
		require.NoError(t, err)
		assert.Equal(t, 0, rep.ItemCount)
		assert.Contains(t, rep.Reasons, "corpus manifest missing")
		requireFile(t, o.P.DBPath)
		t.Logf("status on a missing cache: item_count=%d reasons=%v", rep.ItemCount, rep.Reasons)
	})
}

func TestCacheLossRepro_ReadRecordsTreatsMissingAsEmpty(t *testing.T) {
	// REPRO-PIN: a missing array file is read as zero records, not as an error.
	recs, err := ReadRecords(filepath.Join(t.TempDir(), "nope.json"))
	require.NoError(t, err)
	assert.Empty(t, recs)
	t.Logf("ReadRecords on a missing file returned %d records and no error", len(recs))
}

func TestCacheLossRepro_MergeWithoutDataWritesEmptyData(t *testing.T) {
	// REPRO-PIN: merge treats a missing data/items.json as empty and writes "[]".
	o := newOps(t)
	_, err := o.Dump()
	require.NoError(t, err)
	requireNoFile(t, o.P.DataJSON)

	res, err := o.Merge("")
	require.NoError(t, err)
	assert.Equal(t, true, res["data"].(map[string]any)["restored"])

	raw, err := os.ReadFile(o.P.DataJSON)
	require.NoError(t, err)
	assert.Equal(t, "[]", strings.TrimSpace(string(raw)))
	t.Logf("merge without data/items.json succeeded and wrote %q", strings.TrimSpace(string(raw)))
}

func TestCacheLossRepro_RestoreWithoutDataFails(t *testing.T) {
	// REPRO-PIN: restore (unlike merge) fails when data/items.json is missing.
	o := newOps(t)
	_, err := o.Restore()
	require.Error(t, err)
	assert.Equal(t, 1, CodeOf(err))
	assert.Contains(t, err.Error(), "data/items.json not found")
	requireNoFile(t, o.P.DBPath)
	t.Logf("restore without data/items.json failed with exit code %d: %v", CodeOf(err), err)
}

func TestCacheLossRepro_PackAcceptsEmptyAndRemovesCorpusFiles(t *testing.T) {
	// REPRO-PIN: Pack accepts zero records and removes every corpus file that is not in the input.
	o := newOps(t)
	itemsDir := filepath.Join(o.P.CorpusDir, "items")
	_, err := Pack(reproRecords(), o.P.CorpusDir)
	require.NoError(t, err)
	require.Len(t, listJSON(t, itemsDir), 2)

	res, err := Pack([]Record{}, o.P.CorpusDir)
	require.NoError(t, err)
	assert.Equal(t, 2, res.Removed)
	assert.Equal(t, 0, res.ItemCount)
	assert.Empty(t, listJSON(t, itemsDir))
	t.Logf("Pack with zero records removed %d corpus files without an error", res.Removed)

	// Ops.Pack only checks that data/items.json exists; its content may be empty.
	_, err = Pack(reproRecords(), o.P.CorpusDir)
	require.NoError(t, err)
	require.NoError(t, WriteRecords(o.P.DataJSON, []Record{}))
	out, err := o.Pack()
	require.NoError(t, err)
	assert.Equal(t, 2, out["data"].(PackResult).Removed)
	assert.Empty(t, listJSON(t, itemsDir))
	t.Logf("Ops.Pack with an empty data/items.json removed %d corpus files", out["data"].(PackResult).Removed)

	// A missing data/items.json is the only input that Ops.Pack refuses.
	require.NoError(t, os.Remove(o.P.DataJSON))
	_, err = o.Pack()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "data/items.json not found")
}

func TestCacheLossRepro_PipelineOnLostCacheEmptiesCorpus(t *testing.T) {
	// REPRO-PIN: status, distill, dump, merge and pack, as systematize runs them, empty the corpus
	// when the cache and data/items.json are missing.
	o := reproLostCache(t)
	itemsDir := filepath.Join(o.P.CorpusDir, "items")
	require.Len(t, listJSON(t, itemsDir), 2)

	rep, err := o.StatusReport()
	require.NoError(t, err)
	assert.True(t, rep.Dirty)
	assert.Equal(t, 0, rep.ItemCount)
	assert.Contains(t, rep.Reasons, "db content differs from corpus")

	_, err = o.Distill()
	require.NoError(t, err)
	_, err = o.Dump()
	require.NoError(t, err)
	_, err = o.MergeResult("")
	require.NoError(t, err)
	out, err := o.Pack()
	require.NoError(t, err)

	removed := out["data"].(PackResult).Removed
	assert.Equal(t, 2, removed)
	assert.Empty(t, listJSON(t, itemsDir))
	recs, _, err := ReadCorpus(o.P.CorpusDir)
	require.NoError(t, err)
	assert.Empty(t, recs)
	t.Logf("pipeline on a lost cache: status dirty=%v item_count=%d; pack removed %d of 2 corpus files; corpus now holds %d records",
		rep.Dirty, rep.ItemCount, removed, len(recs))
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
	t.Logf("Open on a corrupt database failed: %v", err)
}

func TestCacheLossRepro_UnpackRestoreRecovers(t *testing.T) {
	// REPRO-PIN (control): unpack followed by restore rebuilds the cache from the corpus without losing anything.
	o := reproLostCache(t)
	itemsDir := filepath.Join(o.P.CorpusDir, "items")

	_, err := o.Unpack()
	require.NoError(t, err)
	res, err := o.Restore()
	require.NoError(t, err)
	assert.Equal(t, 2, res["data"].(map[string]any)["restored"])

	rep, err := o.StatusReport()
	require.NoError(t, err)
	assert.False(t, rep.Dirty, "reasons: %v", rep.Reasons)
	assert.Equal(t, 2, rep.ItemCount)
	assert.Len(t, listJSON(t, itemsDir), 2)
	t.Logf("unpack and restore on a lost cache: dirty=%v item_count=%d corpus files=%d", rep.Dirty, rep.ItemCount, len(listJSON(t, itemsDir)))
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
