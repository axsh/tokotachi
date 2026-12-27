// Package paths resolves workspace, registry, and per-KDB filesystem locations.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/axsh/tokotachi/features/tt/internal/kdb/registry"
	"github.com/axsh/tokotachi/pkg/branchpath"
)

// DefaultKdbRoot is the workspace-relative directory that holds registry.yaml
// and per-KDB modules when no --kdb-root / KDB_ROOT override is set.
const DefaultKdbRoot = "shared/kdb"

// BuiltinID is the id of the builtin backlog knowledge DB. Only this KDB has a
// branch-specific work store (data/<branch-id>/).
const BuiltinID = "backlog"

// ResolveInput carries explicit overrides (flags / BL_* environment values).
type ResolveInput struct {
	Workspace string // flag / TT_WORKSPACE / BL_ROOT / cwd
	Registry  string // flag / KDB_REGISTRY / {workspace}/{kdb-root}/registry.yaml
	KdbRoot   string // flag / KDB_ROOT / DefaultKdbRoot
	// Backlog overrides (BL_*):
	DataDir, DBPath, CorpusDir string
	Branch                     string // BL_BRANCH: git branch name; empty -> the checked-out branch
	Today                      string // BL_TODAY YYYY-MM-DD; empty -> UTC today
}

// Paths holds resolved absolute locations for one KDB.
type Paths struct {
	Workspace    string
	RegistryFile string
	Entry        registry.Entry
	ModuleDir    string
	CorpusDir    string
	// DataDir is the work-store folder. For backlog it is data/<branch-id>/, so
	// each branch has its own store and stores never mix.
	DataDir string
	DBPath  string
	// Branch is the original (unconverted) branch name the work store belongs to.
	Branch string
	Today  string
	// DataRoot is the directory containing all default backlog work stores.
	DataRoot string
	// LegacyDBPath is the former flat work store of a hierarchical branch.
	LegacyDBPath string
	// Hierarchical reports that the default work store follows the branch hierarchy.
	Hierarchical bool
}

// ResolveWorkspace returns an absolute workspace root.
// Priority: flag > TT_WORKSPACE > BL_ROOT > cwd.
func ResolveWorkspace(flagWorkspace string) (string, error) {
	candidates := []string{flagWorkspace, os.Getenv("TT_WORKSPACE"), os.Getenv("BL_ROOT")}
	for _, c := range candidates {
		if c != "" {
			return filepath.Abs(c)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve workspace: %w", err)
	}
	return wd, nil
}

// ResolveKdbRoot returns the workspace-relative KDB root directory.
// Priority: flag > KDB_ROOT > DefaultKdbRoot.
func ResolveKdbRoot(flagKdbRoot string) string {
	root := flagKdbRoot
	if root == "" {
		root = os.Getenv("KDB_ROOT")
	}
	if root == "" {
		root = DefaultKdbRoot
	}
	root = filepath.ToSlash(filepath.Clean(root))
	root = strings.TrimPrefix(root, "./")
	return strings.TrimSuffix(root, "/")
}

// RegistryPath returns the registry file path.
// Priority: flag > KDB_REGISTRY > {workspace}/{kdbRoot}/registry.yaml.
func RegistryPath(workspace, flagRegistry, kdbRoot string) string {
	if flagRegistry != "" {
		return flagRegistry
	}
	if env := os.Getenv("KDB_REGISTRY"); env != "" {
		return env
	}
	return filepath.Join(workspace, filepath.FromSlash(ResolveKdbRoot(kdbRoot)), "registry.yaml")
}

// BuiltinBacklogEntry returns the built-in backlog registry entry for kdbRoot.
// The built-in KDB is synchronized by pack alone (the write-back of the work store).
func BuiltinBacklogEntry(kdbRoot string) registry.Entry {
	root := ResolveKdbRoot(kdbRoot)
	module := root + "/backlog"
	return registry.Entry{
		ID:         BuiltinID,
		ModulePath: module,
		CorpusPath: module + "/corpus",
		StatusCmd:  "tt kdb backlog status",
		PackCmd:    "tt kdb backlog pack",
	}
}

// ForEntry resolves all paths for a registry entry.
// For backlog the work store is shared/kdb/backlog/data/<branch-id>/ and the branch
// is in.Branch, or the checked-out git branch when in.Branch is empty. When the
// work store folder is overridden (BL_DATA_DIR), the branch is only recorded, so a
// missing git branch is not an error in that case.
func ForEntry(in ResolveInput, e registry.Entry) (Paths, error) {
	ws, err := ResolveWorkspace(in.Workspace)
	if err != nil {
		return Paths{}, err
	}
	p := Paths{
		Workspace:    ws,
		RegistryFile: RegistryPath(ws, in.Registry, in.KdbRoot),
		Entry:        e,
	}
	if e.ModulePath != "" {
		p.ModuleDir = filepath.Join(ws, filepath.FromSlash(e.ModulePath))
	}

	if in.CorpusDir != "" {
		p.CorpusDir = absFrom(ws, in.CorpusDir)
	} else if e.CorpusPath != "" {
		p.CorpusDir = filepath.Join(ws, filepath.FromSlash(e.CorpusPath))
	}

	if e.ID == BuiltinID {
		if err := p.resolveBranch(in, ws); err != nil {
			return Paths{}, err
		}
	}

	switch {
	case in.DataDir != "":
		p.DataDir = absFrom(ws, in.DataDir)
	case e.ID == BuiltinID && p.CorpusDir != "":
		p.DataRoot = filepath.Join(filepath.Dir(p.CorpusDir), "data")
		if strings.Contains(p.Branch, "/") && in.DBPath == "" {
			p.DataDir = filepath.Join(p.DataRoot, filepath.FromSlash(p.Branch))
			p.LegacyDBPath = filepath.Join(p.DataRoot, BranchID(p.Branch), "backlog.sqlite")
			p.Hierarchical = true
		} else {
			p.DataDir = filepath.Join(p.DataRoot, BranchID(p.Branch))
		}
	case p.CorpusDir != "":
		p.DataDir = filepath.Join(filepath.Dir(p.CorpusDir), "data")
	case p.ModuleDir != "":
		p.DataDir = filepath.Join(p.ModuleDir, "data")
	}

	if in.DBPath != "" {
		p.DBPath = absFrom(ws, in.DBPath)
	} else if e.ID == BuiltinID && p.DataDir != "" {
		p.DBPath = filepath.Join(p.DataDir, "backlog.sqlite")
	}

	p.Today = in.Today
	if p.Today == "" {
		p.Today = time.Now().UTC().Format("2006-01-02")
	}
	return p, nil
}

// resolveBranch sets p.Branch from in.Branch or the checked-out git branch.
// A failure is fatal only when the work-store folder must be derived from the branch.
func (p *Paths) resolveBranch(in ResolveInput, ws string) error {
	if in.Branch != "" {
		if err := branchpath.Validate(in.Branch); err != nil {
			return err
		}
		p.Branch = in.Branch
		return nil
	}
	name, err := CurrentBranch(ws)
	if err != nil {
		if in.DataDir != "" {
			return nil
		}
		return fmt.Errorf("the backlog work store is per git branch, but the branch cannot be resolved (set BL_BRANCH or run inside a git work tree): %w", err)
	}
	if err := branchpath.Validate(name); err != nil {
		return err
	}
	p.Branch = name
	return nil
}

// InputFromEnv builds a ResolveInput from the BL_* / KDB_* environment variables,
// layered under explicit flag values.
func InputFromEnv(workspace, registryFile, kdbRoot string) ResolveInput {
	return ResolveInput{
		Workspace: workspace,
		Registry:  registryFile,
		KdbRoot:   kdbRoot,
		DataDir:   os.Getenv("BL_DATA_DIR"),
		DBPath:    os.Getenv("BL_DB_PATH"),
		CorpusDir: os.Getenv("BL_CORPUS_DIR"),
		Branch:    os.Getenv("BL_BRANCH"),
		Today:     os.Getenv("BL_TODAY"),
	}
}

func absFrom(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}
