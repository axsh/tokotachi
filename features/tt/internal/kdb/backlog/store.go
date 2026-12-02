package backlog

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no sqlite3 CLI, no cgo)
)

//go:embed schema.sql
var schemaSQL string

// Schema returns the embedded schema.sql text.
func Schema() string { return schemaSQL }

// Store is the SQLite cache of backlog items.
type Store struct {
	db   *sql.DB
	path string
}

// Open opens (creating if needed) the SQLite cache at dbPath, migrates an older
// database (adds file_name) and applies the embedded schema.
func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, bizErr("create database directory: %v", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, bizErr("open database %s: %v", dbPath, err)
	}
	// One connection keeps transactions simple and avoids lock contention.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		db.Close()
		return nil, bizErr("configure database: %v", err)
	}
	// The migration runs first: the unique file_name index of schema.sql needs the column.
	if err := migrateSchema(db); err != nil {
		db.Close()
		return nil, bizErr("failed to migrate the database: %v", err)
	}
	if _, err := db.Exec(schemaSQL); err != nil {
		db.Close()
		return nil, bizErr("failed to apply schema.sql: %v", err)
	}
	return &Store{db: db, path: dbPath}, nil
}

// migrateSchema upgrades a database created before file_name existed: it adds the
// column and gives every old row its uuid as file_name. A new database (no items
// table yet) and an already migrated one are left alone.
func migrateSchema(db *sql.DB) error {
	rows, err := db.Query("PRAGMA table_info(items)")
	if err != nil {
		return err
	}
	tableExists, hasFileName := false, false
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		tableExists = true
		if name == "file_name" {
			hasFileName = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if !tableExists || hasFileName {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if _, err := tx.Exec("ALTER TABLE items ADD COLUMN file_name TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE items SET file_name = uuid WHERE file_name = ''"); err != nil {
		return err
	}
	return tx.Commit()
}

// Path returns the database file path.
func (s *Store) Path() string { return s.path }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

var (
	colList      = strings.Join(Columns, ", ")
	placeholders = strings.TrimSuffix(strings.Repeat("?, ", len(Columns)), ", ")
)

// itemValues returns column values in Columns order (state_date as "" when nil).
func itemValues(it Item) []string {
	sd := ""
	if it.StateDate != nil {
		sd = *it.StateDate
	}
	return []string{
		it.Phase, it.Branch, it.LocalID, it.Slug, it.Title, it.State, sd, it.Kind,
		it.AskTo, it.Due, it.Origin, it.Decision, it.Problem, it.CurrentHandling, it.Options,
		it.Questions, it.AfterDecision, it.History, it.CreatedAt, it.UpdatedAt, it.UUID, it.FileName,
	}
}

func itemArgs(it Item) []any {
	vals := itemValues(it)
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	if it.StateDate == nil {
		args[6] = nil // state_date is the 7th column
	}
	return args
}

type rowScanner interface{ Scan(dest ...any) error }

func scanItem(r rowScanner) (Item, error) {
	var it Item
	var stateDate sql.NullString
	err := r.Scan(&it.Phase, &it.Branch, &it.LocalID, &it.Slug, &it.Title, &it.State, &stateDate,
		&it.Kind, &it.AskTo, &it.Due, &it.Origin, &it.Decision, &it.Problem, &it.CurrentHandling,
		&it.Options, &it.Questions, &it.AfterDecision, &it.History, &it.CreatedAt, &it.UpdatedAt, &it.UUID,
		&it.FileName)
	if err != nil {
		return Item{}, err
	}
	if stateDate.Valid {
		v := stateDate.String
		it.StateDate = &v
	}
	return it, nil
}

// Insert adds a new item; a key or uuid clash yields a UNIQUE constraint error.
func (s *Store) Insert(it Item) error {
	_, err := s.db.Exec("INSERT INTO items ("+colList+") VALUES ("+placeholders+")", itemArgs(it)...)
	return err
}

// Upsert inserts or replaces by primary key (INSERT OR REPLACE).
func (s *Store) Upsert(it Item) error {
	_, err := s.db.Exec("INSERT OR REPLACE INTO items ("+colList+") VALUES ("+placeholders+")", itemArgs(it)...)
	return err
}

// Update rewrites every non-key column of the row identified by its logical key.
func (s *Store) Update(it Item) error {
	args := itemArgs(it)
	set := make([]string, 0, len(Columns))
	setArgs := make([]any, 0, len(Columns)+3)
	for i, c := range Columns {
		if c == "phase" || c == "branch" || c == "local_id" {
			continue
		}
		set = append(set, c+" = ?")
		setArgs = append(setArgs, args[i])
	}
	setArgs = append(setArgs, it.Phase, it.Branch, it.LocalID)
	res, err := s.db.Exec("UPDATE items SET "+strings.Join(set, ", ")+" WHERE phase = ? AND branch = ? AND local_id = ?", setArgs...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// GetByKey returns the item with the logical key, if any.
func (s *Store) GetByKey(phase, branch, id string) (Item, bool, error) {
	row := s.db.QueryRow("SELECT "+colList+" FROM items WHERE phase = ? AND branch = ? AND local_id = ?", phase, branch, id)
	it, err := scanItem(row)
	if err == sql.ErrNoRows {
		return Item{}, false, nil
	}
	return it, err == nil, err
}

// GetByUUID returns the item with the uuid, if any.
func (s *Store) GetByUUID(uuid string) (Item, bool, error) {
	row := s.db.QueryRow("SELECT "+colList+" FROM items WHERE uuid = ?", uuid)
	it, err := scanItem(row)
	if err == sql.ErrNoRows {
		return Item{}, false, nil
	}
	return it, err == nil, err
}

// GetByFileName returns the item whose file_name equals name ignoring case, if any.
func (s *Store) GetByFileName(name string) (Item, bool, error) {
	row := s.db.QueryRow("SELECT "+colList+" FROM items WHERE file_name = ? COLLATE NOCASE", name)
	it, err := scanItem(row)
	if err == sql.ErrNoRows {
		return Item{}, false, nil
	}
	return it, err == nil, err
}

// ListAll returns every item in display order: created_at, then file_name
// (ignoring case), then uuid.
func (s *Store) ListAll() ([]Item, error) {
	rows, err := s.db.Query("SELECT " + colList +
		" FROM items ORDER BY created_at, file_name COLLATE NOCASE, LOWER(uuid)")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// Count returns the number of rows.
func (s *Store) Count() (int, error) {
	var n int
	err := s.db.QueryRow("SELECT COUNT(*) FROM items").Scan(&n)
	return n, err
}

// NextLocalID returns the next free zero-padded (%03d) id within phase/branch.
func (s *Store) NextLocalID(phase, branch string) (string, error) {
	var n int
	err := s.db.QueryRow(
		"SELECT COALESCE(MAX(CAST(local_id AS INTEGER)), -1) + 1 FROM items WHERE phase = ? AND branch = ?",
		phase, branch).Scan(&n)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%03d", n), nil
}

// ReplaceAll deletes every row and inserts items in one transaction; on any
// error the transaction is rolled back and the cache is unchanged.
func (s *Store) ReplaceAll(items []Item) error {
	return s.inTx(true, items)
}

// ReplaceRecords replaces every row with recs. The table primary key is not part
// of a record, so local_id is assigned here (AssignLocalIDs).
func (s *Store) ReplaceRecords(recs []Record) error {
	return s.ReplaceAll(AssignLocalIDs(recs))
}

// UpsertAll inserts or replaces items in one transaction.
func (s *Store) UpsertAll(items []Item) error {
	return s.inTx(false, items)
}

func (s *Store) inTx(deleteFirst bool, items []Item) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if deleteFirst {
		if _, err := tx.Exec("DELETE FROM items"); err != nil {
			return err
		}
	}
	verb := "INSERT"
	if !deleteFirst {
		verb = "INSERT OR REPLACE"
	}
	stmt, err := tx.Prepare(verb + " INTO items (" + colList + ") VALUES (" + placeholders + ")")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, it := range SortItems(items) {
		if _, err := stmt.Exec(itemArgs(it)...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ImportRecords replaces the whole work store with recs, in one transaction. It
// assigns the table positions (AssignLocalIDs), stores the base (uuid to RecordHash of
// recs), and records the branch name, the corpus content hash and imported=1. On
// any error nothing changes, so a failed import leaves the store un-imported.
func (s *Store) ImportRecords(recs []Record, branch, corpusHash string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	for _, table := range []string{"items", "base", "meta"} {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return err
		}
	}
	stmt, err := tx.Prepare("INSERT INTO items (" + colList + ") VALUES (" + placeholders + ")")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, it := range SortItems(AssignLocalIDs(recs)) {
		if _, err := stmt.Exec(itemArgs(it)...); err != nil {
			return err
		}
	}
	if err := insertBase(tx, recordHashes(recs)); err != nil {
		return err
	}
	for k, v := range map[string]string{"branch": branch, "corpus_hash": corpusHash, "imported": "1"} {
		if _, err := tx.Exec("INSERT INTO meta (key, value) VALUES (?, ?)", k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Imported reports whether the work store completed an import (meta imported=1).
// A store that was only created, or whose import failed, is not imported.
func (s *Store) Imported() (bool, error) {
	v, err := s.Meta("imported")
	return v == "1", err
}

// Meta returns the value stored under key in the meta table, "" when absent.
func (s *Store) Meta(key string) (string, error) {
	var v string
	err := s.db.QueryRow("SELECT value FROM meta WHERE key = ?", key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

// BaseHashes returns the base table: uuid (lower-cased) to the content hash the
// record had when it was imported or last written back.
func (s *Store) BaseHashes() (map[string]string, error) {
	rows, err := s.db.Query("SELECT uuid, hash FROM base")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var u, h string
		if err := rows.Scan(&u, &h); err != nil {
			return nil, err
		}
		out[u] = h
	}
	return out, rows.Err()
}

// SetBase replaces the base table with hashes, in one transaction. It is called
// after a successful write-back, so the next write-back compares against the state
// the corpus now holds.
func (s *Store) SetBase(hashes map[string]string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if _, err := tx.Exec("DELETE FROM base"); err != nil {
		return err
	}
	if err := insertBase(tx, hashes); err != nil {
		return err
	}
	return tx.Commit()
}

// insertBase writes hashes into the base table; keys are lower-cased uuids.
func insertBase(tx *sql.Tx, hashes map[string]string) error {
	for u, h := range hashes {
		if _, err := tx.Exec("INSERT INTO base (uuid, hash) VALUES (?, ?)", strings.ToLower(u), h); err != nil {
			return err
		}
	}
	return nil
}

// recordHashes maps every record's lower-cased uuid to its RecordHash.
func recordHashes(recs []Record) map[string]string {
	out := make(map[string]string, len(recs))
	for _, r := range recs {
		out[strings.ToLower(r.UUID)] = RecordHash(r)
	}
	return out
}
