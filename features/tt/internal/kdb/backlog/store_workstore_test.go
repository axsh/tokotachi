package backlog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_FreshStoreIsNotImported(t *testing.T) {
	s := openTemp(t)
	ok, err := s.Imported()
	require.NoError(t, err)
	assert.False(t, ok, "a database that was only opened must not count as imported")
}

func TestStore_ImportRecordsSetsBaseAndMeta(t *testing.T) {
	s := openTemp(t)
	recs := []Record{testRecord(uuidN(1), "alpha", "A"), testRecord(uuidN(2), "beta", "B")}

	require.NoError(t, s.ImportRecords(recs, "feature/x", "corpus-hash-1"))

	ok, err := s.Imported()
	require.NoError(t, err)
	assert.True(t, ok)
	n, err := s.Count()
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	base, err := s.BaseHashes()
	require.NoError(t, err)
	assert.Len(t, base, 2)
	for _, r := range recs {
		assert.Equal(t, RecordHash(r), base[r.UUID])
	}

	branch, err := s.Meta("branch")
	require.NoError(t, err)
	assert.Equal(t, "feature/x", branch, "the original branch name is kept, not the folder name")
	hash, err := s.Meta("corpus_hash")
	require.NoError(t, err)
	assert.Equal(t, "corpus-hash-1", hash)
}

func TestStore_ImportRecordsAssignsLocalIDs(t *testing.T) {
	s := openTemp(t)
	recs := []Record{testRecord(uuidN(3), "one", "1"), testRecord(uuidN(4), "two", "2")}
	require.NoError(t, s.ImportRecords(recs, "main", "h"))
	items, err := s.ListAll()
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, "000", items[0].LocalID)
	assert.Equal(t, "001", items[1].LocalID)
}

func TestStore_ImportRecordsRollsBackOnDuplicateUUID(t *testing.T) {
	s := openTemp(t)
	a := testRecord(uuidN(5), "dup-a", "A")
	b := testRecord(uuidN(5), "dup-b", "B")

	require.Error(t, s.ImportRecords([]Record{a, b}, "main", "h"))
	ok, err := s.Imported()
	require.NoError(t, err)
	assert.False(t, ok, "a failed import leaves the store un-imported")
	n, err := s.Count()
	require.NoError(t, err)
	assert.Equal(t, 0, n)
}

func TestStore_SetBaseReplacesTable(t *testing.T) {
	s := openTemp(t)
	require.NoError(t, s.ImportRecords([]Record{testRecord(uuidN(6), "six", "6")}, "main", "h"))

	require.NoError(t, s.SetBase(map[string]string{uuidN(7): "hash-seven"}))
	base, err := s.BaseHashes()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{uuidN(7): "hash-seven"}, base)
}
