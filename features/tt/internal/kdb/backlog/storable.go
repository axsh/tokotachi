package backlog

import (
	"sort"
	"strings"
)

// ConflictParty identifies one side of a conflict.
type ConflictParty struct {
	UUID     string `json:"uuid"`
	Title    string `json:"title"`
	FileName string `json:"file_name"`
}

// FileNameConflict is a group of records with different uuids whose file_name is
// equal ignoring case.
type FileNameConflict struct {
	FileName string          `json:"file_name"` // lower-cased comparison key
	Items    []ConflictParty `json:"items"`
}

// Label names a record in messages: its file_name, else its uuid, else "(unidentified)".
func Label(r Record) string {
	switch {
	case r.FileName != "":
		return r.FileName
	case r.UUID != "":
		return r.UUID
	}
	return "(unidentified)"
}

// FileNameConflicts returns the groups of records whose file_name is equal
// ignoring case although their uuids differ, sorted by the lower-cased name.
// Within a group the records are in input order. Records without a file_name
// are not considered.
func FileNameConflicts(recs []Record) []FileNameConflict {
	groups := map[string][]Record{}
	for _, r := range recs {
		if r.FileName == "" {
			continue
		}
		k := FileNameKey(r.FileName)
		groups[k] = append(groups[k], r)
	}
	names := make([]string, 0, len(groups))
	for k := range groups {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []FileNameConflict
	for _, k := range names {
		g := groups[k]
		uuids := map[string]bool{}
		for _, r := range g {
			uuids[strings.ToLower(r.UUID)] = true
		}
		if len(uuids) < 2 {
			continue
		}
		fc := FileNameConflict{FileName: k}
		for _, r := range g {
			fc.Items = append(fc.Items, ConflictParty{UUID: r.UUID, Title: r.Title, FileName: r.FileName})
		}
		out = append(out, fc)
	}
	return out
}

// CheckStorable returns the first reason why recs cannot be written to the corpus:
// an invalid file_name, an invalid uuid, a uuid used twice, or a file_name used by
// different uuids (ignoring case). WriteBack and the work store import call it
// before they change anything.
func CheckStorable(recs []Record) error {
	for _, r := range recs {
		if err := CheckFileName(r.FileName); err != nil {
			return bizErr("record %s has an invalid file_name: %v", Label(r), err)
		}
		if !ValidUUID(r.UUID) {
			return bizErr("record %s has an invalid uuid '%s'", Label(r), r.UUID)
		}
	}
	seen := map[string]string{}
	for _, r := range recs {
		u := strings.ToLower(r.UUID)
		if prev, dup := seen[u]; dup {
			return bizErr("duplicate uuid %s in %s and %s", u, prev, Label(r))
		}
		seen[u] = Label(r)
	}
	if fnc := FileNameConflicts(recs); len(fnc) > 0 {
		names := make([]string, 0, len(fnc))
		for _, c := range fnc {
			names = append(names, c.FileName)
		}
		return bizErrExtra(map[string]any{"file_name_conflicts": fnc},
			"duplicate file_name (case-insensitive) across different uuids: %s; "+
				"rename one of them with 'tt kdb backlog update --uuid <uuid> --file-name <new name>'",
			strings.Join(names, ", "))
	}
	return nil
}
