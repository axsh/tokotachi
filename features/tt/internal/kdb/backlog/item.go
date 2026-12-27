// Package backlog implements the builtin backlog knowledge DB: the shared corpus
// (one file per record, sharded by uuid), a per-branch SQLite work store that is
// imported from the corpus and written back to it, and the CRUD operations behind
// `tt kdb backlog <op>`.
//
// Three identifiers exist for one backlog record:
//   - the table primary key (phase, branch, local_id) is a position inside one
//     local database only; it is never written to corpus files, and the import
//     assigns it again;
//   - uuid is the identity of a record: its corpus file is items/<aa>/<bb>/<uuid>.json;
//   - file_name is the human-readable name of the record, unique ignoring case.
package backlog

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Columns is the column order of the items table (DB view). file_name is last so
// that "ALTER TABLE ... ADD COLUMN" on an old database keeps the same order.
var Columns = []string{
	"phase", "branch", "local_id", "slug", "title", "state", "state_date", "kind",
	"ask_to", "due", "origin", "decision", "problem", "current_handling", "options",
	"questions", "after_decision", "history", "created_at", "updated_at", "uuid", "file_name",
}

// RecordColumns is the key order of every corpus record file. It has no local_id:
// the table primary key is never saved.
var RecordColumns = []string{
	"phase", "branch", "file_name", "slug", "title", "state", "state_date", "kind",
	"ask_to", "due", "origin", "decision", "problem", "current_handling", "options",
	"questions", "after_decision", "history", "created_at", "updated_at", "uuid",
}

// States are the allowed item states (data contract string literals).
var States = []string{"未確認", "確認中", "決着", "取り下げ"}

// Kinds are the allowed item kinds (data contract string literals).
var Kinds = []string{"仮の決定", "確認事項", "先送り"}

// SortKeys are the keys accepted by list --sort.
var SortKeys = []string{"local_id", "updated_at", "created_at", "state", "title", "file_name"}

const (
	// StateUnconfirmed is the default state of a new item.
	StateUnconfirmed = "未確認"
	// StateSettled marks a settled item.
	StateSettled = "決着"
	// StateWithdrawn marks a withdrawn item.
	StateWithdrawn = "取り下げ"
)

var (
	uuidRE    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
	nameRE    = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	localIDRE = regexp.MustCompile(`^[0-9]{3,}$`)
	dateRE    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// Item is one backlog row as the database sees it. Field order equals Columns
// (the JSON order of the CLI output).
type Item struct {
	Phase           string  `json:"phase"`
	Branch          string  `json:"branch"`
	LocalID         string  `json:"local_id"`
	Slug            string  `json:"slug"`
	Title           string  `json:"title"`
	State           string  `json:"state"`
	StateDate       *string `json:"state_date"` // nil (JSON null) differs from ""
	Kind            string  `json:"kind"`
	AskTo           string  `json:"ask_to"`
	Due             string  `json:"due"`
	Origin          string  `json:"origin"`
	Decision        string  `json:"decision"`
	Problem         string  `json:"problem"`
	CurrentHandling string  `json:"current_handling"`
	Options         string  `json:"options"`
	Questions       string  `json:"questions"`
	AfterDecision   string  `json:"after_decision"`
	History         string  `json:"history"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
	UUID            string  `json:"uuid"`
	FileName        string  `json:"file_name"`
}

// Record is one backlog record as stored in the corpus file and as compared with the
// base of a work store. Its identity is the UUID. It has no local_id: the table
// primary key is never saved.
type Record struct {
	Phase           string  `json:"phase"`
	Branch          string  `json:"branch"`
	FileName        string  `json:"file_name"`
	Slug            string  `json:"slug"`
	Title           string  `json:"title"`
	State           string  `json:"state"`
	StateDate       *string `json:"state_date"` // nil (JSON null) differs from ""
	Kind            string  `json:"kind"`
	AskTo           string  `json:"ask_to"`
	Due             string  `json:"due"`
	Origin          string  `json:"origin"`
	Decision        string  `json:"decision"`
	Problem         string  `json:"problem"`
	CurrentHandling string  `json:"current_handling"`
	Options         string  `json:"options"`
	Questions       string  `json:"questions"`
	AfterDecision   string  `json:"after_decision"`
	History         string  `json:"history"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
	UUID            string  `json:"uuid"`
}

// Key is the table primary key of an item (a position in one local database).
type Key struct{ Phase, Branch, LocalID string }

// String renders the key as phase/branch/local_id.
func (k Key) String() string { return k.Phase + "/" + k.Branch + "/" + k.LocalID }

// KeyOf returns the table primary key of an item.
func KeyOf(it Item) Key { return Key{it.Phase, it.Branch, it.LocalID} }

// StrPtr returns a pointer to s.
func StrPtr(s string) *string { return &s }

// Record returns the storable view of the item (without local_id).
func (it Item) Record() Record {
	return Record{
		Phase: it.Phase, Branch: it.Branch, FileName: it.FileName, Slug: it.Slug, Title: it.Title,
		State: it.State, StateDate: it.StateDate, Kind: it.Kind, AskTo: it.AskTo, Due: it.Due,
		Origin: it.Origin, Decision: it.Decision, Problem: it.Problem, CurrentHandling: it.CurrentHandling,
		Options: it.Options, Questions: it.Questions, AfterDecision: it.AfterDecision, History: it.History,
		CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt, UUID: it.UUID,
	}
}

// ToItem returns the database view of the record with the given table position.
func (r Record) ToItem(localID string) Item {
	return Item{
		Phase: r.Phase, Branch: r.Branch, LocalID: localID, Slug: r.Slug, Title: r.Title,
		State: r.State, StateDate: r.StateDate, Kind: r.Kind, AskTo: r.AskTo, Due: r.Due,
		Origin: r.Origin, Decision: r.Decision, Problem: r.Problem, CurrentHandling: r.CurrentHandling,
		Options: r.Options, Questions: r.Questions, AfterDecision: r.AfterDecision, History: r.History,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, UUID: r.UUID, FileName: r.FileName,
	}
}

// RecordsOf returns the storable view of every item.
func RecordsOf(items []Item) []Record {
	out := make([]Record, 0, len(items))
	for _, it := range items {
		out = append(out, it.Record())
	}
	return out
}

// Equal reports whether two records hold identical column values.
func (r Record) Equal(o Record) bool {
	if !sameStateDate(r.StateDate, o.StateDate) {
		return false
	}
	a, b := r, o
	a.StateDate, b.StateDate = nil, nil
	return a == b
}

// Equal reports whether two items hold identical column values.
func (it Item) Equal(o Item) bool {
	if !sameStateDate(it.StateDate, o.StateDate) {
		return false
	}
	a, b := it, o
	a.StateDate, b.StateDate = nil, nil
	return a == b
}

// sameStateDate compares state_date values; nil (null) differs from "".
func sameStateDate(a, b *string) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	return a == nil || *a == *b
}

// NormRecord builds a Record from a decoded JSON object. "local_id" and unknown
// keys are ignored. Missing or null columns become "" (state defaults to 未確認,
// state_date to nil); scalar values are stringified; nested arrays/objects are
// rejected. file_name defaults to the uuid when it is missing, null or empty.
func NormRecord(m map[string]any) (Record, error) {
	vals := make(map[string]string, len(RecordColumns))
	var stateDate *string
	for _, col := range RecordColumns {
		raw, present := m[col]
		if raw != nil {
			if _, bad := raw.([]any); bad {
				return Record{}, fmt.Errorf("column %q must be a scalar value", col)
			}
			if _, bad := raw.(map[string]any); bad {
				return Record{}, fmt.Errorf("column %q must be a scalar value", col)
			}
		}
		s := scalarString(raw)
		switch col {
		case "state_date":
			if raw != nil && s != "" {
				v := s
				stateDate = &v
			}
		case "state":
			if !present || raw == nil {
				s = StateUnconfirmed
			}
		}
		vals[col] = s
	}
	if vals["file_name"] == "" {
		vals["file_name"] = vals["uuid"]
	}
	return Record{
		Phase: vals["phase"], Branch: vals["branch"], FileName: vals["file_name"],
		Slug: vals["slug"], Title: vals["title"], State: vals["state"], StateDate: stateDate,
		Kind: vals["kind"], AskTo: vals["ask_to"], Due: vals["due"], Origin: vals["origin"],
		Decision: vals["decision"], Problem: vals["problem"], CurrentHandling: vals["current_handling"],
		Options: vals["options"], Questions: vals["questions"], AfterDecision: vals["after_decision"],
		History: vals["history"], CreatedAt: vals["created_at"], UpdatedAt: vals["updated_at"],
		UUID: vals["uuid"],
	}, nil
}

// scalarString mimics Python str() for decoded JSON scalars.
func scalarString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		if x {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprint(x)
	}
}

// orderKey is the sort key of a record: created_at, lower-cased file_name, lower-cased uuid.
type orderKey struct{ created, name, uuid string }

func orderKeyOf(createdAt, fileName, uuid string) orderKey {
	return orderKey{createdAt, strings.ToLower(fileName), strings.ToLower(uuid)}
}

func (a orderKey) less(b orderKey) bool {
	if a.created != b.created {
		return a.created < b.created
	}
	if a.name != b.name {
		return a.name < b.name
	}
	return a.uuid < b.uuid
}

// SortRecords returns a copy of recs ordered by created_at, then lower-cased
// file_name, then lower-cased uuid (the display and storage order).
func SortRecords(recs []Record) []Record {
	out := make([]Record, len(recs))
	copy(out, recs)
	sort.SliceStable(out, func(i, j int) bool {
		return orderKeyOf(out[i].CreatedAt, out[i].FileName, out[i].UUID).
			less(orderKeyOf(out[j].CreatedAt, out[j].FileName, out[j].UUID))
	})
	return out
}

// SortItems returns a copy of items in the same order as SortRecords.
func SortItems(items []Item) []Item {
	out := make([]Item, len(items))
	copy(out, items)
	sort.SliceStable(out, func(i, j int) bool {
		return orderKeyOf(out[i].CreatedAt, out[i].FileName, out[i].UUID).
			less(orderKeyOf(out[j].CreatedAt, out[j].FileName, out[j].UUID))
	})
	return out
}

// AssignLocalIDs gives every record a table primary key. Records are grouped by
// (phase, branch); inside a group they are ordered by created_at, then lower-cased
// uuid, and numbered "000", "001", ... The result is ordered by (phase, branch)
// and then by the assigned number, whatever the order of the input.
func AssignLocalIDs(recs []Record) []Item {
	sorted := make([]Record, len(recs))
	copy(sorted, recs)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Phase != b.Phase {
			return a.Phase < b.Phase
		}
		if a.Branch != b.Branch {
			return a.Branch < b.Branch
		}
		if a.CreatedAt != b.CreatedAt {
			return a.CreatedAt < b.CreatedAt
		}
		return strings.ToLower(a.UUID) < strings.ToLower(b.UUID)
	})
	items := make([]Item, 0, len(sorted))
	next := map[[2]string]int{}
	for _, r := range sorted {
		group := [2]string{r.Phase, r.Branch}
		items = append(items, r.ToItem(fmt.Sprintf("%03d", next[group])))
		next[group]++
	}
	return items
}

// ValidState reports whether s is one of States.
func ValidState(s string) bool { return contains(States, s) }

// ValidKind reports whether s is one of Kinds.
func ValidKind(s string) bool { return contains(Kinds, s) }

// ValidUUID reports whether s is a canonical RFC 4122 uuid string.
func ValidUUID(s string) bool { return uuidRE.MatchString(s) }

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// CheckState returns a usage error unless s is an allowed state.
func CheckState(s string) error {
	if !ValidState(s) {
		return usageErr("invalid state '%s' (allowed: %s)", s, strings.Join(States, " "))
	}
	return nil
}

// CheckKind returns a usage error unless s is an allowed kind.
func CheckKind(s string) error {
	if !ValidKind(s) {
		return usageErr("invalid kind '%s' (allowed: %s)", s, strings.Join(Kinds, " "))
	}
	return nil
}

// CheckUUID returns a usage error unless s is a canonical RFC 4122 string.
func CheckUUID(s string) error {
	if !ValidUUID(s) {
		return usageErr("invalid uuid '%s' (expected RFC 4122 form, e.g. 550e8400-e29b-41d4-a716-446655440000)", s)
	}
	return nil
}

// CheckLocalID returns a usage error unless s is zero-padded digits (3+).
func CheckLocalID(s string) error {
	if !localIDRE.MatchString(s) {
		return usageErr("invalid id '%s' (expected zero-padded digits, at least 3)", s)
	}
	return nil
}

// CheckName validates a phase or branch directory name.
// CheckBranchName validates a backlog item branch, allowing slash-separated components.
func CheckBranchName(v string) error {
	if !strings.Contains(v, "/") {
		return CheckName("branch", v)
	}
	for _, part := range strings.Split(v, "/") {
		if part == "." || part == ".." || !nameRE.MatchString(part) {
			return usageErr("invalid branch '%s' (each slash-separated component must contain letters, digits, dot, underscore or hyphen, and cannot be '.' or '..')", v)
		}
	}
	return nil
}

func CheckName(label, v string) error {
	if !nameRE.MatchString(v) {
		return usageErr("invalid %s '%s' (allowed: letters, digits, dot, underscore, hyphen)", label, v)
	}
	return nil
}

// CheckDate returns a usage error unless s is YYYY-MM-DD shaped.
func CheckDate(s string) error {
	if !dateRE.MatchString(s) {
		return usageErr("invalid date '%s' (expected YYYY-MM-DD)", s)
	}
	return nil
}
