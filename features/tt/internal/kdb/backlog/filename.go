package backlog

import (
	"regexp"
	"strings"
)

// MaxFileNameLen is the longest file_name (without ".json") in characters.
const MaxFileNameLen = 128

var fileNameRE = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// reservedFileNames are Windows device names (compared lower-cased, before the first dot).
var reservedFileNames = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// CheckFileName returns a usage error (exit 2) unless s is a valid file_name.
// A valid name is 1 to MaxFileNameLen ASCII letters, digits, dots, underscores
// or hyphens, does not start or end with a dot, and is not a Windows device name.
func CheckFileName(s string) error {
	bad := func(reason string) error {
		return usageErr("invalid file_name '%s' (%s)", s, reason)
	}
	switch {
	case s == "":
		return bad("must not be empty")
	case !fileNameRE.MatchString(s):
		return bad("allowed: ASCII letters, digits, dot, underscore, hyphen")
	case len(s) > MaxFileNameLen: // ASCII only, so bytes equal characters
		return bad("at most 128 characters")
	case strings.HasPrefix(s, ".") || strings.HasSuffix(s, "."):
		return bad("must not start or end with a dot")
	}
	stem, _, _ := strings.Cut(strings.ToLower(s), ".")
	if reservedFileNames[stem] {
		return bad("reserved device name")
	}
	return nil
}

// FileNameKey is the case-insensitive comparison key of a file_name.
func FileNameKey(s string) string { return strings.ToLower(s) }

// RecordFileName returns the corpus file name of a file_name ("<file_name>.json").
func RecordFileName(fileName string) string { return fileName + ".json" }
