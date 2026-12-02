package backlog

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// WriteBackResult is the outcome of WriteBack.
type WriteBackResult struct {
	ItemCount   int    `json:"item_count"`
	Written     int    `json:"written"`
	Removed     int    `json:"removed"`
	ContentHash string `json:"content_hash"`
	Corpus      string `json:"corpus"`
}

// RecordHash is the SHA-256 of the canonical record bytes. It is the content
// identity stored in the base table of a work store.
func RecordHash(r Record) string {
	return SHA256Hex(CanonicalRecordBytes(r))
}

// WriteBack writes the records that differ from base (uuid -> RecordHash at the last
// import or write-back) and removes the files of the uuids that are in base but no
// longer in recs. Files of any other uuid are never touched, so a change another
// branch committed to the corpus survives. Input that cannot be stored is rejected
// before anything is written.
func WriteBack(corpusDir string, recs []Record, base map[string]string) (WriteBackResult, error) {
	if err := CheckStorable(recs); err != nil {
		return WriteBackResult{}, err
	}
	present := make(map[string]bool, len(recs))
	written := 0
	for _, r := range recs {
		u := strings.ToLower(r.UUID)
		present[u] = true
		rel, err := ShardRel(r.UUID)
		if err != nil {
			return WriteBackResult{}, err
		}
		p := filepath.Join(corpusDir, filepath.FromSlash(rel))
		// An unchanged record whose file is still there is not rewritten (R6).
		if h, ok := base[u]; ok && h == RecordHash(r) && fileExists(p) {
			continue
		}
		changed, err := writeIfChanged(p, CanonicalRecordBytes(r))
		if err != nil {
			return WriteBackResult{}, err
		}
		if changed {
			written++
		}
	}
	removed := 0
	for _, u := range sortedKeys(base) {
		if present[u] {
			continue
		}
		rel, err := ShardRel(u)
		if err != nil {
			return WriteBackResult{}, err
		}
		p := filepath.Join(corpusDir, filepath.FromSlash(rel))
		switch err := os.Remove(p); {
		case err == nil:
			removed++
		case os.IsNotExist(err):
		default:
			return WriteBackResult{}, bizErr("remove %s: %v", rel, err)
		}
		pruneShardDirs(corpusDir, rel)
	}
	if _, err := writeIfChanged(filepath.Join(corpusDir, "manifest.json"), []byte(manifestV3)); err != nil {
		return WriteBackResult{}, err
	}
	return WriteBackResult{
		ItemCount: len(recs), Written: written, Removed: removed,
		ContentHash: ContentHashOf(recs), Corpus: corpusDir,
	}, nil
}

// pruneShardDirs removes the shard folders of rel (items/<aa>/<bb>) when they are empty.
// A folder that still holds files is left alone; the error of os.Remove is ignored.
func pruneShardDirs(corpusDir, rel string) {
	dir := filepath.Dir(filepath.Join(corpusDir, filepath.FromSlash(rel)))
	for i := 0; i < 2; i++ {
		_ = os.Remove(dir)
		dir = filepath.Dir(dir)
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
