package backlog

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/axsh/tokotachi/internal/filelock"
	"github.com/axsh/tokotachi/pkg/branchpath"
)

func branchDBExists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if branchpath.IsLink(info) {
		return false, fmt.Errorf("path %s is a symbolic link or junction", path)
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("path %s is not a regular file", path)
	}
	return true, nil
}

// lockBranchStore serializes migration and initial creation of hierarchical stores.
func (o Ops) lockBranchStore(create bool) (func(), error) {
	noop := func() {}
	if !o.P.Hierarchical {
		return noop, nil
	}
	if err := o.checkBranchStorePaths(); err != nil {
		return noop, err
	}
	root := o.P.DataRoot
	if _, err := os.Stat(root); os.IsNotExist(err) {
		if !create {
			return noop, nil
		}
		if err := os.MkdirAll(root, 0o755); err != nil {
			return noop, bizErr("create backlog data directory: %v", err)
		}
	} else if err != nil {
		return noop, bizErr("inspect backlog data directory: %v", err)
	}

	lockPath := filepath.Join(root, ".branch-migration.lock")
	lock := filelock.New(lockPath)
	deadline := time.Now().Add(5 * time.Second)
	for {
		ok, err := lock.TryLock()
		if err != nil {
			return noop, bizErr("lock backlog data directory: %v", err)
		}
		if ok {
			return func() {
				if err := lock.Unlock(); err != nil {
					o.note("failed to release backlog lock %s: %v", lockPath, err)
				}
			}, nil
		}
		if time.Now().After(deadline) {
			return noop, bizErr("timed out waiting for backlog lock %s", lockPath)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (o Ops) checkBranchStorePaths() error {
	p := o.P
	if err := branchpath.Validate(p.Branch); err != nil {
		return bizErr("%v", err)
	}
	if err := branchpath.CheckPath(p.DataRoot, p.Branch+"/backlog.sqlite"); err != nil {
		return bizErr("%v", err)
	}
	rel, err := filepath.Rel(p.DataRoot, p.LegacyDBPath)
	if err != nil {
		return bizErr("resolve legacy backlog path: %v", err)
	}
	if err := branchpath.CheckPath(p.DataRoot, filepath.ToSlash(rel)); err != nil {
		return bizErr("%v", err)
	}
	parts := strings.Split(p.Branch, "/")
	for i := 1; i < len(parts); i++ {
		parent := filepath.Join(p.DataRoot, filepath.FromSlash(strings.Join(parts[:i], "/")), "backlog.sqlite")
		exists, err := branchDBExists(parent)
		if err != nil {
			return bizErr("%v", err)
		}
		if exists {
			return bizErr("backlog work store %s conflicts with parent work store %s", p.DBPath, parent)
		}
	}
	return nil
}

func readBranchDB(path string) (string, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return "", err
	}
	var branch string
	err = db.QueryRow("SELECT value FROM meta WHERE key = 'branch'").Scan(&branch)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return branch, err
}

// prepareBranchStore migrates a legacy flat store before the caller opens the database.
func (o Ops) prepareBranchStore() error {
	if !o.P.Hierarchical {
		return nil
	}
	p := o.P
	oldExists, err := branchDBExists(p.LegacyDBPath)
	if err != nil {
		return bizErr("cannot migrate backlog work store: %v", err)
	}
	newExists, err := branchDBExists(p.DBPath)
	if err != nil {
		return bizErr("%v", err)
	}
	if oldExists && newExists {
		return bizErr("both legacy and hierarchical backlog work stores exist: %s and %s; keep the correct one before retrying", p.LegacyDBPath, p.DBPath)
	}
	if newExists {
		branch, err := readBranchDB(p.DBPath)
		if err != nil {
			return bizErr("read backlog work store %s: %v", p.DBPath, err)
		}
		if branch != "" && branch != p.Branch {
			return bizErr("backlog work store %s belongs to branch %q, expected %q", p.DBPath, branch, p.Branch)
		}
		return nil
	}
	if !oldExists {
		return nil
	}

	if err := copyBranchDB(p.LegacyDBPath, p.DBPath, p.Branch); err != nil {
		return bizErr("failed to migrate backlog work store from %s to %s: %v", p.LegacyDBPath, p.DBPath, err)
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal", ""} {
		if err := os.Remove(p.LegacyDBPath + suffix); err != nil && !os.IsNotExist(err) {
			o.note("failed to remove legacy backlog file %s: %v", p.LegacyDBPath+suffix, err)
		}
	}
	_ = os.Remove(filepath.Dir(p.LegacyDBPath))
	o.note("backlog work store migrated from %s to %s", p.LegacyDBPath, p.DBPath)
	return nil
}

func copyBranchDB(oldPath, newPath, branch string) (err error) {
	src, err := sql.Open("sqlite", oldPath)
	if err != nil {
		return err
	}
	defer func() {
		if src != nil {
			src.Close()
		}
	}()
	src.SetMaxOpenConns(1)
	if _, err := src.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return err
	}
	var recorded string
	if err := src.QueryRow("SELECT value FROM meta WHERE key = 'branch'").Scan(&recorded); err != nil && err != sql.ErrNoRows {
		return err
	}
	if recorded != branch {
		return fmt.Errorf("legacy work store belongs to branch %q, expected %q", recorded, branch)
	}

	dir := filepath.Dir(newPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(dir, ".migrate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	tmp := filepath.Join(tmpDir, "backlog.sqlite")

	if _, err := src.Exec("VACUUM INTO ?", tmp); err != nil {
		return fmt.Errorf("copy database: %w", err)
	}
	if err := src.Close(); err != nil {
		return err
	}
	src = nil

	dst, err := sql.Open("sqlite", tmp)
	if err != nil {
		return err
	}
	var check string
	err = dst.QueryRow("PRAGMA quick_check").Scan(&check)
	closeErr := dst.Close()
	if err != nil {
		return fmt.Errorf("verify copied database: %w", err)
	}
	if closeErr != nil {
		return closeErr
	}
	if check != "ok" {
		return fmt.Errorf("verify copied database: %s", check)
	}
	copied, err := readBranchDB(tmp)
	if err != nil {
		return err
	}
	if copied != branch {
		return fmt.Errorf("copied work store belongs to branch %q, expected %q", copied, branch)
	}
	if exists, err := branchDBExists(newPath); err != nil {
		return err
	} else if exists {
		return fmt.Errorf("destination %s already exists", newPath)
	}
	return os.Rename(tmp, newPath)
}
