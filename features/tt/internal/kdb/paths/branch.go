package paths

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"strings"
)

// maxBranchSlug is the longest slug kept in a branch folder name.
const maxBranchSlug = 64

// BranchID converts a branch name into the work-store folder name.
// Every byte outside [A-Za-z0-9._-] becomes '-' (so non-ASCII text becomes hyphens
// too), a leading '.' becomes '-', the slug is cut to 64 bytes, and "-" plus the first
// 8 hex digits of SHA-256(name) is appended. The hash is always appended, so two names
// that map to the same slug still get different folders.
func BranchID(name string) string {
	b := []byte(name)
	for i, c := range b {
		if !isBranchSlugByte(c) {
			b[i] = '-'
		}
	}
	if len(b) > 0 && b[0] == '.' {
		b[0] = '-'
	}
	slug := string(b)
	if len(slug) > maxBranchSlug {
		slug = slug[:maxBranchSlug]
	}
	return slug + "-" + nameHash8(name)
}

func isBranchSlugByte(c byte) bool {
	switch {
	case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		return true
	}
	return c == '.' || c == '_' || c == '-'
}

func nameHash8(name string) string {
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:])[:8]
}

// CurrentBranch returns the git branch checked out in ws. A detached HEAD yields
// "detached-<short commit>". It fails when ws is not a git work tree.
func CurrentBranch(ws string) (string, error) {
	name, err := gitOutput(ws, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", fmt.Errorf("resolve git branch in %s: %w", ws, err)
	}
	if name != "HEAD" {
		return name, nil
	}
	short, err := gitOutput(ws, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", fmt.Errorf("resolve detached HEAD in %s: %w", ws, err)
	}
	return "detached-" + short, nil
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
