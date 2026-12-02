package backlog

import (
	"os"
	"path/filepath"
	"strings"
)

// MigrationReport describes a migration that ran.
type MigrationReport struct {
	FromFormat int `json:"from_format_version"`
	Records    int `json:"records"`
	Written    int `json:"written"`
	Removed    int `json:"removed"`
}

// MigrateCorpus moves a corpus to the format 3 shard layout. It is run before every
// read of the work store, so a corpus written by an older tt is upgraded on the first
// command. It returns nil when there is nothing to do: no manifest.json (the read then
// reports the missing manifest), or format 3 with no flat or chunk files left.
//
// The records are read and verified first. Only then are they written to their shard
// paths and the old files removed, so a failing verification changes nothing. Running
// it again is harmless because the second run finds nothing to do.
func MigrateCorpus(corpusDir string) (*MigrationReport, error) {
	m, err := LoadManifest(corpusDir)
	if err != nil || m == nil {
		return nil, err
	}
	if m.FormatVersion != FormatVersion && m.FormatVersion != FlatFormatVersion && m.FormatVersion != LegacyFormatVersion {
		return nil, nil // ReadCorpus reports the unknown format
	}
	old, err := oldItemFiles(corpusDir)
	if err != nil {
		return nil, err
	}
	if m.FormatVersion == FormatVersion && len(old) == 0 {
		return nil, nil
	}
	recs, err := readAllForMigration(corpusDir, m)
	if err != nil {
		return nil, err
	}
	if err := CheckStorable(recs); err != nil {
		return nil, err
	}
	written := 0
	for _, r := range recs {
		rel, err := ShardRel(r.UUID)
		if err != nil {
			return nil, err
		}
		changed, err := writeIfChanged(filepath.Join(corpusDir, filepath.FromSlash(rel)), CanonicalRecordBytes(r))
		if err != nil {
			return nil, err
		}
		if changed {
			written++
		}
	}
	removed := 0
	for _, p := range old {
		if err := os.Remove(p); err != nil {
			return nil, bizErr("remove old corpus file %s: %v", filepath.Base(p), err)
		}
		removed++
	}
	if _, err := writeIfChanged(filepath.Join(corpusDir, "manifest.json"), []byte(manifestV3)); err != nil {
		return nil, err
	}
	return &MigrationReport{FromFormat: m.FormatVersion, Records: len(recs), Written: written, Removed: removed}, nil
}

// oldItemFiles lists the .json files directly under items/. In the format 3 layout
// there are none; in format 1 they are the chunks and in format 2 the records.
func oldItemFiles(corpusDir string) ([]string, error) {
	itemsDir := filepath.Join(corpusDir, "items")
	entries, err := os.ReadDir(itemsDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, bizErr("read %s: %v", itemsDir, err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		out = append(out, filepath.Join(itemsDir, e.Name()))
	}
	return out, nil
}

// readAllForMigration reads every record a corpus holds, whatever its layout: the
// chunks and orphan files of format 1, the flat files of format 2, and the shard
// files of format 3 together with any flat file a damaged migration left behind.
func readAllForMigration(corpusDir string, m *Manifest) ([]Record, error) {
	var loaded []loadedRecord
	switch m.FormatVersion {
	case LegacyFormatVersion:
		chunks, err := readLegacyChunks(corpusDir, m)
		if err != nil {
			return nil, err
		}
		loaded = append(loaded, chunks...)
	case FormatVersion:
		shards, err := readShardFiles(corpusDir)
		if err != nil {
			return nil, err
		}
		loaded = append(loaded, shards...)
	}
	flat, err := readFlatFiles(corpusDir)
	if err != nil {
		return nil, err
	}
	loaded = append(loaded, flat...)
	return collectLoaded(loaded)
}
