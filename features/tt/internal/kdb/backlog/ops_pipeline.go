package backlog

import (
	"fmt"
	"path/filepath"
)

// StatusReport compares the work store with its base (the state at the last import
// or write-back) and with the corpus.
type StatusReport struct {
	Dirty      bool   `json:"dirty"`
	ItemCount  int    `json:"item_count"`
	Added      int    `json:"added"`
	Changed    int    `json:"changed"`
	Deleted    int    `json:"deleted"`
	CorpusHash string `json:"corpus_hash"`
	DBHash     string `json:"db_hash"`
	// CorpusChangedSinceImport is true when the corpus content differs from the content
	// it had at the last import. The work store does not follow such a change by itself.
	CorpusChangedSinceImport bool     `json:"corpus_changed_since_import"`
	Reasons                  []string `json:"reasons"`
	Warnings                 []string `json:"warnings,omitempty"`
}

// Pack writes the work store back to the corpus: only the records that differ from
// the base are written, and only the base records that left the store are removed.
// It refuses when the work store is missing or was never imported, so an empty or
// stale store can never empty the corpus. The base is updated after a successful write.
func (o Ops) Pack() (map[string]any, error) {
	if o.P.Hierarchical {
		unlock, err := o.lockBranchStore(false)
		if err != nil {
			return nil, err
		}
		err = o.prepareBranchStore()
		unlock()
		if err != nil {
			return nil, err
		}
	}
	if err := o.migrate(); err != nil {
		return nil, err
	}
	s, err := o.openExistingStore()
	if err != nil {
		return nil, err
	}
	defer s.Close()
	items, err := s.ListAll()
	if err != nil {
		return nil, bizErr("database error: %v", err)
	}
	base, err := s.BaseHashes()
	if err != nil {
		return nil, bizErr("database error: %v", err)
	}
	recs := RecordsOf(items)
	res, err := WriteBack(o.P.CorpusDir, recs, base)
	if err != nil {
		return nil, err
	}
	if err := s.SetBase(recordHashes(recs)); err != nil {
		return nil, bizErr("database error: %v", err)
	}
	return map[string]any{"data": res}, nil
}

// StatusReport opens the work store (importing it when needed) and compares it with
// its base. Added counts records not in the base, Changed counts records whose content
// differs from the base, and Deleted counts base records that are no longer in the store.
func (o Ops) StatusReport() (StatusReport, error) {
	var rep StatusReport
	s, err := o.openStore()
	if err != nil {
		return rep, err
	}
	defer s.Close()
	items, err := s.ListAll()
	if err != nil {
		return rep, bizErr("database error: %v", err)
	}
	base, err := s.BaseHashes()
	if err != nil {
		return rep, bizErr("database error: %v", err)
	}
	recs := RecordsOf(items)
	current := recordHashes(recs)
	for u, h := range current {
		bh, inBase := base[u]
		switch {
		case !inBase:
			rep.Added++
		case bh != h:
			rep.Changed++
		}
	}
	for u := range base {
		if _, ok := current[u]; !ok {
			rep.Deleted++
		}
	}
	rep.ItemCount = len(items)
	rep.DBHash = ContentHashOf(recs)
	_, corpusHash, err := ReadCorpusOrNew(o.P.CorpusDir)
	if err != nil {
		return rep, err
	}
	rep.CorpusHash = corpusHash
	manifest, err := LoadManifest(o.P.CorpusDir)
	if err != nil {
		return rep, err
	}
	atImport, err := s.Meta("corpus_hash")
	if err != nil {
		return rep, bizErr("database error: %v", err)
	}
	rep.CorpusChangedSinceImport = atImport != corpusHash
	rep.Reasons = []string{}
	if manifest == nil {
		rep.Reasons = append(rep.Reasons, "corpus manifest missing")
	}
	if rep.Added > 0 {
		rep.Reasons = append(rep.Reasons, fmt.Sprintf("%d record(s) added to the work store", rep.Added))
	}
	if rep.Changed > 0 {
		rep.Reasons = append(rep.Reasons, fmt.Sprintf("%d record(s) changed in the work store", rep.Changed))
	}
	if rep.Deleted > 0 {
		rep.Reasons = append(rep.Reasons, fmt.Sprintf("%d record(s) deleted from the work store", rep.Deleted))
	}
	// A missing manifest is a difference too: the next pack writes it.
	rep.Dirty = rep.Added+rep.Changed+rep.Deleted > 0 || manifest == nil
	rep.Warnings = o.legacyWarnings()
	return rep, nil
}

// legacyWarnings reports files of the former layout (data/items.json and
// data/backlog.sqlite next to the branch folders). This version neither reads nor
// deletes them, because they may hold work that was never written back.
func (o Ops) legacyWarnings() []string {
	dataRoot := filepath.Dir(o.P.DataDir)
	if o.P.DataRoot != "" {
		dataRoot = o.P.DataRoot
	}
	var out []string
	for _, name := range []string{"items.json", "backlog.sqlite"} {
		p := filepath.Join(dataRoot, name)
		if fileExists(p) {
			out = append(out, fmt.Sprintf("legacy file %s is not used by this version and was not deleted; "+
				"check whether it holds work that was never written back", p))
		}
	}
	return out
}

// Status is status: it reports the dirty state of the work store.
func (o Ops) Status() (map[string]any, error) {
	rep, err := o.StatusReport()
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": rep}, nil
}
