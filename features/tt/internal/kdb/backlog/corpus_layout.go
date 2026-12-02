package backlog

import (
	"fmt"
	"path"
	"strings"
)

const (
	// FormatVersion is the corpus manifest format version written by WriteBack:
	// one file per record under a fixed two-level shard, items/<aa>/<bb>/<uuid>.json.
	FormatVersion = 3
	// FlatFormatVersion is the layout items/<file_name>.json. It is read and migrated only.
	FlatFormatVersion = 2
	// LegacyFormatVersion is the chunked layout items/chunk-NNNN.json. It is read and migrated only.
	LegacyFormatVersion = 1
)

// manifestV3 is the whole content of manifest.json written by WriteBack. It never
// changes while records are added or edited, so it cannot conflict in Git.
const manifestV3 = "{\n  \"kdb\": \"backlog\",\n  \"format_version\": 3\n}\n"

// ShardRel returns the corpus-relative path of the record file of uuid:
// items/<aa>/<bb>/<uuid>.json, where aa and bb are the first four hex digits of the
// uuid without hyphens. The uuid in the path is lower-cased.
func ShardRel(uuid string) (string, error) {
	if !ValidUUID(uuid) {
		return "", bizErr("invalid uuid '%s' (no shard path)", uuid)
	}
	lower := strings.ToLower(uuid)
	hex := strings.ReplaceAll(lower, "-", "")
	return fmt.Sprintf("items/%s/%s/%s.json", hex[0:2], hex[2:4], lower), nil
}

// ShardOK reports whether rel has the shard layout of the uuid it names. It returns
// that uuid (lower-cased) when the layout is right. Only the three-level path
// items/<aa>/<bb>/<uuid>.json qualifies; any other path yields ok false.
func ShardOK(rel string) (uuid string, ok bool) {
	parts := strings.Split(rel, "/")
	if len(parts) != 4 || parts[0] != "items" {
		return "", false
	}
	name := parts[3]
	if !strings.HasSuffix(name, ".json") {
		return "", false
	}
	u := strings.TrimSuffix(name, ".json")
	if !ValidUUID(u) {
		return "", false
	}
	want, err := ShardRel(u)
	if err != nil || want != path.Clean(rel) {
		return "", false
	}
	return strings.ToLower(u), true
}
