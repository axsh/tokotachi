package backlog

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ReadCorpus loads and verifies a corpus of any known format. The format is taken
// from manifest.json: 3 reads the shard layout, 2 reads the flat layout, and 1 reads
// the chunk layout together with any flat record files left by a damaged migration.
// A corpus without manifest.json is an error, never an empty corpus. It returns the
// records in display order and their content hash.
func ReadCorpus(corpusDir string) ([]Record, string, error) {
	m, err := LoadManifest(corpusDir)
	if err != nil {
		return nil, "", err
	}
	if m == nil {
		return nil, "", bizErr("corpus manifest not found: %s", filepath.Join(corpusDir, "manifest.json"))
	}
	if m.KDB != "backlog" {
		return nil, "", bizErr("manifest kdb is not backlog")
	}
	var recs []Record
	switch m.FormatVersion {
	case FormatVersion:
		recs, err = readRecordsFormat3(corpusDir)
	case FlatFormatVersion:
		recs, err = readFlatRecords(corpusDir)
	case LegacyFormatVersion:
		recs, err = readLegacyWithOrphans(corpusDir, m)
	default:
		err = bizErr("unsupported corpus format_version %d", m.FormatVersion)
	}
	if err != nil {
		return nil, "", err
	}
	return SortRecords(recs), ContentHashOf(recs), nil
}

// ReadCorpusOrNew reads the corpus like ReadCorpus, except that a corpus directory that
// does not exist at all (nothing was ever packed in this repository) reads as the
// empty corpus. A directory that exists without a manifest is still an error: its
// records may be there, so it must not be taken for an empty corpus.
func ReadCorpusOrNew(corpusDir string) ([]Record, string, error) {
	if _, err := os.Stat(corpusDir); os.IsNotExist(err) {
		return []Record{}, ContentHashOf(nil), nil
	}
	return ReadCorpus(corpusDir)
}

// readLegacyWithOrphans reads the chunks of a format 1 corpus and the flat record
// files that a damaged migration left next to them.
func readLegacyWithOrphans(corpusDir string, m *Manifest) ([]Record, error) {
	loaded, err := readLegacyChunks(corpusDir, m)
	if err != nil {
		return nil, err
	}
	flat, err := readFlatFiles(corpusDir)
	if err != nil {
		return nil, err
	}
	return collectLoaded(append(loaded, flat...))
}

// loadedRecord is a record read from one corpus file.
type loadedRecord struct {
	File string // path inside the corpus, slash separated
	Rec  Record
}

// readOneRecordFile decodes one record file. The file must be a single JSON object
// without local_id, and its record must pass NormRecord.
func readOneRecordFile(raw []byte, rel string) (Record, error) {
	obj, err := ParseRecordObject(raw, rel)
	if err != nil {
		return Record{}, err
	}
	if _, stored := obj["local_id"]; stored {
		return Record{}, bizErr("%s: local_id must not be stored in corpus files", rel)
	}
	r, err := NormRecord(obj)
	if err != nil {
		return Record{}, bizErr("%s: %v", rel, err)
	}
	return r, nil
}

// readRecordsFormat3 reads the shard layout of a format 3 corpus.
func readRecordsFormat3(corpusDir string) ([]Record, error) {
	loaded, err := readShardFiles(corpusDir)
	if err != nil {
		return nil, err
	}
	return collectLoaded(loaded)
}

// readShardFiles walks items/ recursively. Every .json file must sit at its shard
// path (ShardRel of the uuid it names), and the uuid in the record must equal the
// uuid of that path.
func readShardFiles(corpusDir string) ([]loadedRecord, error) {
	itemsDir := filepath.Join(corpusDir, "items")
	if _, err := os.Stat(itemsDir); os.IsNotExist(err) {
		return nil, nil
	}
	var loaded []loadedRecord
	err := filepath.WalkDir(itemsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return bizErr("read %s: %v", p, err)
		}
		if d.IsDir() || !strings.HasSuffix(p, ".json") {
			return nil
		}
		rel, err := filepath.Rel(corpusDir, p)
		if err != nil {
			return bizErr("%v", err)
		}
		rel = filepath.ToSlash(rel)
		shardUUID, ok := ShardOK(rel)
		if !ok {
			return bizErr("%s is not at its shard path (items/<aa>/<bb>/<uuid>.json)", rel)
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return bizErr("read %s: %v", rel, err)
		}
		r, err := readOneRecordFile(raw, rel)
		if err != nil {
			return err
		}
		if strings.ToLower(r.UUID) != shardUUID {
			return bizErr("%s: uuid %s does not match the shard path", rel, r.UUID)
		}
		if err := CheckFileName(r.FileName); err != nil {
			return bizErr("%s: %v", rel, err)
		}
		loaded = append(loaded, loadedRecord{File: rel, Rec: r})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return loaded, nil
}

// readFlatRecords reads the top-level items/*.json files of a format 2 corpus.
func readFlatRecords(corpusDir string) ([]Record, error) {
	loaded, err := readFlatFiles(corpusDir)
	if err != nil {
		return nil, err
	}
	return collectLoaded(loaded)
}

// readFlatFiles reads the top-level items/*.json files: the layout of format 2 and
// the orphan files of a damaged format 1 corpus. Chunk files are skipped here; the
// caller reads them with readLegacyChunks. Each file name must equal its file_name.
func readFlatFiles(corpusDir string) ([]loadedRecord, error) {
	itemsDir := filepath.Join(corpusDir, "items")
	entries, err := os.ReadDir(itemsDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, bizErr("read %s: %v", itemsDir, err)
	}
	var loaded []loadedRecord
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") || legacyChunkRE.MatchString(name) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(itemsDir, name))
		if err != nil {
			return nil, bizErr("read %s: %v", name, err)
		}
		r, err := readOneRecordFile(raw, "items/"+name)
		if err != nil {
			return nil, err
		}
		want := strings.TrimSuffix(name, ".json")
		if r.FileName != want {
			return nil, bizErr("%s: file_name %q does not match the file name", name, r.FileName)
		}
		if err := CheckFileName(want); err != nil {
			return nil, bizErr("%s: %v", name, err)
		}
		loaded = append(loaded, loadedRecord{File: "items/" + name, Rec: r})
	}
	return loaded, nil
}

// collectLoaded checks the loaded files and returns their records in file order.
func collectLoaded(loaded []loadedRecord) ([]Record, error) {
	sort.SliceStable(loaded, func(i, j int) bool { return loaded[i].File < loaded[j].File })
	if err := checkLoadedRecords(loaded); err != nil {
		return nil, err
	}
	recs := make([]Record, 0, len(loaded))
	for _, l := range loaded {
		recs = append(recs, l.Rec)
	}
	return recs, nil
}

// checkLoadedRecords reports a uuid used by two files, or a file_name used by two
// files that differ only in letter case. Both messages name the offending files.
func checkLoadedRecords(loaded []loadedRecord) error {
	byUUID := map[string]string{}
	byName := map[string]string{}
	for _, l := range loaded {
		if l.Rec.UUID != "" {
			u := strings.ToLower(l.Rec.UUID)
			if prev, dup := byUUID[u]; dup {
				return bizErr("duplicate uuid %s in %s and %s", u, prev, l.File)
			}
			byUUID[u] = l.File
		}
		k := FileNameKey(l.Rec.FileName)
		if prev, dup := byName[k]; dup {
			return bizErr("duplicate file_name (case-insensitive) %q in %s and %s", k, prev, l.File)
		}
		byName[k] = l.File
	}
	return nil
}
