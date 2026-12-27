package emitter

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/axsh/tokotachi/pkg/branchpath"
)

// BranchSkill represents a skill file discovered in branches/*/skills/.
type BranchSkill struct {
	// ID is the skill directory name (e.g., "__far-knowledge-error-handling")
	ID string
	// Path is the absolute path to the SKILL.md file
	Path string
	// Content is the raw content of the SKILL.md file
	Content string
	// BranchID is the branch directory name where this skill was found
	BranchID string
}

// ScanBranchSkills scans {prompts-dir}/memory/branches/*/skills/ directories
// for far-knowledge skills and returns them as BranchSkill entries.
// Skills are identified by having a SKILL.md file in a subdirectory.
func ScanBranchSkills(rootDir, promptsDir string) ([]BranchSkill, error) {
	if promptsDir == "" {
		promptsDir = "prompts"
	}
	branchesDir := filepath.Join(rootDir, promptsDir, "memory", "branches")

	if _, err := os.Stat(branchesDir); os.IsNotExist(err) {
		return nil, nil
	}

	if _, err := os.ReadDir(branchesDir); err != nil {
		return nil, fmt.Errorf("failed to read branches directory: %w", err)
	}

	var skills []BranchSkill
	skillDirs := make(map[string]bool)

	err := filepath.WalkDir(branchesDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == branchesDir {
				return err
			}
			return nil
		}
		if path == branchesDir {
			return nil
		}
		if branchpath.IsLinkMode(d.Type()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if skillDirs[path] {
			return nil
		}
		// Do not treat the contents of a skill itself as branch packages.
		if skillDirs[filepath.Dir(path)] {
			if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err == nil {
				return filepath.SkipDir
			}
		}

		rel, err := filepath.Rel(branchesDir, path)
		if err != nil {
			return err
		}
		branchID := filepath.ToSlash(rel)
		depth := strings.Count(branchID, "/") + 1
		if depth == 2 || (depth >= 3 && !strings.HasPrefix(d.Name(), "BR-")) {
			return nil
		}

		skillsDir := filepath.Join(path, "skills")
		info, err := os.Lstat(skillsDir)
		if err != nil || !info.IsDir() || branchpath.IsLink(info) {
			return nil
		}
		skillEntries, err := os.ReadDir(skillsDir)
		if err != nil {
			return nil // skip unreadable dirs
		}
		skillDirs[skillsDir] = true

		for _, skillEntry := range skillEntries {
			if !skillEntry.IsDir() {
				continue
			}
			skillMDPath := filepath.Join(skillsDir, skillEntry.Name(), "SKILL.md")
			content, err := os.ReadFile(skillMDPath)
			if err != nil {
				continue // skip skills without SKILL.md
			}
			skills = append(skills, BranchSkill{
				ID:       skillEntry.Name(),
				Path:     skillMDPath,
				Content:  string(content),
				BranchID: branchID,
			})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to read branches directory: %w", err)
	}

	return skills, nil
}

// EmitBranchSkills writes branch skills to the skills directory.
// It copies every file under the source skill directory into skillsDir/<skill-id>/.
func EmitBranchSkills(branchSkills []BranchSkill, skillsDir string, opts EmitOptions) (map[string]bool, error) {
	emitted := make(map[string]bool)

	for _, skill := range branchSkills {
		srcDir := filepath.Dir(skill.Path)
		dstDir := filepath.Join(skillsDir, skill.ID)

		err := filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(srcDir, path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			// Normalize text line endings for SKILL.md; leave other files as-is
			if strings.EqualFold(info.Name(), "SKILL.md") {
				content := strings.ReplaceAll(string(data), "\r\n", "\n")
				data = []byte(content)
			}
			outPath := filepath.Join(dstDir, rel)
			if err := writeBytesWithMode(outPath, data, opts.Mode); err != nil {
				return fmt.Errorf("failed to write branch skill file %s: %w", rel, err)
			}
			emitted[filepath.Clean(outPath)] = true
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("failed to emit branch skill %s: %w", skill.ID, err)
		}
	}

	return emitted, nil
}
