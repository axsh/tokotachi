package backlog

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormRecord_DefaultsAndTypes(t *testing.T) {
	m := map[string]any{
		"phase": "p", "branch": "b", "local_id": "7", "uuid": "U", "title": "t",
		"state_date": "", "kind": nil, "problem": true, "due": json.Number("3"),
	}
	r, err := NormRecord(m)
	require.NoError(t, err)
	assert.Equal(t, StateUnconfirmed, r.State, "missing state defaults to 未確認")
	assert.Nil(t, r.StateDate, "empty state_date is null")
	assert.Equal(t, "", r.Kind)
	assert.Equal(t, "True", r.Problem, "bool follows Python str()")
	assert.Equal(t, "3", r.Due, "numbers are stringified")
	assert.Equal(t, "U", r.FileName, "file_name defaults to the uuid")

	// local_id is not part of a Record: it never appears when the record is encoded.
	raw, err := json.Marshal(r)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "local_id")
}

func TestNormRecord_StateDatePresentAndEmptyState(t *testing.T) {
	r, err := NormRecord(map[string]any{"state": "", "state_date": "2026-01-02"})
	require.NoError(t, err)
	assert.Equal(t, "", r.State, "explicit empty state is kept (reported by distill)")
	require.NotNil(t, r.StateDate)
	assert.Equal(t, "2026-01-02", *r.StateDate)
}

func TestNormRecord_FileNameKeptWhenPresent(t *testing.T) {
	r, err := NormRecord(map[string]any{"uuid": "U", "file_name": "my-name"})
	require.NoError(t, err)
	assert.Equal(t, "my-name", r.FileName)

	r, err = NormRecord(map[string]any{"uuid": "U", "file_name": ""})
	require.NoError(t, err)
	assert.Equal(t, "U", r.FileName, "an empty file_name falls back to the uuid")

	r, err = NormRecord(map[string]any{"uuid": "U", "file_name": nil})
	require.NoError(t, err)
	assert.Equal(t, "U", r.FileName, "a null file_name falls back to the uuid")

	r, err = NormRecord(map[string]any{"title": "no uuid"})
	require.NoError(t, err)
	assert.Equal(t, "", r.FileName, "without a uuid there is nothing to fall back to")
}

func TestNormRecord_RejectsNested(t *testing.T) {
	_, err := NormRecord(map[string]any{"title": []any{"x"}})
	assert.Error(t, err)
	_, err = NormRecord(map[string]any{"title": map[string]any{"a": 1}})
	assert.Error(t, err)
}

func TestRecordItemConversion(t *testing.T) {
	it := Item{
		Phase: "p", Branch: "b", LocalID: "007", Slug: "s", Title: "t", State: "確認中",
		StateDate: StrPtr("2026-11-18"), Kind: "先送り", AskTo: "a", Due: "d", Origin: "o",
		Decision: "dec", Problem: "pr", CurrentHandling: "ch", Options: "op", Questions: "q",
		AfterDecision: "ad", History: "h", CreatedAt: "2026-11-01", UpdatedAt: "2026-11-02",
		UUID: "u1", FileName: "name-1",
	}
	r := it.Record()
	assert.Equal(t, "name-1", r.FileName)
	assert.Equal(t, "u1", r.UUID)
	back := r.ToItem("007")
	assert.Equal(t, it, back, "ToItem restores every column and sets the given local_id")
	assert.Equal(t, "009", r.ToItem("009").LocalID)

	// null and "" state_date stay different across the round trip.
	it.StateDate = nil
	assert.Nil(t, it.Record().StateDate)
	assert.Nil(t, it.Record().ToItem("001").StateDate)
	it.StateDate = StrPtr("")
	require.NotNil(t, it.Record().StateDate)
	assert.Equal(t, "", *it.Record().ToItem("001").StateDate)

	recs := RecordsOf([]Item{it, it})
	assert.Len(t, recs, 2)
}

func TestAssignLocalIDs(t *testing.T) {
	rec := func(phase, branch, created, uuid string) Record {
		return Record{Phase: phase, Branch: branch, CreatedAt: created, UUID: uuid, FileName: uuid}
	}
	idOf := func(items []Item, uuid string) string {
		for _, it := range items {
			if it.UUID == uuid {
				return it.LocalID
			}
		}
		t.Fatalf("uuid %s not found", uuid)
		return ""
	}

	t.Run("oldest date first then lower uuid", func(t *testing.T) {
		in := []Record{
			rec("p", "b", "2026-11-02", "cccc"),
			rec("p", "b", "2026-11-01", "bbbb"),
			rec("p", "b", "2026-11-01", "aaaa"),
		}
		items := AssignLocalIDs(in)
		require.Len(t, items, 3)
		assert.Equal(t, "000", idOf(items, "aaaa"))
		assert.Equal(t, "001", idOf(items, "bbbb"))
		assert.Equal(t, "002", idOf(items, "cccc"))
	})

	t.Run("each phase and branch restarts at 000", func(t *testing.T) {
		items := AssignLocalIDs([]Record{
			rec("p", "b", "2026-11-01", "aaaa"),
			rec("p", "other", "2026-11-01", "bbbb"),
			rec("q", "b", "2026-11-01", "cccc"),
		})
		assert.Equal(t, "000", idOf(items, "aaaa"))
		assert.Equal(t, "000", idOf(items, "bbbb"))
		assert.Equal(t, "000", idOf(items, "cccc"))
	})

	t.Run("uuid case does not affect the order", func(t *testing.T) {
		items := AssignLocalIDs([]Record{
			rec("p", "b", "2026-11-01", "BBBB"),
			rec("p", "b", "2026-11-01", "aaaa"),
		})
		assert.Equal(t, "000", idOf(items, "aaaa"))
		assert.Equal(t, "001", idOf(items, "BBBB"))
	})

	t.Run("deterministic and independent of input order", func(t *testing.T) {
		in := []Record{
			rec("p", "b", "2026-11-03", "dddd"),
			rec("p", "b", "2026-11-01", "bbbb"),
			rec("p", "b", "2026-11-02", "aaaa"),
			rec("p", "x", "2026-11-02", "eeee"),
		}
		first := AssignLocalIDs(in)
		reversed := []Record{in[3], in[2], in[1], in[0]}
		second := AssignLocalIDs(reversed)
		for _, it := range first {
			assert.Equal(t, it.LocalID, idOf(second, it.UUID), "uuid %s", it.UUID)
		}
		assert.Equal(t, first, AssignLocalIDs(in), "same input, same result")
	})

	t.Run("the 1001st record gets four digits", func(t *testing.T) {
		var in []Record
		for i := 0; i < 1001; i++ {
			in = append(in, rec("p", "b", "2026-11-01", fmt.Sprintf("u%05d", i)))
		}
		items := AssignLocalIDs(in)
		assert.Equal(t, "000", idOf(items, "u00000"))
		assert.Equal(t, "1000", idOf(items, "u01000"))
	})

	t.Run("the table primary key is unique", func(t *testing.T) {
		items := AssignLocalIDs([]Record{
			rec("p", "b", "2026-11-01", "aaaa"), rec("p", "b", "2026-11-01", "bbbb"),
			rec("p", "c", "2026-11-01", "cccc"),
		})
		seen := map[string]bool{}
		for _, it := range items {
			k := KeyOf(it).String()
			assert.False(t, seen[k], "duplicate key %s", k)
			seen[k] = true
		}
	})
}

func TestSortItemsAndRecords_DateOrder(t *testing.T) {
	mk := func(created, fileName, uuid string) Record {
		return Record{CreatedAt: created, FileName: fileName, UUID: uuid}
	}
	in := []Record{
		mk("2026-11-02", "a", "u1"),
		mk("2026-11-01", "Zeta", "u2"),
		mk("2026-11-01", "alpha", "u3"),
		mk("2026-11-01", "ALPHA", "u0"), // same lower-cased name as u3: uuid decides
	}
	got := SortRecords(in)
	var order []string
	for _, r := range got {
		order = append(order, r.UUID)
	}
	assert.Equal(t, []string{"u0", "u3", "u2", "u1"}, order, "created_at, then lower-cased file_name, then uuid")
	assert.Equal(t, "a", in[0].FileName, "the input slice is not modified")

	var items []Item
	for _, r := range in {
		items = append(items, r.ToItem("000"))
	}
	var itemOrder []string
	for _, it := range SortItems(items) {
		itemOrder = append(itemOrder, it.UUID)
	}
	assert.Equal(t, order, itemOrder, "items sort like records")
}

func TestValidators(t *testing.T) {
	assert.True(t, ValidUUID("550e8400-e29b-41d4-a716-446655440000"))
	assert.True(t, ValidUUID(NewUUID()))
	assert.False(t, ValidUUID("550e8400-e29b-61d4-a716-446655440000"), "version 6 is rejected")
	assert.False(t, ValidUUID("not-a-uuid"))
	for _, s := range States {
		assert.True(t, ValidState(s))
	}
	assert.False(t, ValidState("done"))
	for _, k := range Kinds {
		assert.True(t, ValidKind(k))
	}
	assert.Equal(t, []string{"未確認", "確認中", "決着", "取り下げ"}, States)
	assert.Equal(t, []string{"仮の決定", "確認事項", "先送り"}, Kinds)

	assert.NoError(t, CheckLocalID("001"))
	assert.NoError(t, CheckLocalID("1234"))
	assert.Error(t, CheckLocalID("1"))
	assert.NoError(t, CheckName("phase", "000-foundation"))
	assert.Error(t, CheckName("phase", "bad name"))
	assert.NoError(t, CheckDate("2026-11-18"))
	assert.Error(t, CheckDate("2026-1-18"))

	err := CheckState("nope")
	require.Error(t, err)
	assert.Equal(t, 2, CodeOf(err))
	assert.True(t, strings.Contains(err.Error(), "invalid state"))
}

func TestRecordEqual_NullVersusEmptyStateDate(t *testing.T) {
	a := Record{Phase: "p", StateDate: nil}
	b := Record{Phase: "p", StateDate: StrPtr("")}
	assert.False(t, a.Equal(b))
	assert.True(t, a.Equal(Record{Phase: "p"}))
	assert.False(t, a.Equal(Record{Phase: "p", FileName: "x"}), "file_name takes part in equality")
}

func TestItemEqual_IncludesFileName(t *testing.T) {
	a := Item{Phase: "p", FileName: "a"}
	assert.True(t, a.Equal(Item{Phase: "p", FileName: "a"}))
	assert.False(t, a.Equal(Item{Phase: "p", FileName: "b"}))
	assert.False(t, a.Equal(Item{Phase: "p", FileName: "a", StateDate: StrPtr("")}))
}

func TestColumnsAndRecordColumns(t *testing.T) {
	assert.Equal(t, "file_name", Columns[len(Columns)-1], "file_name is the last DB column")
	assert.Contains(t, Columns, "local_id")
	assert.NotContains(t, RecordColumns, "local_id", "the table primary key is never stored")
	assert.Contains(t, RecordColumns, "file_name")
	assert.Equal(t, len(Columns)-1, len(RecordColumns))
}
