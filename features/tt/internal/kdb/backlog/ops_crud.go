package backlog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/axsh/tokotachi/features/tt/internal/kdb/paths"
)

// Ops runs backlog operations against one resolved set of paths.
// Each op returns the JSON fields to be wrapped as {"ok":true,...}, or an
// error (an *OpError carries the exit code and optional extra JSON members).
type Ops struct {
	P paths.Paths
	// Notes collects messages for the caller, such as a migration that ran or a
	// work store that was imported. It may be nil, in which case they are dropped.
	Notes *[]string
}

// note appends a message to Notes when the caller collects them.
func (o Ops) note(format string, args ...any) {
	if o.Notes != nil {
		*o.Notes = append(*o.Notes, fmt.Sprintf(format, args...))
	}
}

// Flag names accepted by each CRUD op.
var (
	AddFlags = []string{"phase", "branch", "id", "file-name", "slug", "title", "kind", "ask-to", "due", "origin",
		"problem", "current-handling", "options", "questions", "after-decision", "history", "state",
		"state-date", "decision"}
	GetFlags    = []string{"uuid", "file-name", "phase", "branch", "id"}
	UpdateFlags = []string{"uuid", "phase", "branch", "id", "file-name", "slug", "title", "state", "state-date", "kind",
		"ask-to", "due", "origin", "decision", "problem", "current-handling", "options", "questions",
		"after-decision", "history", "append-history"}
	ResolveFlags = []string{"uuid", "phase", "branch", "id", "state", "decision"}
	ListFlags    = []string{"phase", "branch", "state", "kind", "match", "include-closed", "limit", "offset", "sort", "order"}
)

// migrate upgrades the corpus to the current layout when it is in an older one.
func (o Ops) migrate() error {
	rep, err := MigrateCorpus(o.P.CorpusDir)
	if err != nil {
		return err
	}
	if rep != nil {
		o.note("corpus migrated from format_version %d to %d (%d records; %d files written, %d old files removed)",
			rep.FromFormat, FormatVersion, rep.Records, rep.Written, rep.Removed)
	}
	return nil
}

// openStore migrates the corpus if needed and opens the work store. A work store
// that is missing or was never imported is filled from the corpus first. It is never
// created empty: when the corpus cannot be read, the failed import leaves no store.
func (o Ops) openStore() (store *Store, err error) {
	if o.P.DBPath == "" {
		return nil, usageErr("cannot resolve the backlog database path (set BL_DB_PATH or fix the registry entry)")
	}
	_, rootErr := os.Stat(o.P.DataRoot)
	unlock, err := o.lockBranchStore(true)
	if err != nil {
		return nil, err
	}
	defer func() {
		unlock()
		if o.P.Hierarchical && os.IsNotExist(rootErr) {
			_ = os.Remove(o.P.DataRoot)
		}
	}()
	if err := o.prepareBranchStore(); err != nil {
		return nil, err
	}
	if err := o.migrate(); err != nil {
		return nil, err
	}
	existed := fileExists(o.P.DBPath)
	s, err := Open(o.P.DBPath)
	if err != nil {
		return nil, err
	}
	imported, err := s.Imported()
	if err != nil {
		s.Close()
		return nil, bizErr("database error: %v", err)
	}
	if imported {
		return s, nil
	}
	recs, hash, err := ReadCorpusOrNew(o.P.CorpusDir)
	if err != nil {
		s.Close()
		if !existed {
			o.removeEmptyStore()
		}
		return nil, err
	}
	if err := s.ImportRecords(recs, o.P.Branch, hash); err != nil {
		s.Close()
		if !existed {
			o.removeEmptyStore()
		}
		return nil, bizErr("database error: %v", err)
	}
	o.note("work store imported from the corpus: %d records (branch %s)", len(recs), o.P.Branch)
	return s, nil
}

// openExistingStore opens a work store without importing it. It is used by the
// write-back, which must never run against a store that has no base.
func (o Ops) openExistingStore() (*Store, error) {
	if o.P.DBPath == "" {
		return nil, usageErr("cannot resolve the backlog database path (set BL_DB_PATH or fix the registry entry)")
	}
	unlock, err := o.lockBranchStore(false)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := o.prepareBranchStore(); err != nil {
		return nil, err
	}
	if !fileExists(o.P.DBPath) {
		return nil, bizErr("work store not found: %s (run tt kdb backlog status first)", o.P.DBPath)
	}
	s, err := Open(o.P.DBPath)
	if err != nil {
		return nil, err
	}
	imported, err := s.Imported()
	if err != nil {
		s.Close()
		return nil, bizErr("database error: %v", err)
	}
	if !imported {
		s.Close()
		return nil, bizErr("work store is not imported: %s (run tt kdb backlog status first)", o.P.DBPath)
	}
	return s, nil
}

// removeEmptyStore deletes a work store file that a failed import created, and its
// folder when that is empty. Errors are ignored: the file was never valid anyway.
func (o Ops) removeEmptyStore() {
	dbPath := o.P.DBPath
	_ = os.Remove(dbPath)
	dir := filepath.Dir(dbPath)
	if err := os.Remove(dir); err != nil {
		return
	}
	if !o.P.Hierarchical {
		return
	}
	for dir = filepath.Dir(dir); dir != o.P.DataRoot && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if err := os.Remove(dir); err != nil {
			return
		}
	}
}

// selector is a validated item selector: a uuid, a file_name, a table position
// (phase, branch, id), or several of them that must agree.
type selector struct {
	uuid              string // lower-cased
	fileName          string
	phase, branch, id string
}

// parseSelector validates the selector flags (usage errors, exit 2). A file_name
// selects an item only when allowFileName is set (get); for update the --file-name
// flag is the new name, not a selector.
func parseSelector(f Flags, allowFileName bool) (selector, error) {
	var sel selector
	haveUUID := f.Get("uuid") != ""
	haveName := allowFileName && f.Get("file-name") != ""
	haveKey := f.Get("phase") != "" || f.Get("branch") != "" || f.Get("id") != ""
	if !haveUUID && !haveName && !haveKey {
		msg := "give --uuid, or --phase --branch --id"
		if allowFileName {
			msg += ", or --file-name"
		}
		return sel, usageErr("%s", msg)
	}
	if haveKey {
		if err := f.Need("phase", "branch", "id"); err != nil {
			return sel, err
		}
		if err := CheckName("phase", f.Get("phase")); err != nil {
			return sel, err
		}
		if err := CheckBranchName(f.Get("branch")); err != nil {
			return sel, err
		}
		if err := CheckLocalID(f.Get("id")); err != nil {
			return sel, err
		}
		sel.phase, sel.branch, sel.id = f.Get("phase"), f.Get("branch"), f.Get("id")
	}
	if haveUUID {
		if err := CheckUUID(f.Get("uuid")); err != nil {
			return sel, err
		}
		sel.uuid = strings.ToLower(f.Get("uuid"))
	}
	if haveName {
		if err := CheckFileName(f.Get("file-name")); err != nil {
			return sel, err
		}
		sel.fileName = f.Get("file-name")
	}
	return sel, nil
}

// find looks the item up by every given selector. Selectors that point to
// different items, or that match nothing, fail with exit 1.
func (sel selector) find(s *Store) (Item, error) {
	type hit struct {
		kind string
		it   Item
	}
	var hits []hit
	lookup := func(kind, notFound string, it Item, ok bool, err error) error {
		if err != nil {
			return bizErr("database error: %v", err)
		}
		if !ok {
			return bizErr("item not found: %s", notFound)
		}
		hits = append(hits, hit{kind, it})
		return nil
	}
	if sel.uuid != "" {
		it, ok, err := s.GetByUUID(sel.uuid)
		if err := lookup("uuid", "uuid "+sel.uuid, it, ok, err); err != nil {
			return Item{}, err
		}
	}
	if sel.fileName != "" {
		it, ok, err := s.GetByFileName(sel.fileName)
		if err := lookup("name", "file_name "+sel.fileName, it, ok, err); err != nil {
			return Item{}, err
		}
	}
	if sel.id != "" {
		it, ok, err := s.GetByKey(sel.phase, sel.branch, sel.id)
		if err := lookup("key", sel.phase+"/"+sel.branch+"/"+sel.id, it, ok, err); err != nil {
			return Item{}, err
		}
	}
	first := hits[0]
	for _, h := range hits[1:] {
		if strings.EqualFold(h.it.UUID, first.it.UUID) {
			continue
		}
		key := sel.phase + "/" + sel.branch + "/" + sel.id
		switch {
		case h.kind == "name":
			return Item{}, bizErr("--file-name %s does not match the item selected by the other selectors", sel.fileName)
		case first.kind == "uuid":
			return Item{}, bizErr("uuid %s does not match key %s", sel.uuid, key)
		default:
			return Item{}, bizErr("--file-name %s does not match key %s", sel.fileName, key)
		}
	}
	return first.it, nil
}

// fileNameConflictErr reports that requested is already the file_name of other.
// The failure JSON carries the existing item so the caller can pick a better name.
func fileNameConflictErr(requested string, other Item) *OpError {
	return bizErrExtra(map[string]any{
		"requested_file_name": requested,
		"conflict":            map[string]any{"file_name": other.FileName, "uuid": other.UUID, "title": other.Title},
	}, "file_name '%s' is already used by item %s (title: %q); file_name must be unique ignoring case. "+
		"Choose a name that tells this item apart (what it decides, for which scope) instead of appending a serial number",
		requested, other.UUID, other.Title)
}

// Add inserts a new item.
func (o Ops) Add(f Flags) (map[string]any, error) {
	if err := f.Need("phase", "branch", "title", "kind", "file-name"); err != nil {
		return nil, err
	}
	if err := CheckName("phase", f.Get("phase")); err != nil {
		return nil, err
	}
	if err := CheckBranchName(f.Get("branch")); err != nil {
		return nil, err
	}
	if err := CheckKind(f.Get("kind")); err != nil {
		return nil, err
	}
	fileName := f.Get("file-name")
	if err := CheckFileName(fileName); err != nil {
		return nil, err
	}
	state := StateUnconfirmed
	if f.Get("state") != "" {
		state = f.Get("state")
	}
	if err := CheckState(state); err != nil {
		return nil, err
	}
	today := o.P.Today
	stateDate := today
	if f.Get("state-date") != "" {
		stateDate = f.Get("state-date")
	}
	if err := CheckDate(stateDate); err != nil {
		return nil, err
	}
	idGiven := f.Has("id")
	if idGiven {
		if err := CheckLocalID(f.Get("id")); err != nil {
			return nil, err
		}
	}
	s, err := o.openStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()

	maxAttempts := 2
	if idGiven {
		maxAttempts = 1
	}
	for attempt := 1; ; attempt++ {
		// The file name is checked first so that a clash never consumes a table position.
		if other, taken, err := s.GetByFileName(fileName); err != nil {
			return nil, bizErr("database error: %v", err)
		} else if taken {
			return nil, fileNameConflictErr(fileName, other)
		}
		localID := f.Get("id")
		if !idGiven {
			if localID, err = s.NextLocalID(f.Get("phase"), f.Get("branch")); err != nil {
				return nil, bizErr("database error: %v", err)
			}
		}
		_, exists, err := s.GetByKey(f.Get("phase"), f.Get("branch"), localID)
		if err != nil {
			return nil, bizErr("database error: %v", err)
		}
		if exists {
			return nil, bizErr("item already exists: %s/%s/%s", f.Get("phase"), f.Get("branch"), localID)
		}
		id := NewUUID()
		if err := CheckUUID(id); err != nil {
			return nil, err
		}
		it := Item{
			Phase: f.Get("phase"), Branch: f.Get("branch"), LocalID: localID,
			Slug: f.Get("slug"), Title: f.Get("title"), State: state, StateDate: StrPtr(stateDate),
			Kind: f.Get("kind"), AskTo: f.Get("ask-to"), Due: f.Get("due"), Origin: f.Get("origin"),
			Decision: f.Get("decision"), Problem: f.Get("problem"), CurrentHandling: f.Get("current-handling"),
			Options: f.Get("options"), Questions: f.Get("questions"), AfterDecision: f.Get("after-decision"),
			History: f.Get("history"), CreatedAt: today, UpdatedAt: today, UUID: id, FileName: fileName,
		}
		if err := s.Insert(it); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				// Another process may have taken the file name in the meantime.
				if other, taken, gerr := s.GetByFileName(fileName); gerr == nil && taken {
					return nil, fileNameConflictErr(fileName, other)
				}
				if attempt < maxAttempts {
					continue
				}
			}
			return nil, bizErr("%v", err)
		}
		got, ok, err := s.GetByUUID(id)
		if err != nil || !ok {
			return nil, bizErr("inserted item could not be read back: %v", err)
		}
		return map[string]any{"item": got}, nil
	}
}

// Get returns one item by uuid, file_name and/or table position.
func (o Ops) Get(f Flags) (map[string]any, error) {
	sel, err := parseSelector(f, true)
	if err != nil {
		return nil, err
	}
	s, err := o.openStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	item, err := sel.find(s)
	if err != nil {
		return nil, err
	}
	return map[string]any{"item": item}, nil
}

// Update changes selected fields of one item.
func (o Ops) Update(f Flags) (map[string]any, error) {
	sel, err := parseSelector(f, false)
	if err != nil {
		return nil, err
	}
	if f.Has("title") && f.Get("title") == "" {
		return nil, usageErr("--title must not be empty")
	}
	if f.Has("file-name") {
		if err := CheckFileName(f.Get("file-name")); err != nil {
			return nil, err
		}
	}
	if f.Has("state") {
		if err := CheckState(f.Get("state")); err != nil {
			return nil, err
		}
		if st := f.Get("state"); st == StateSettled || st == StateWithdrawn {
			return nil, usageErr("state '%s' cannot be set with update; use resolve to close an item", st)
		}
	}
	if f.Has("kind") {
		if err := CheckKind(f.Get("kind")); err != nil {
			return nil, err
		}
	}
	if f.Has("state-date") && f.Get("state-date") != "" {
		if err := CheckDate(f.Get("state-date")); err != nil {
			return nil, err
		}
	}
	fieldFlags := []string{"file-name", "slug", "title", "state", "kind", "ask-to", "due", "origin", "decision",
		"problem", "current-handling", "options", "questions", "after-decision", "history", "state-date"}
	changed := 0
	for _, n := range fieldFlags {
		if f.Has(n) {
			changed++
		}
	}
	if f.Has("append-history") {
		if f.Has("history") {
			return nil, usageErr("--history and --append-history cannot be combined")
		}
		changed++
	}
	if changed == 0 {
		return nil, usageErr("no field flag given; nothing to update")
	}

	s, err := o.openStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	it, err := sel.find(s)
	if err != nil {
		return nil, err
	}

	if f.Has("file-name") && f.Get("file-name") != it.FileName {
		// A change of letter case only selects the same item, which is allowed.
		if other, taken, err := s.GetByFileName(f.Get("file-name")); err != nil {
			return nil, bizErr("database error: %v", err)
		} else if taken && !strings.EqualFold(other.UUID, it.UUID) {
			return nil, fileNameConflictErr(f.Get("file-name"), other)
		}
		it.FileName = f.Get("file-name")
	}
	setStr := func(flag string, dst *string) {
		if f.Has(flag) {
			*dst = f.Get(flag)
		}
	}
	setStr("slug", &it.Slug)
	setStr("title", &it.Title)
	setStr("state", &it.State)
	setStr("kind", &it.Kind)
	setStr("ask-to", &it.AskTo)
	setStr("due", &it.Due)
	setStr("origin", &it.Origin)
	setStr("decision", &it.Decision)
	setStr("problem", &it.Problem)
	setStr("current-handling", &it.CurrentHandling)
	setStr("options", &it.Options)
	setStr("questions", &it.Questions)
	setStr("after-decision", &it.AfterDecision)
	setStr("history", &it.History)
	if f.Has("state-date") {
		if f.Get("state-date") == "" {
			it.StateDate = nil
		} else {
			it.StateDate = StrPtr(f.Get("state-date"))
		}
	}
	if f.Has("append-history") {
		if it.History == "" {
			it.History = f.Get("append-history")
		} else {
			it.History = it.History + "\n" + f.Get("append-history")
		}
	}
	it.UpdatedAt = o.P.Today
	if err := s.Update(it); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			if other, taken, gerr := s.GetByFileName(it.FileName); gerr == nil && taken && !strings.EqualFold(other.UUID, it.UUID) {
				return nil, fileNameConflictErr(it.FileName, other)
			}
		}
		return nil, bizErr("database error: %v", err)
	}
	got, _, err := s.GetByUUID(it.UUID)
	if err != nil {
		return nil, bizErr("database error: %v", err)
	}
	return map[string]any{"item": got}, nil
}

// Resolve closes an item as settled or withdrawn.
func (o Ops) Resolve(f Flags) (map[string]any, error) {
	if err := f.Need("state"); err != nil {
		return nil, err
	}
	sel, err := parseSelector(f, false)
	if err != nil {
		return nil, err
	}
	if st := f.Get("state"); st != StateSettled && st != StateWithdrawn {
		return nil, usageErr("invalid state '%s' for resolve (allowed: 決着, 取り下げ)", st)
	}
	s, err := o.openStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	it, err := sel.find(s)
	if err != nil {
		return nil, err
	}
	it.State = f.Get("state")
	it.StateDate = StrPtr(o.P.Today)
	it.UpdatedAt = o.P.Today
	if f.Has("decision") {
		it.Decision = f.Get("decision")
	}
	if err := s.Update(it); err != nil {
		return nil, bizErr("database error: %v", err)
	}
	got, _, err := s.GetByUUID(it.UUID)
	if err != nil {
		return nil, bizErr("database error: %v", err)
	}
	return map[string]any{"item": got}, nil
}

// List returns filtered, sorted and paged items (list.sh + list-filter).
func (o Ops) List(f Flags) (map[string]any, error) {
	if f.Has("state") {
		if err := CheckState(f.Get("state")); err != nil {
			return nil, err
		}
	}
	if f.Has("kind") {
		if err := CheckKind(f.Get("kind")); err != nil {
			return nil, err
		}
	}
	s, err := o.openStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	all, err := s.ListAll()
	if err != nil {
		return nil, bizErr("database error: %v", err)
	}
	includeClosed := f.Get("include-closed") == "1"
	kept := make([]Item, 0, len(all))
	for _, it := range all {
		if f.Has("phase") && it.Phase != f.Get("phase") {
			continue
		}
		if f.Has("branch") && it.Branch != f.Get("branch") {
			continue
		}
		if f.Has("state") && it.State != f.Get("state") {
			continue
		}
		if f.Has("kind") && it.Kind != f.Get("kind") {
			continue
		}
		if !f.Has("state") && !includeClosed && (it.State == StateSettled || it.State == StateWithdrawn) {
			continue
		}
		kept = append(kept, it)
	}
	page, err := ListFilter(kept, ListOptions{
		Match: f.Get("match"), Sort: f.Get("sort"), Order: f.Get("order"),
		Limit: f.Get("limit"), Offset: f.Get("offset"),
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"total": page.Total, "limit": page.Limit, "offset": page.Offset, "items": page.Items}, nil
}

// ImportMD imports legacy markdown backlog files into the database (import-md.sh).
func (o Ops) ImportMD(paths []string) (map[string]any, error) {
	if len(paths) == 0 {
		return nil, usageErr("missing PATH argument")
	}
	items, res, err := ParseMarkdownItems(paths, o.P.Today)
	if err != nil {
		return nil, err
	}
	s, err := o.openStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if err := s.UpsertAll(items); err != nil {
		return nil, bizErr("database error: %v", err)
	}
	return map[string]any{"imported": res.Imported, "files": res.Files, "warnings": res.Warnings, "keys": res.Keys}, nil
}

// MigrateUUIDs assigns a uuid to records without a valid one in a JSON array
// file, drops the legacy logical_uuid member and the table primary key local_id,
// and gives records without a file_name their uuid as file_name.
func (o Ops) MigrateUUIDs(f Flags) (map[string]any, error) {
	if err := f.Need("in"); err != nil {
		return nil, err
	}
	in := f.Get("in")
	out := f.Get("out")
	if out == "" {
		out = in
	}
	if out == "-" {
		return nil, usageErr("--out must be a file path")
	}
	raw, err := readRawInput(in)
	if err != nil {
		return nil, err
	}
	maps, err := parseRawObjects(raw, in)
	if err != nil {
		return nil, err
	}
	assigned, removed := 0, 0
	recs := make([]Record, 0, len(maps))
	for _, m := range maps {
		if cur, ok := m["uuid"].(string); !ok || !ValidUUID(cur) {
			m["uuid"] = NewUUID()
			assigned++
		}
		if _, ok := m["logical_uuid"]; ok {
			delete(m, "logical_uuid")
			removed++
		}
		r, err := NormRecord(m)
		if err != nil {
			return nil, bizErr("%s: %v", in, err)
		}
		recs = append(recs, r)
	}
	if err := WriteRecords(out, recs); err != nil {
		return nil, err
	}
	return map[string]any{"count": len(recs), "assigned": assigned, "logical_uuid_removed": removed, "out": out}, nil
}
