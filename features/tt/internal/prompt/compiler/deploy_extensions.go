package compiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/axsh/tokotachi/features/tt/internal/prompt/manifest"
)

// cleanExtensionOrphans removes previously deployed extension artifacts whose
// namespaced names contain a dot and are no longer emitted. code_content
// outputs use kebab-case IDs without dots and are left in place.
func cleanExtensionOrphans(deployRoot, targetID string, result *CompileResult) error {
	if result == nil || result.Resolved == nil || result.EmitResult == nil {
		return nil
	}
	emitted := result.EmitResult.EmittedFiles
	if emitted == nil {
		emitted = map[string]bool{}
	}

	dirs := extensionTargetDirs(deployRoot, targetID, result.Resolved)
	for _, dir := range dirs.skills {
		if err := cleanDottedSkillDirs(dir, emitted); err != nil {
			return err
		}
	}
	for _, dir := range dirs.rules {
		if err := cleanDottedFiles(dir, emitted); err != nil {
			return err
		}
	}
	for _, dir := range dirs.workflows {
		if err := cleanDottedFiles(dir, emitted); err != nil {
			return err
		}
	}
	return nil
}

type extensionDirs struct {
	rules     []string
	skills    []string
	workflows []string
}

func extensionTargetDirs(deployRoot, targetID string, resolved *manifest.ResolvedManifest) extensionDirs {
	var dirs extensionDirs
	for _, target := range resolved.Entities["target"] {
		if target.ID != targetID {
			continue
		}
		paths, _ := target.Raw["paths"].(map[string]any)
		if r, ok := paths["rules"].(string); ok && r != "" {
			dirs.rules = append(dirs.rules, filepath.Join(deployRoot, r))
		}
		if s, ok := paths["skills"].(string); ok && s != "" {
			dirs.skills = append(dirs.skills, filepath.Join(deployRoot, s))
		}
		if w, ok := paths["workflows"].(string); ok && w != "" {
			dirs.workflows = append(dirs.workflows, filepath.Join(deployRoot, w))
		}
	}
	return dirs
}

func cleanDottedSkillDirs(skillsDir string, emitted map[string]bool) error {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to read skills dir %s: %w", skillsDir, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.Contains(entry.Name(), ".") {
			continue
		}
		skillDir := filepath.Join(skillsDir, entry.Name())
		keep := false
		_ = filepath.Walk(skillDir, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil || info.IsDir() {
				return walkErr
			}
			if emitted[filepath.Clean(path)] {
				keep = true
			}
			return nil
		})
		if keep {
			continue
		}
		if err := os.RemoveAll(skillDir); err != nil {
			return fmt.Errorf("failed to remove extension skill %s: %w", skillDir, err)
		}
	}
	return nil
}

func cleanDottedFiles(dir string, emitted map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to read dir %s: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if !strings.Contains(stem, ".") {
			continue
		}
		path := filepath.Clean(filepath.Join(dir, name))
		if emitted[path] {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("failed to remove extension output %s: %w", path, err)
		}
	}
	return nil
}
