package paths

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/axsh/tokotachi/features/tt/internal/kdb/registry"
)

func TestResolveWorkspace_Priority(t *testing.T) {
	flagDir := t.TempDir()
	envDir := t.TempDir()
	blDir := t.TempDir()

	t.Setenv("TT_WORKSPACE", envDir)
	t.Setenv("BL_ROOT", blDir)

	got, err := ResolveWorkspace(flagDir)
	require.NoError(t, err)
	assert.Equal(t, flagDir, got)

	got, err = ResolveWorkspace("")
	require.NoError(t, err)
	assert.Equal(t, envDir, got)

	t.Setenv("TT_WORKSPACE", "")
	got, err = ResolveWorkspace("")
	require.NoError(t, err)
	assert.Equal(t, blDir, got)

	t.Setenv("BL_ROOT", "")
	got, err = ResolveWorkspace("")
	require.NoError(t, err)
	assert.NotEmpty(t, got)
}

func TestKdbRoot_Priority(t *testing.T) {
	t.Setenv("KDB_ROOT", "")
	assert.Equal(t, DefaultKdbRoot, ResolveKdbRoot(""))
	assert.Equal(t, "other/kdb", ResolveKdbRoot("other/kdb/"))
	t.Setenv("KDB_ROOT", "env/kdb")
	assert.Equal(t, "env/kdb", ResolveKdbRoot(""))
	assert.Equal(t, "flag/kdb", ResolveKdbRoot("flag/kdb"))
}

func TestRegistryPath_Priority(t *testing.T) {
	t.Setenv("KDB_REGISTRY", "")
	t.Setenv("KDB_ROOT", "")
	ws := filepath.Join("a", "ws")
	assert.Equal(t, filepath.Join(ws, "shared", "kdb", "registry.yaml"), RegistryPath(ws, "", ""))

	t.Setenv("KDB_REGISTRY", "env.yaml")
	assert.Equal(t, "env.yaml", RegistryPath(ws, "", ""))
	assert.Equal(t, "flag.yaml", RegistryPath(ws, "flag.yaml", "ignored"))
}

func TestRegistryPath_UsesKdbRoot(t *testing.T) {
	t.Setenv("KDB_REGISTRY", "")
	ws := filepath.Join("a", "ws")
	assert.Equal(t, filepath.Join(ws, "other", "kdb", "registry.yaml"), RegistryPath(ws, "", "other/kdb"))
}

func TestBuiltinBacklogEntry(t *testing.T) {
	e := BuiltinBacklogEntry("")
	assert.Equal(t, "backlog", e.ID)
	assert.Equal(t, "shared/kdb/backlog", e.ModulePath)
	assert.Equal(t, "shared/kdb/backlog/corpus", e.CorpusPath)
	assert.Equal(t, "tt kdb backlog status", e.StatusCmd)
	assert.Equal(t, "tt kdb backlog pack", e.PackCmd)
	assert.Empty(t, e.DistillCmd, "distill, dump and merge were removed from the builtin backlog")
	assert.Empty(t, e.DumpCmd)
	assert.Empty(t, e.MergeCmd)

	e2 := BuiltinBacklogEntry("other/kdb")
	assert.Equal(t, "other/kdb/backlog", e2.ModulePath)
	assert.Equal(t, "other/kdb/backlog/corpus", e2.CorpusPath)
}

func TestForEntry_FeaturesLayout(t *testing.T) {
	ws := t.TempDir()
	e := registry.Entry{ID: "backlog", ModulePath: "features/backlog", CorpusPath: "features/backlog/corpus"}
	p, err := ForEntry(ResolveInput{Workspace: ws, Branch: "main", Today: "2026-01-02"}, e)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(ws, "features", "backlog", "corpus"), p.CorpusDir)
	assert.Equal(t, filepath.Join(ws, "features", "backlog", "data", BranchID("main")), p.DataDir)
	assert.Equal(t, filepath.Join(ws, "features", "backlog", "data", BranchID("main"), "backlog.sqlite"), p.DBPath)
	assert.Equal(t, "main", p.Branch)
	assert.Equal(t, "2026-01-02", p.Today)
}

func TestForEntry_SharedLayoutIsPerBranch(t *testing.T) {
	ws := t.TempDir()
	e := BuiltinBacklogEntry("")
	pMain, err := ForEntry(ResolveInput{Workspace: ws, Branch: "main"}, e)
	require.NoError(t, err)
	pFeature, err := ForEntry(ResolveInput{Workspace: ws, Branch: "feature/x"}, e)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(ws, "shared", "kdb", "backlog", "corpus"), pMain.CorpusDir)
	assert.Equal(t, filepath.Join(ws, "shared", "kdb", "backlog", "data", BranchID("main")), pMain.DataDir)
	assert.Equal(t, filepath.Join(ws, "shared", "kdb", "backlog", "data", BranchID("main"), "backlog.sqlite"), pMain.DBPath)
	assert.NotEqual(t, pMain.DataDir, pFeature.DataDir, "each branch must have its own work store")
}

func TestForEntry_BranchFromGitWhenUnset(t *testing.T) {
	ws := t.TempDir()
	e := BuiltinBacklogEntry("")
	_, err := ForEntry(ResolveInput{Workspace: ws}, e)
	require.Error(t, err, "a non-git workspace without BL_BRANCH cannot derive the work store")
}

func TestForEntry_DataDirOverrideNeedsNoBranch(t *testing.T) {
	ws := t.TempDir()
	e := BuiltinBacklogEntry("")
	p, err := ForEntry(ResolveInput{Workspace: ws, DataDir: filepath.Join(ws, "d")}, e)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(ws, "d"), p.DataDir)
	assert.Empty(t, p.Branch)
}

func TestForEntry_ScriptsLayout(t *testing.T) {
	ws := t.TempDir()
	e := registry.Entry{ID: "backlog", ModulePath: "scripts/kdb/backlog", CorpusPath: "scripts/kdb/backlog/corpus"}
	p, err := ForEntry(ResolveInput{Workspace: ws, Branch: "main"}, e)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(ws, "scripts", "kdb", "backlog", "data", BranchID("main")), p.DataDir)
	assert.Equal(t, filepath.Join(filepath.Dir(p.CorpusDir), "data", BranchID("main")), p.DataDir)
	assert.Regexp(t, `^\d{4}-\d{2}-\d{2}$`, p.Today)
}

func TestForEntry_Overrides(t *testing.T) {
	ws := t.TempDir()
	other := t.TempDir()
	e := registry.Entry{ID: "backlog", ModulePath: "features/backlog", CorpusPath: "features/backlog/corpus"}
	p, err := ForEntry(ResolveInput{
		Workspace: ws,
		Branch:    "main",
		DataDir:   filepath.Join(other, "d"),
		DBPath:    filepath.Join(other, "x.sqlite"),
		CorpusDir: filepath.Join(other, "c"),
	}, e)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(other, "d"), p.DataDir)
	assert.Equal(t, filepath.Join(other, "x.sqlite"), p.DBPath)
	assert.Equal(t, filepath.Join(other, "c"), p.CorpusDir)
}

func TestForEntry_NonBacklogHasNoDBPath(t *testing.T) {
	ws := t.TempDir()
	e := registry.Entry{ID: "designdb", ModulePath: "features/designdb", CorpusPath: "features/designdb/corpus"}
	p, err := ForEntry(ResolveInput{Workspace: ws}, e)
	require.NoError(t, err)
	assert.Empty(t, p.DBPath)
}

func TestInputFromEnv(t *testing.T) {
	t.Setenv("BL_DATA_DIR", "dd")
	t.Setenv("BL_TODAY", "2026-05-05")
	t.Setenv("BL_BRANCH", "feature/a")
	t.Setenv("KDB_ROOT", "custom/kdb")
	in := InputFromEnv("ws", "reg", "flag/kdb")
	assert.Equal(t, "dd", in.DataDir)
	assert.Equal(t, "feature/a", in.Branch)
	assert.Equal(t, "2026-05-05", in.Today)
	assert.Equal(t, "ws", in.Workspace)
	assert.Equal(t, "flag/kdb", in.KdbRoot)
}
