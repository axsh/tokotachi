package backlog

import (
	"fmt"
	"sort"
	"strings"
)

// Problem is one validation finding reported by distill.
type Problem struct {
	Key     string `json:"key"`
	Problem string `json:"problem"`
}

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

// Collapse folds identical duplicates of the same uuid into one record. Records
// sharing a uuid (ignoring case) but differing in content are all kept and the
// lower-cased uuid is listed in conflicts (first-seen order). Records without a
// uuid are never folded together. The output keeps first-seen order.
func Collapse(recs []Record) (out []Record, collapsed int, conflicts []string) {
	seen := map[string][]Record{}
	var order []string
	for i, r := range recs {
		k := strings.ToLower(r.UUID)
		if r.UUID == "" {
			k = fmt.Sprintf("\x00#%d", i)
		}
		group, ok := seen[k]
		if !ok {
			seen[k] = []Record{r}
			order = append(order, k)
			continue
		}
		dup := false
		for _, g := range group {
			if g.Equal(r) {
				dup = true
				break
			}
		}
		if dup {
			collapsed++
			continue
		}
		seen[k] = append(group, r)
		if !contains(conflicts, k) {
			conflicts = append(conflicts, k)
		}
	}
	for _, k := range order {
		out = append(out, seen[k]...)
	}
	return out, collapsed, conflicts
}

// FileNameConflicts returns the groups of records whose file_name is equal
// ignoring case although their uuids differ, sorted by the lower-cased name.
// Within a group the records are in input order. Records without a file_name
// are not considered (FindProblems reports them).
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

// FindProblems validates records: empty phase or branch, invalid state/kind,
// empty title, empty/invalid/duplicate uuid, and an empty, malformed or
// (ignoring case) duplicated file_name.
func FindProblems(recs []Record) []Problem {
	probs := []Problem{}
	for _, r := range recs {
		k := Label(r)
		if r.Phase == "" || r.Branch == "" {
			probs = append(probs, Problem{k, "empty phase or branch"})
		}
		if !ValidState(r.State) {
			probs = append(probs, Problem{k, "invalid state: " + r.State})
		}
		if r.Kind != "" && !ValidKind(r.Kind) {
			probs = append(probs, Problem{k, "invalid kind: " + r.Kind})
		}
		if strings.TrimSpace(r.Title) == "" {
			probs = append(probs, Problem{k, "empty title"})
		}
		if r.UUID == "" {
			probs = append(probs, Problem{k, "empty uuid"})
		} else if !ValidUUID(r.UUID) {
			probs = append(probs, Problem{k, "invalid uuid format: " + r.UUID})
		}
		if r.FileName == "" {
			probs = append(probs, Problem{k, "empty file_name"})
		} else if err := CheckFileName(r.FileName); err != nil {
			probs = append(probs, Problem{k, "invalid file_name: " + err.Error()})
		}
	}
	byUUID := map[string][]string{}
	for _, r := range recs {
		if r.UUID != "" {
			u := strings.ToLower(r.UUID)
			byUUID[u] = append(byUUID[u], Label(r))
		}
	}
	uuids := make([]string, 0, len(byUUID))
	for u := range byUUID {
		uuids = append(uuids, u)
	}
	sort.Strings(uuids)
	for _, u := range uuids {
		if labels := byUUID[u]; len(labels) > 1 {
			probs = append(probs, Problem{strings.Join(labels, ", "), fmt.Sprintf("duplicate uuid: %s", u)})
		}
	}
	for _, fc := range FileNameConflicts(recs) {
		ids := make([]string, 0, len(fc.Items))
		for _, p := range fc.Items {
			ids = append(ids, p.UUID)
		}
		probs = append(probs, Problem{strings.Join(ids, ", "), fmt.Sprintf("duplicate file_name (case-insensitive): %s", fc.FileName)})
	}
	return probs
}

// CheckStorable returns the first reason why recs cannot be stored as corpus
// files or restored into the database: an invalid file_name, a duplicate uuid, or
// a file_name used by different uuids (ignoring case). Pack and restore call it
// before they change anything.
func CheckStorable(recs []Record) error {
	for _, r := range recs {
		if err := CheckFileName(r.FileName); err != nil {
			return bizErr("record %s has an invalid file_name: %v", Label(r), err)
		}
	}
	_, collapsed, conflicts := Collapse(recs)
	if collapsed > 0 || len(conflicts) > 0 {
		return bizErrExtra(map[string]any{"conflicts": conflicts, "collapsed": collapsed},
			"duplicate uuid in input; run distill first")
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
