package backlog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// testRecord returns a valid record with the given identity.
func testRecord(uuid, fileName, title string) Record {
	return Record{
		Phase: "000-foundation", Branch: "main", FileName: fileName, Title: title,
		State: StateUnconfirmed, Kind: "確認事項", CreatedAt: "2026-11-18", UpdatedAt: "2026-11-18",
		UUID: uuid,
	}
}

// uuidN returns a valid RFC 4122 version 4 uuid whose leading hex digits vary with n.
func uuidN(n int) string {
	return fmt.Sprintf("%08x-7a3b-4c5d-8e9f-%012x", uint32(n)*0x01010101, n)
}

// shardRelOf is the test oracle for the shard path of a uuid, written independently of ShardRel.
func shardRelOf(t *testing.T, uuid string) string {
	t.Helper()
	lower := strings.ToLower(uuid)
	hex := strings.ReplaceAll(lower, "-", "")
	return "items/" + hex[0:2] + "/" + hex[2:4] + "/" + lower + ".json"
}

// writeRecordAt writes the canonical bytes of r to corpusDir/rel.
func writeRecordAt(t *testing.T, corpusDir, rel string, r Record) {
	t.Helper()
	writeRawAt(t, corpusDir, rel, CanonicalRecordBytes(r))
}

// writeRawAt writes data to corpusDir/rel, creating parent directories.
func writeRawAt(t *testing.T, corpusDir, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(corpusDir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, data, 0o644))
}

// writeManifestVersion writes corpus/manifest.json with the given format_version.
func writeManifestVersion(t *testing.T, corpusDir string, version int) {
	t.Helper()
	require.NoError(t, os.MkdirAll(corpusDir, 0o755))
	raw := fmt.Sprintf("{\n  \"kdb\": \"backlog\",\n  \"format_version\": %d\n}\n", version)
	require.NoError(t, os.WriteFile(filepath.Join(corpusDir, "manifest.json"), []byte(raw), 0o644))
}