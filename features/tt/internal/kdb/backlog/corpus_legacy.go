package backlog

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// legacyChunkRE matches the chunk files of the format_version 1 layout.
var legacyChunkRE = regexp.MustCompile(`^chunk-\d{4}\.json$`)

// ManifestChunk is a chunk entry of a format_version 1 manifest.json.
type ManifestChunk struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	SHA256 string `json:"sha256"`
}

// readLegacyChunks reads and verifies a format_version 1 corpus: every chunk must
// match its sha256 and count, and the manifest content_hash must match the chunks.
// Records of a legacy corpus have no file_name; they take their uuid (NormRecord).
// Each record is returned with the chunk path it came from.
func readLegacyChunks(corpusDir string, m *Manifest) ([]loadedRecord, error) {
	var loaded []loadedRecord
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
		for _, r := range part {
			loaded = append(loaded, loadedRecord{File: ch.Path, Rec: r})
		}
	}
	if SHA256Hex([]byte(shas.String())) != m.ContentHash {
		return nil, bizErr("manifest content_hash does not match chunks")
	}
	return loaded, nil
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
