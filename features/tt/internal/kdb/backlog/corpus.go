package backlog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// manifestV2 is the whole content of manifest.json written by Pack. It never changes
// while records are added or edited, so it cannot conflict in Git.
const manifestV2 = "{\n  \"kdb\": \"backlog\",\n  \"format_version\": 2\n}\n"

var legacyChunkRE = regexp.MustCompile(`^chunk-\d{4}\.json$`)

// ManifestChunk is a chunk entry of a format_version 1 manifest.json.
type ManifestChunk struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	SHA256 string `json:"sha256"`
}

// Manifest is the corpus manifest.json model. Format 2 uses only KDB and
// FormatVersion; format 1 (chunked, read only) uses every field.
type Manifest struct {
	KDB           string          `json:"kdb"`
	FormatVersion int             `json:"format_version"`
	ContentHash   string          `json:"content_hash,omitempty"`
	GeneratedAt   string          `json:"generated_at,omitempty"`
	ChunkSize     int             `json:"chunk_size,omitempty"`
	Chunks        []ManifestChunk `json:"chunks,omitempty"`
}

// PackResult is the outcome of Pack.
type PackResult struct {
	ItemCount   int    `json:"item_count"`
	FileCount   int    `json:"file_count"`
	Written     int    `json:"written"`
	Removed     int    `json:"removed"`
	ContentHash string `json:"content_hash"`
	Corpus      string `json:"corpus"`
}

// UnpackResult is the outcome of Unpack.
type UnpackResult struct {
	ItemCount   int    `json:"item_count"`
	ContentHash string `json:"content_hash"`
	Out         string `json:"out"`
}

// SHA256Hex returns the lowercase hex SHA-256 of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SHA256LF hashes data with CRLF folded to LF so autocrlf checkouts still verify
// (used to verify legacy chunk files).
func SHA256LF(data []byte) string {
	return SHA256Hex(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))
}

// ContentHashOf returns the content hash of recs. It is computed, never stored:
// records are ordered by lower-cased file_name (then uuid); each contributes
// file_name + "\n" + SHA-256(canonical record bytes) + "\n"; the result is the
// SHA-256 of the concatenation. local_id takes no part in it.
func ContentHashOf(recs []Record) string {
	sorted := make([]Record, len(recs))
	copy(sorted, recs)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := FileNameKey(sorted[i].FileName), FileNameKey(sorted[j].FileName)
		if a != b {
			return a < b
		}
		return strings.ToLower(sorted[i].UUID) < strings.ToLower(sorted[j].UUID)
	})
	var b strings.Builder
	for _, r := range sorted {
		b.WriteString(r.FileName + "\n" + SHA256Hex(CanonicalRecordBytes(r)) + "\n")
	}
	return SHA256Hex([]byte(b.String()))
}

// LoadManifest reads corpus/manifest.json; (nil, nil) when it does not exist.
func LoadManifest(corpusDir string) (*Manifest, error) {
	raw, err := os.ReadFile(filepath.Join(corpusDir, "manifest.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, bizErr("read manifest.json: %v", err)
	}
	var m Manifest
	if err := json.Unmarshal(bytes.TrimPrefix(raw, utf8BOM), &m); err != nil {
		return nil, bizErr("invalid manifest.json: %v", err)
	}
	return &m, nil
}

// writeIfChanged writes data to path unless the file already holds it (compared with
// CRLF folded to LF, so a CRLF checkout is not rewritten). It reports whether it wrote.
func writeIfChanged(path string, data []byte) (bool, error) {
	if existing, err := os.ReadFile(path); err == nil &&
		bytes.Equal(bytes.ReplaceAll(existing, []byte("\r\n"), []byte("\n")), data) {
		return false, nil
	}
	if err := writeFileBytes(path, data); err != nil {
		return false, err
	}
	return true, nil
}

// Pack writes recs as one file per record, items/<file_name>.json, plus the fixed
// manifest.json under corpusDir. Input that cannot be stored (duplicate uuid,
// invalid or duplicated file_name) is rejected before any file is touched. Files
// whose content is unchanged are not rewritten; .json files that no longer belong
// to a record (including legacy chunk files and files left by a rename) are removed.
func Pack(recs []Record, corpusDir string) (PackResult, error) {
	_, collapsed, conflicts := Collapse(recs)
	if collapsed > 0 || len(conflicts) > 0 {
		return PackResult{}, bizErrExtra(map[string]any{"conflicts": conflicts, "collapsed": collapsed},
			"duplicate uuids in input; run distill first")
	}
	if err := CheckStorable(recs); err != nil {
		return PackResult{}, err
	}
	itemsDir := filepath.Join(corpusDir, "items")
	if err := os.MkdirAll(itemsDir, 0o755); err != nil {
		return PackResult{}, bizErr("create %s: %v", itemsDir, err)
	}
	wanted := make(map[string]bool, len(recs))
	for _, r := range recs {
		wanted[RecordFileName(r.FileName)] = true
	}
	entries, err := os.ReadDir(itemsDir)
	if err != nil {
		return PackResult{}, bizErr("read %s: %v", itemsDir, err)
	}
	removed := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") || wanted[name] {
			continue
		}
		if err := os.Remove(filepath.Join(itemsDir, name)); err != nil {
			return PackResult{}, bizErr("remove stale corpus file %s: %v", name, err)
		}
		removed++
	}
	written := 0
	for _, r := range recs {
		changed, err := writeIfChanged(filepath.Join(itemsDir, RecordFileName(r.FileName)), CanonicalRecordBytes(r))
		if err != nil {
			return PackResult{}, err
		}
		if changed {
			written++
		}
	}
	if _, err := writeIfChanged(filepath.Join(corpusDir, "manifest.json"), []byte(manifestV2)); err != nil {
		return PackResult{}, err
	}
	return PackResult{
		ItemCount: len(recs), FileCount: len(recs), Written: written, Removed: removed,
		ContentHash: ContentHashOf(recs), Corpus: corpusDir,
	}, nil
}

// ReadCorpus loads and verifies a corpus. A format_version 2 corpus is read file by
// file; a format_version 1 (chunked) corpus is verified against its manifest
// (chunk sha256, counts, content hash) and every record gets its uuid as file_name.
// It returns the records in display order and their content hash.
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
	case LegacyFormatVersion:
		recs, err = readLegacyChunks(corpusDir, m)
	case FormatVersion:
		recs, err = readRecordFiles(corpusDir)
	default:
		err = bizErr("unsupported corpus format_version %d", m.FormatVersion)
	}
	if err != nil {
		return nil, "", err
	}
	return SortRecords(recs), ContentHashOf(recs), nil
}

// readLegacyChunks reads and verifies a format_version 1 corpus.
func readLegacyChunks(corpusDir string, m *Manifest) ([]Record, error) {
	recs := []Record{}
	var shas strings.Builder
	for _, ch := range m.Chunks {
		if !safeChunkPath(ch.Path) {
			return nil, bizErr("unsafe chunk path: %s", ch.Path)
		}
		data, err := os.ReadFile(filepath.Join(corpusDir, filepath.FromSlash(ch.Path)))
		if os.IsNotExist(err) {
			return nil, bizErr("missing chunk: %s", ch.Path)
		}
		if err != nil {
			return nil, bizErr("read chunk %s: %v", ch.Path, err)
		}
		sha := SHA256LF(data)
		if sha != ch.SHA256 {
			return nil, bizErr("chunk sha256 mismatch: %s", ch.Path)
		}
		part, err := ParseRecords(data, ch.Path)
		if err != nil {
			return nil, err
		}
		if len(part) != ch.Count {
			return nil, bizErr("chunk count mismatch: %s", ch.Path)
		}
		shas.WriteString(sha)
		recs = append(recs, part...)
	}
	if SHA256Hex([]byte(shas.String())) != m.ContentHash {
		return nil, bizErr("manifest content_hash does not match chunks")
	}
	return recs, nil
}

// loadedRecord is a record read from one corpus file.
type loadedRecord struct {
	File string // file name inside items/
	Rec  Record
}

// readRecordFiles reads every items/*.json of a format_version 2 corpus and checks each
// file on its own: a single JSON object without local_id whose file_name equals the
// file name and follows the file_name rule.
func readRecordFiles(corpusDir string) ([]Record, error) {
	itemsDir := filepath.Join(corpusDir, "items")
	entries, err := os.ReadDir(itemsDir)
	if os.IsNotExist(err) {
		return []Record{}, nil
	}
	if err != nil {
		return nil, bizErr("read %s: %v", itemsDir, err)
	}
	var loaded []loadedRecord
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		if legacyChunkRE.MatchString(name) {
			return nil, bizErr("legacy chunk file %s found in a format_version 2 corpus; "+
				"its records must exist as per-record files; delete it with git rm after checking", name)
		}
		raw, err := os.ReadFile(filepath.Join(itemsDir, name))
		if err != nil {
			return nil, bizErr("read %s: %v", name, err)
		}
		obj, err := ParseRecordObject(raw, "items/"+name)
		if err != nil {
			return nil, err
		}
		if _, stored := obj["local_id"]; stored {
			return nil, bizErr("%s: local_id must not be stored in corpus files", name)
		}
		r, err := NormRecord(obj)
		if err != nil {
			return nil, bizErr("%s: %v", name, err)
		}
		want := strings.TrimSuffix(name, ".json")
		if r.FileName != want {
			return nil, bizErr("%s: file_name %q does not match the file name", name, r.FileName)
		}
		if err := CheckFileName(want); err != nil {
			return nil, bizErr("%s: %v", name, err)
		}
		loaded = append(loaded, loadedRecord{File: name, Rec: r})
	}
	if err := checkLoadedRecordFiles(loaded); err != nil {
		return nil, err
	}
	recs := make([]Record, 0, len(loaded))
	for _, l := range loaded {
		recs = append(recs, l.Rec)
	}
	return recs, nil
}

// checkLoadedRecordFiles reports a uuid used by two files, or a file_name used by two
// files that differ only in letter case. Both messages name the offending files.
func checkLoadedRecordFiles(loaded []loadedRecord) error {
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

// Unpack expands a verified corpus into a JSON array file at outJSON.
func Unpack(corpusDir, outJSON string) (UnpackResult, error) {
	recs, hash, err := ReadCorpus(corpusDir)
	if err != nil {
		return UnpackResult{}, err
	}
	if err := WriteRecords(outJSON, recs); err != nil {
		return UnpackResult{}, err
	}
	return UnpackResult{ItemCount: len(recs), ContentHash: hash, Out: outJSON}, nil
}

// safeChunkPath rejects absolute paths and parent traversal in manifest chunk paths.
func safeChunkPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.Contains(p, ":") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." || seg == "" {
			return false
		}
	}
	return true
}
