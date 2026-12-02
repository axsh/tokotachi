package backlog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Manifest is the corpus manifest.json model. Format 3 uses only KDB and
// FormatVersion; format 1 (chunked) also uses the chunk fields.
type Manifest struct {
	KDB           string          `json:"kdb"`
	FormatVersion int             `json:"format_version"`
	ContentHash   string          `json:"content_hash,omitempty"`
	GeneratedAt   string          `json:"generated_at,omitempty"`
	ChunkSize     int             `json:"chunk_size,omitempty"`
	Chunks        []ManifestChunk `json:"chunks,omitempty"`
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

// fileExists reports whether path exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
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
