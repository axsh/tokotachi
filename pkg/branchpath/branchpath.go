// Package branchpath validates branch names used as filesystem paths.
package branchpath

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var windowsReserved = regexp.MustCompile(`^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$`)

// Validate checks that branch is a valid Git branch name and a safe relative path.
func Validate(branch string) error {
	invalid := func(reason string) error {
		return fmt.Errorf("invalid branch name %q: %s", branch, reason)
	}
	if branch == "" {
		return invalid("name is empty")
	}
	if branch == "@" {
		return invalid("name is reserved by Git")
	}
	if strings.HasPrefix(branch, "-") {
		return invalid("name starts with '-'")
	}
	if strings.Contains(branch, "..") {
		return invalid("name contains '..'")
	}
	if strings.Contains(branch, "@{") {
		return invalid("name contains '@{'")
	}
	for _, r := range branch {
		if r <= 0x20 || r == 0x7f {
			return invalid("name contains whitespace or a control character")
		}
		if strings.ContainsRune(`~^:?*[\<>"|`, r) {
			return invalid(fmt.Sprintf("name contains forbidden character %q", r))
		}
	}
	for _, part := range strings.Split(branch, "/") {
		if part == "" {
			return invalid("name contains an empty path component")
		}
		if strings.HasPrefix(part, ".") {
			return invalid("path component starts with '.'")
		}
		if strings.HasSuffix(part, ".") {
			return invalid("path component ends with '.'")
		}
		if strings.HasSuffix(part, ".lock") {
			return invalid("path component ends with '.lock'")
		}
		base, _, _ := strings.Cut(part, ".")
		if windowsReserved.MatchString(strings.ToUpper(base)) {
			return invalid("path component is a reserved Windows name")
		}
	}
	return nil
}

// IsLinkMode reports whether mode represents a symbolic link or a Windows junction.
func IsLinkMode(mode fs.FileMode) bool {
	return mode&(fs.ModeSymlink|fs.ModeIrregular) != 0
}

// IsLink reports whether info represents a symbolic link or a Windows junction.
func IsLink(info os.FileInfo) bool {
	return IsLinkMode(info.Mode())
}

// CheckPath rejects symbolic links and junctions below root along branch.
func CheckPath(root, branch string) error {
	current := root
	for _, part := range strings.Split(branch, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			// A parent component may be a regular file; the caller reports that conflict.
			if parent, pErr := os.Lstat(filepath.Dir(current)); pErr == nil && !parent.IsDir() {
				return nil
			}
			return fmt.Errorf("failed to inspect path %s: %w", current, err)
		}
		if IsLink(info) {
			return fmt.Errorf("path %s is a symbolic link or junction", current)
		}
	}
	return nil
}

// CheckBranch validates branch and both its worktree and state file paths.
func CheckBranch(repoRoot, branch string) error {
	if err := Validate(branch); err != nil {
		return err
	}
	root := filepath.Join(repoRoot, "work")
	if err := CheckPath(root, branch); err != nil {
		return err
	}
	return CheckPath(root, branch+".state.yaml")
}
