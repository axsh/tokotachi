package backlog

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "sub", "backlog.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() })
	return s
}

func TestStore_UUIDAndNextID(t *testing.T) {
	s := openTemp(t)
	id, err := s.NextLocalID("p", "b")
	require.NoError(t, err)
	assert.Equal(t, "000", id)

	a := mkItem("p", "b", "000", "a-file", "a")
	b := mkItem("p", "b", "005", "b-file", "b")
	b.StateDate = nil
	require.NoError(t, s.Insert(a))
	require.NoError(t, s.Insert(b))

	id, err = s.NextLocalID("p", "b")
	require.NoError(t, err)
	assert.Equal(t, "006", id)
	id, err = s.NextLocalID("p", "other")
	require.NoError(t, err)
	assert.Equal(t, "000", id)

	got, ok, err := s.GetByUUID(b.UUID)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, b, got, "null state_date survives SQLite")
	got, ok, err = s.GetByKey("p", "b", "000")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, a, got)
	_, ok, err = s.GetByKey("p", "b", "999")
	require.NoError(t, err)
	assert.False(t, ok)

	// Duplicate key, duplicate uuid and duplicate file_name all fail with UNIQUE.
	assert.ErrorContains(t, s.Insert(mkItem("p", "b", "000", "other-file", "dup key")), "UNIQUE")
	dupUUID := mkItem("p", "b", "010", "dup-uuid-file", "dup uuid")
	dupUUID.UUID = a.UUID
	assert.ErrorContains(t, s.Insert(dupUUID), "UNIQUE")
}

func TestStore_FileNameIsUniqueIgnoringCase(t *testing.T) {
	s := openTemp(t)
	a := mkItem("p", "b", "000", "Abc", "a")
	require.NoError(t, s.Insert(a))

	clash := mkItem("p", "b", "001", "abc", "b")
	assert.ErrorContains(t, s.Insert(clash), "UNIQUE", "a name differing only in case clashes")
	assert.ErrorContains(t, s.Insert(mkItem("q", "other", "000", "ABC", "c")), "UNIQUE", "uniqueness spans phases and branches")

	got, ok, err := s.GetByFileName("aBC")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, a, got, "lookup ignores case")
	_, ok, err = s.GetByFileName("nope")
	require.NoError(t, err)
	assert.False(t, ok)
}

// A database created before file_name existed is migrated on Open.
func TestStore_OpenMigratesLegacyDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	db, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE items (
	  phase TEXT NOT NULL, branch TEXT NOT NULL, local_id TEXT NOT NULL,
	  slug TEXT NOT NULL DEFAULT '', title TEXT NOT NULL DEFAULT '', state TEXT NOT NULL DEFAULT '未確認',
	  state_date TEXT, kind TEXT NOT NULL DEFAULT '', ask_to TEXT NOT NULL DEFAULT '',
	  due TEXT NOT NULL DEFAULT '', origin TEXT NOT NULL DEFAULT '', decision TEXT NOT NULL DEFAULT '',
	  problem TEXT NOT NULL DEFAULT '', current_handling TEXT NOT NULL DEFAULT '',
	  options TEXT NOT NULL DEFAULT '', questions TEXT NOT NULL DEFAULT '',
	  after_decision TEXT NOT NULL DEFAULT '', history TEXT NOT NULL DEFAULT '',
	  created_at TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL DEFAULT '', uuid TEXT NOT NULL,
	  PRIMARY KEY (phase, branch, local_id));
	  CREATE UNIQUE INDEX items_uuid ON items(uuid);
	  INSERT INTO items (phase, branch, local_id, title, uuid) VALUES
	    ('p', 'b', '000', 'one', '550e8400-e29b-41d4-a716-446655440001'),
	    ('p', 'b', '001', 'two', '550e8400-e29b-41d4-a716-446655440002');`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	s, err := Open(path)
	require.NoError(t, err)
	defer s.Close()
	all, err := s.ListAll()
	require.NoError(t, err)
	require.Len(t, all, 2)
	for _, it := range all {
		assert.Equal(t, it.UUID, it.FileName, "the file name of an old row is its uuid")
	}
	clash := mkItem("p", "b", "002", all[0].UUID, "clash")
	assert.ErrorContains(t, s.Insert(clash), "UNIQUE", "the unique index exists after the migration")

	// Opening again changes nothing and does not fail.
	require.NoError(t, s.Close())
	s2, err := Open(path)
	require.NoError(t, err)
	defer s2.Close()
	again, err := s2.ListAll()
	require.NoError(t, err)
	assert.Equal(t, all, again)
}

func TestStore_UpdateReplaceAllAndList(t *testing.T) {
	s := openTemp(t)
	a := mkItem("p", "b", "001", "a-file", "a")
	require.NoError(t, s.Insert(a))
	a.Title = "renamed"
	a.State = "確認中"
	a.FileName = "a-renamed"
	require.NoError(t, s.Update(a))
	got, _, err := s.GetByKey("p", "b", "001")
	require.NoError(t, err)
	assert.Equal(t, a, got, "file_name is updated with the other columns")
	assert.Error(t, s.Update(mkItem("p", "b", "404", "missing-file", "missing")))

	older := mkItem("q", "b", "002", "zz-file", "older")
	older.CreatedAt = "2026-01-01"
	newerB := mkItem("p", "b", "009", "bb-file", "newer b")
	newerA := mkItem("p", "b", "010", "AA-file", "newer a")
	require.NoError(t, s.ReplaceAll([]Item{newerB, newerA, older}))
	all, err := s.ListAll()
	require.NoError(t, err)
	require.Len(t, all, 3)
	assert.Equal(t, "zz-file", all[0].FileName, "oldest created_at first")
	assert.Equal(t, "AA-file", all[1].FileName, "same day: file_name ignoring case")
	assert.Equal(t, "bb-file", all[2].FileName)

	// A failing restore rolls back and keeps the old rows (duplicate key).
	err = s.ReplaceAll([]Item{mkItem("z", "z", "001", "n1", "n1"), mkItem("z", "z", "001", "n2", "n2")})
	require.Error(t, err)
	n, err := s.Count()
	require.NoError(t, err)
	assert.Equal(t, 3, n)

	// A duplicate file_name (ignoring case) also rolls back.
	err = s.ReplaceAll([]Item{mkItem("z", "z", "001", "Same", "n1"), mkItem("z", "z", "002", "same", "n2")})
	require.Error(t, err)
	assert.ErrorContains(t, err, "UNIQUE")
	n, err = s.Count()
	require.NoError(t, err)
	assert.Equal(t, 3, n)
}

func TestStore_ReplaceRecordsAssignsLocalIDs(t *testing.T) {
	s := openTemp(t)
	mk := func(branch, name, created string) Record {
		r := mkRecord("p", branch, name, name)
		r.CreatedAt = created
		return r
	}
	recs := []Record{
		mk("b", "third", "2026-11-03"), mk("b", "first", "2026-11-01"),
		mk("b", "second", "2026-11-02"), mk("other", "solo", "2026-11-09"),
	}
	require.NoError(t, s.ReplaceRecords(recs))
	want := map[string]string{"first": "000", "second": "001", "third": "002", "solo": "000"}
	for _, r := range recs {
		got, ok, err := s.GetByUUID(r.UUID)
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, want[r.FileName], got.LocalID, r.FileName)
		assert.Equal(t, r, got.Record(), "every column except local_id is stored as given")
	}

	require.NoError(t, s.ReplaceRecords(recs))
	for _, r := range recs {
		got, _, err := s.GetByUUID(r.UUID)
		require.NoError(t, err)
		assert.Equal(t, want[r.FileName], got.LocalID, "restoring the same records again keeps the numbers")
	}
	assert.Error(t, s.ReplaceRecords([]Record{mk("b", "x", "2026-01-01"), mk("b", "X", "2026-01-02")}),
		"duplicate file_name is rejected by the database as well")
}

func TestStore_DumpJSONRoundTrip(t *testing.T) {
	s := openTemp(t)
	items := []Item{mkItem("p", "b", "001", "a-file", "a <b> & c"), mkItem("p", "b", "002", "b-file", "日本語")}
	require.NoError(t, s.ReplaceAll(items))
	out := filepath.Join(t.TempDir(), "tmp", "items.json")
	n, err := s.DumpJSON(out)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "local_id", "the table primary key is never dumped")
	back, err := ReadRecords(out)
	require.NoError(t, err)
	assert.Equal(t, SortRecords(RecordsOf(items)), back)
}

func TestSchemaEmbedded(t *testing.T) {
	assert.Contains(t, Schema(), "CREATE TABLE IF NOT EXISTS items")
	assert.Contains(t, Schema(), "items_uuid")
	assert.Contains(t, Schema(), "items_file_name")
	assert.Contains(t, Schema(), "COLLATE NOCASE")
}
