# 035-Kdb-Branch-Store-And-Sharded-Corpus

> **Source Specification**: `prompts/phases/000-foundation/branches/main/ideas/034-Kdb-Branch-Store-And-Sharded-Corpus.md`

## Goal Description

backlog の知識DBを、次の形に変える。

1. 共有層（`shared/kdb/backlog/corpus/`）は、テーブル `items` の下に 2 段の固定シャード（`items/<aa>/<bb>/<uuid>.json`）を置き、1 レコード 1 ファイルにする。manifest は format_version 3 の固定内容にする。
2. 作業層は `shared/kdb/backlog/data/<branch-id>/backlog.sqlite` とし、ブランチごとに分ける。`data/items.json` は作らない。ブランチ ID は Git のブランチ名を規約で変換し、衝突を避けるためのハッシュを付ける。
3. 作業層が無いときは空と見なさず、共有層から全件を取り込む。作業層が無いまま書き戻すことは拒否する。
4. 書き戻し（`pack`）は、取り込み時の基準から変わったレコードだけを共有層へ書き、基準に含まれて作業層から消えたレコードだけを削除する。
5. 旧形式（format_version 1 の chunk、format_version 2 のフラット配置、v0.9.4 が壊した状態）の共有層は、最初の実行時に自動で新配置へ移行する。
6. `distill`、`dump`、`merge`、`unpack`、`restore` を廃止する。同期（`tt kdb-track systematize`）は、作業層の取り込みと書き戻し（`pack`）で動く。

## User Review Required

仕様 034 の確認事項 Q1 から Q6 は未決定である。本計画は、次の仮決定で実装する。仮決定と違う判断をする場合は、実装前に指示してください。

| 項目 | 本計画の決定 | 理由 |
| :--- | :--- | :--- |
| Q1 ファイル名 | 共有層のファイル名は `<uuid>.json`。`file_name` は中身の項目として残し、032 の一意性（大文字小文字無視）は DB と検証で維持する | シャードの鍵が uuid で、名前の変更でファイルの位置が変わらないため。032 の CLI 挙動（`--file-name` 必須、衝突時の失敗 JSON）を壊さないため |
| Q2 シャードの鍵 | uuid からハイフンを除いた先頭 4 文字。第 1 段は先頭 2 文字、第 2 段は次の 2 文字 | 仕様 034 の仮決定どおり |
| Q3 detached HEAD | ブランチ名が `HEAD` のときは `detached-<短いコミット>` を元の名前とする | 書き戻しを拒否すると、detached 状態での作業ができなくなるため。名前が一意なので作業層が混ざらない |
| Q4 既存コマンド | `distill`、`dump`、`merge`、`unpack`、`restore` を削除する。`pack` は「作業層から共有層への書き戻し」の意味で残す。`import` は別のコマンドにせず、作業層が無いときの自動取り込みにする | 仕様 034 の R7 と R4 に従う。別名を増やさないため |
| Q5 基準の保存 | 作業層の DB に `base` 表（uuid と取り込み時の内容ハッシュ）と `meta` 表（ブランチの元の名前、取り込み完了の印）を持つ | Git の履歴に依存せず、作業層だけで判定できるため |
| Q6 repro テスト | 033 の repro テストは、期待値を新しい挙動に合わせて書き換える。削除されないこと、共有層から全件取り込まれることを確かめる形にする | 仕様 034 の R9 に従う |

追加で判断を仰ぐ事項は次のとおり。

- **既存の作業層（旧 `data/items.json`、旧 `data/backlog.sqlite`）**: 削除しない。新しい実装では読まず、`status` の `warnings` に残っていることを報告する。未書き戻しの作業が入っている可能性があるため、利用者が旧版で `pack` するか、手で移すかを決める。
- **取り込み後の共有層の更新**: 作業層を作った後に、別のブランチの変更を `git pull` で受け取っても、作業層は自動では更新しない（作業層は取り込み時点の状態のまま）。作業層は基準と比べて変わったレコードだけを書き戻すので、共有層の変更を古い内容で上書きすることは無い。ただし、取り込み後に増えたレコードは作業層に現れない。再取り込みの手段（作業層を消して取り込み直す）は本計画の対象外とし、`status` の `corpus_changed_since_import` で気付けるようにする。
- **共有層の側で書き換えられたレコードを、作業層が削除した場合**: 作業層の削除を優先し、共有層のファイルを消す。Git の衝突が起きる場合は、Git の解決に任せる。
- **テストでのブランチ指定**: テストの作業フォルダは Git リポジトリでない場合があるため、環境変数 `BL_BRANCH` で作業層のブランチ名を指定できるようにする（仕様には無い、試験用の上書き）。
- **インストール済みの tt**: 利用者環境の `tt`（v0.9.4）は、新形式の共有層を壊す。本計画の完了後、利用者がインストール済みの tt を更新する必要がある。これは本計画の対象外（仕様 034 の R12）。

## Requirement Traceability

| Requirement (from Spec 034) | Implementation Point (Section/File) |
| :--- | :--- |
| R1 共有層は 2 段シャードに 1 レコード 1 ファイル。`local_id` を含めない。manifest は固定内容 | Proposed Changes > corpus > `corpus_layout.go`、`corpus_write.go` |
| R2 作業層は `data/<branch-id>/backlog.sqlite`。JSON の中間ファイルを作らない。基準と元の名前を保存する | Proposed Changes > paths、store（`schema.sql` の `base` と `meta`） |
| R3 ブランチ ID の変換（規約・64 文字・ハッシュ・detached） | Proposed Changes > paths > `branch.go` |
| R4 作業層が無いときは共有層から全件取り込む。検証に失敗したら作業層を作らない | Proposed Changes > ops > `openStore`、corpus > `corpus_read.go` |
| R5 削除は基準との差分だけ。作業層が無い・基準が無いときは書き戻さない | Proposed Changes > ops > `Pack`、corpus > `corpus_write.go` |
| R6 書き戻しは変わったレコードだけ書き、基準を更新する（仕様 034 に追記） | Proposed Changes > corpus > `corpus_write.go`、ops > `Pack` |
| R7 `distill`・`dump`・`merge`・`unpack`・`restore` を廃止し、同期は取り込みと書き戻しで動く | Proposed Changes > ops（削除）、builtin、track、CLI |
| R8 旧形式を最初の実行で自動移行する。旧配置の残骸を残さない | Proposed Changes > corpus > `corpus_migrate.go`、ops > `openStore` |
| R9 033 の repro テストの期待値を、新しい挙動に合わせる | Proposed Changes > Tests（`cache_loss_repro_test.go`、`tt_kdb_cache_loss_repro_test.go`） |
| R10 `.gitignore` は変更しない | 変更なし（`shared/kdb/*/data/` で `data/<branch-id>/` を含む） |
| R11 シャード内の状態は状態遷移で検証する（検証シナリオ 1 から 17） | Verification Plan と Tests 一覧 |
| R12 旧版の tt への注意を、利用者向けの文書に書く | Documentation > `knowledge-database` 系の manifest |
| 検証シナリオ 8、9（旧形式の移行と再実行） | Tests > `corpus_migrate_test.go`（新規） |
| 検証シナリオ 10（旧 DB の列追加）、11（`--file-name` の更新と `--uuid`） | Tests > 既存の `store_test.go`、`ops_test.go` の残存項目 |
| 検証シナリオ 12（異なる uuid で同じ file_name）| `merge` を廃止したため、取り込み時の検証（`checkLoadedRecordFiles`）で報告する。Tests > `corpus_read_test.go` |
| 検証シナリオ 16、17（壊れた旧形式の回復、作業層が無いときの書き戻し拒否） | Tests > `tt_kdb_cache_loss_repro_test.go`（書き換え）、`corpus_migrate_test.go` |

## Proposed Changes

### paths

#### [NEW] `features/tt/internal/kdb/paths/branch.go`

*   **Description**: ブランチ名からブランチ ID を作る。Git のブランチ名を取る。
*   **Technical Design**:
    ```go
    // BranchID converts a branch name into the work-store folder name.
    // Every byte outside [A-Za-z0-9._-] becomes '-', a leading '.' becomes '-',
    // the slug is cut to 64 bytes, and "-" + the first 8 hex digits of
    // SHA-256(name) is appended. The hash is always appended, so two names
    // that map to the same slug still get different folders.
    func BranchID(name string) string

    // CurrentBranch returns the git branch of ws. A detached HEAD yields
    // "detached-<short commit>". An error is returned when ws is not a git work tree.
    func CurrentBranch(ws string) (string, error)
    ```
*   **Logic**:
    *   slug は 1 バイトずつ処理する。非 ASCII の UTF-8 バイトは、1 バイトごとに `-` になるため、結果は ASCII だけになる。連続する `-` は畳まない。
    *   `CurrentBranch` は `git -C <ws> rev-parse --abbrev-ref HEAD` を実行する。結果が `HEAD` なら `git -C <ws> rev-parse --short HEAD` の結果を使い、`detached-<short>` とする。
    *   `ws` が Git の作業ツリーでない場合は、エラーを返す（`exit 1` の業務エラー）。

#### [MODIFY] `features/tt/internal/kdb/paths/paths.go`

*   **Description**: 作業層のパスをブランチ別にする。`DataJSON`、`TmpDir`、`TmpJSON` を削除する。
*   **Technical Design**:
    ```go
    type ResolveInput struct {
        Workspace string
        Registry  string
        KdbRoot   string
        DataDir, DBPath, CorpusDir string // BL_DATA_DIR, BL_DB_PATH, BL_CORPUS_DIR
        Branch    string                  // BL_BRANCH（試験用の上書き。空なら Git から取る）
        Today     string
    }

    type Paths struct {
        Workspace, RegistryFile string
        Entry                   registry.Entry
        ModuleDir, CorpusDir   string
        DataDir                string // shared/kdb/<id>/data/<branch-id>
        DBPath                 string // DataDir/backlog.sqlite
        Branch                 string // 元のブランチ名（作業層に保存する）
        Today                  string
    }
    ```
*   **Logic**:
    *   `ForEntry`: backlog の場合、`in.DataDir` が空なら `filepath.Join(filepath.Dir(p.CorpusDir), "data", BranchID(branch))` を使う。`branch` は `in.Branch`、空なら `CurrentBranch(ws)`。取れなければエラーにする。
    *   `in.DBPath` が空なら `DataDir/backlog.sqlite`。
    *   `InputFromEnv` は `BL_BRANCH` を `Branch` に入れる。`BL_TMP_DIR` を読まない。
    *   `BuiltinBacklogEntry` から `DistillCmd`、`DumpCmd`、`MergeCmd` を削除する。`PackCmd` と `StatusCmd` は残す。

### corpus

#### [NEW] `features/tt/internal/kdb/backlog/corpus_layout.go`

*   **Description**: 形式の定数と、シャードのパスを決める。
*   **Technical Design**:
    ```go
    const (
        FormatVersion       = 3 // シャード配置（書き出しは常にこれ）
        FlatFormatVersion   = 2 // items/<file_name>.json（読み込みと移行のみ）
        LegacyFormatVersion = 1 // chunk-NNNN.json（読み込みと移行のみ）
    )

    // manifestV3 is the whole content of manifest.json written by WriteBack.
    const manifestV3 = "{\n  \"kdb\": \"backlog\",\n  \"format_version\": 3\n}\n"

    // ShardRel returns the corpus-relative path of a record file: items/<aa>/<bb>/<uuid>.json,
    // where aa and bb are the first four hex digits of the uuid without hyphens.
    func ShardRel(uuid string) (string, error)

    // ShardOK reports whether rel (items/<aa>/<bb>/<name>) has the shard layout of its uuid.
    func ShardOK(rel string) (uuid string, ok bool)
    ```
*   **Logic**:
    *   `uuid` は小文字にする。uuid の形（`uuidRE`）に合わないときはエラーにする。
    *   `aa = hex[0:2]`、`bb = hex[2:4]`（hex はハイフンを除いた文字列）。
    *   既存の `manifestV2` 定数は削除する。`legacyChunkRE` は残す。

#### [NEW] `features/tt/internal/kdb/backlog/corpus_read.go`

*   **Description**: 形式ごとに共有層を読む。3 形式（1、2、3）の全件を読む関数を作る。
*   **Technical Design**:
    ```go
    // ReadCorpus loads and verifies a corpus of any known format. It returns the
    // records in display order and their content hash.
    func ReadCorpus(corpusDir string) ([]Record, string, error)

    // readRecordsFormat3 walks items/ recursively. Each file must sit at its shard
    // path (ShardRel of the uuid in the file), must not store local_id, and must
    // pass NormRecord and CheckFileName.
    func readRecordsFormat3(corpusDir string) ([]Record, error)

    // readFlatRecords reads the top-level items/*.json files (format 2 and orphan files
    // of a damaged format 1 corpus). Legacy chunk files are skipped by the caller.
    func readFlatRecords(corpusDir string) ([]Record, error)

    // checkLoadedRecords reports a uuid or a file_name (ignoring case) used twice.
    func checkLoadedRecords(loaded []loadedRecord) error
    ```
*   **Logic**:
    *   `ReadCorpus` は manifest の `format_version` で分岐する。`3` は `readRecordsFormat3`、`2` は `readFlatRecords`、`1` は `readLegacyChunks` と `readFlatRecords` の和集合（重複 uuid はエラー）。その他はエラー。
    *   `readRecordsFormat3` は `filepath.WalkDir` で `items/` 以下の `.json` を読む。ファイルの位置の uuid と中身の uuid が一致しなければエラー（ファイル名は `<uuid>.json`）。
    *   `readFlatRecords` は既存の `readRecordFiles` を移す。`legacyChunkRE` に合うファイルは、ここでは読まずに無視する（`readLegacyChunks` の担当）。
    *   既存の `ParseRecordObject`、`NormRecord`、`CheckFileName`、`checkLoadedRecordFiles` の文言を引き継ぐ。`checkLoadedRecords` は 3 形式で共通に使う。

#### [NEW] `features/tt/internal/kdb/backlog/corpus_write.go`

*   **Description**: 作業層の内容を、変わったレコードだけ共有層へ書き戻す。`Pack` を置き換える。
*   **Technical Design**:
    ```go
    // WriteBackResult is the outcome of WriteBack.
    type WriteBackResult struct {
        ItemCount   int    `json:"item_count"`
        Written     int    `json:"written"`
        Removed     int    `json:"removed"`
        ContentHash string `json:"content_hash"`
        Corpus      string `json:"corpus"`
    }

    // RecordHash is the SHA-256 of the canonical record bytes; it is the content
    // identity stored in the base table.
    func RecordHash(r Record) string

    // WriteBack writes the records that differ from base (uuid -> RecordHash at import)
    // and removes the files of uuids that are in base but absent from recs.
    // Files of other uuids are never touched.
    func WriteBack(corpusDir string, recs []Record, base map[string]string) (WriteBackResult, error)
    ```
*   **Logic**:
    1.  `CheckStorable(recs)` でエラーなら、何も書かずに返す。
    2.  `recs` の各レコードについて、`RecordHash(r)` を計算する。`base[uuid]` があり、同じハッシュなら何もしない（R6）。それ以外（新規、変更）は `writeIfChanged(filepath.Join(corpusDir, ShardRel(uuid)), CanonicalRecordBytes(r))` を呼ぶ。`MkdirAll` は `writeFileBytes` が行う。
    3.  `base` にあって `recs` に無い uuid は、`ShardRel(uuid)` のファイルを削除する。無ければ何もしない。削除数を数える。
    4.  `manifest.json` を `manifestV3` で `writeIfChanged` する。
    5.  空になったシャードのフォルダ（`aa`、`bb`）は削除を試みる（`os.Remove` が失敗したら無視する）。
    6.  `ContentHash` は `ContentHashOf(recs)`。

    *注: 書き込みの順序は「書く、消す、manifest」。途中で失敗したら、基準は更新されない（呼び出し側で基準を更新する）。次回は同じ操作を繰り返せば済む。*

#### [NEW] `features/tt/internal/kdb/backlog/corpus_migrate.go`

*   **Description**: 旧形式の共有層を、新配置へ自動で移行する。
*   **Technical Design**:
    ```go
    // MigrationReport describes a migration that ran.
    type MigrationReport struct {
        FromFormat int `json:"from_format_version"`
        Records    int `json:"records"`
        Written    int `json:"written"`
        Removed    int `json:"removed"`
    }

    // MigrateCorpus moves a corpus to the format-3 layout. It returns nil when the
    // corpus already has the layout and no flat or chunk files remain.
    func MigrateCorpus(corpusDir string) (*MigrationReport, error)
    ```
*   **Logic**:
    1.  `LoadManifest` が nil なら `nil, nil`（移行しない。後続の読み込みで「manifest が無い」エラーになる）。
    2.  `items/` 直下の `.json`（チャンク含む）の有無を調べる。`format_version` が 3 で、直下に `.json` が無ければ `nil, nil`。
    3.  `ReadCorpus` で全件を読む（検証を含む）。失敗したらエラーを返し、何も書かない。
    4.  `WriteBack` 相当で、全件を `ShardRel` の位置に書く（`writeIfChanged`）。基準は使わず、全件を新規として書く。
    5.  旧ファイルを消す。直下の `chunk-NNNN.json` と、直下の `*.json` を削除する。
    6.  `manifest.json` を `manifestV3` にする。
    7.  `MigrationReport` を返す。`Records` は件数、`Written` は実際に書いた数、`Removed` は消した数。
    *   再実行は冪等。2 回目は手順 2 で `nil` を返す。

### backlog store and ops

#### [MODIFY] `features/tt/internal/kdb/backlog/schema.sql`

*   **Description**: 基準と作業層のメタ情報の表を加える。
*   **Technical Design**:
    ```sql
    -- Content hash of every record as it was imported or last written back.
    CREATE TABLE IF NOT EXISTS base (
      uuid TEXT PRIMARY KEY,
      hash TEXT NOT NULL
    );
    -- Key/value facts of this work store: branch (original branch name) and imported ("1" when complete).
    CREATE TABLE IF NOT EXISTS meta (
      key TEXT PRIMARY KEY,
      value TEXT NOT NULL
    );
    ```
*   **Logic**: 既存の `items` 表と索引は変えない。

#### [MODIFY] `features/tt/internal/kdb/backlog/store.go`

*   **Description**: 取り込み、基準、メタ情報の読み書きを加える。`Open` は作業層を作るだけで、空の作業層を取り込み済みとは見なさない。
*   **Technical Design**:
    ```go
    // ImportRecords replaces every row with recs, stores base (uuid -> RecordHash of recs),
    // the branch name and imported=1, all in one transaction.
    func (s *Store) ImportRecords(recs []Record, branch string) error

    // Imported reports whether the work store completed an import (meta imported=1).
    func (s *Store) Imported() (bool, error)

    // BaseHashes returns the base table as uuid -> hash.
    func (s *Store) BaseHashes() (map[string]string, error)

    // SetBase replaces the base table with hashes (used after a write-back).
    func (s *Store) SetBase(hashes map[string]string) error

    // Branch returns meta branch.
    func (s *Store) Branch() (string, error)
    ```
*   **Logic**:
    *   `ImportRecords` は既存の `inTx` と同じく 1 トランザクションで行う。`DELETE FROM items`、`local_id` の振り直し（`AssignLocalIDs`）、`items` の挿入、`base` の全入れ替え、`meta` の `branch` と `imported=1`。
    *   `DumpJSON` と `ReplaceAll` の呼び出し元は、`ImportRecords` に移す。`ReplaceAll` の挙動（`local_id` の付与）は残す。
    *   `migrateSchema` の既存の処理はそのまま残す。

#### [MODIFY] `features/tt/internal/kdb/backlog/ops_crud.go`

*   **Description**: `Ops` に `Notes` を加える。`openStore` は、移行と取り込みを行ってから作業層を開く。
*   **Technical Design**:
    ```go
    type Ops struct {
        P     paths.Paths
        Notes *[]string // messages for the CLI (migration, legacy files); nil in the track path
    }

    // openStore migrates the corpus, then opens the work store. A missing or unimported
    // work store is imported from the corpus (never created empty).
    func (o Ops) openStore() (*Store, error)

    // openExistingStore opens a work store without importing it. It fails with a business
    // error when the file is missing or not imported.
    func (o Ops) openExistingStore() (*Store, error)
    ```
*   **Logic**:
    *   `openStore`: (1) `MigrateCorpus(o.P.CorpusDir)`。報告があれば `o.Notes` に `corpus migrated from format_version N: M records` を追加する。(2) `Open(o.P.DBPath)`。(3) `Imported()` が false なら、`ReadCorpus(o.P.CorpusDir)` を呼んで `ImportRecords(recs, o.P.Branch)`。`ReadCorpus` が失敗したら、作業層のファイルを閉じて、エラーを返す（`Open` で作られた空の DB を残さないため、失敗時は `os.Remove` で新規に作ったファイルを消す）。
    *   `openExistingStore`: `DBPath` が無ければ業務エラー（`work store not found: <path>; run tt kdb backlog status first`）。`Open` して `Imported()` が false なら業務エラー（`work store is not imported: ...`）。
    *   旧形式の作業層（`data/backlog.sqlite` 旧配置）は読まない。`Notes` に警告を追加する: `data/items.json` や `data/backlog.sqlite`（ブランチ別フォルダの外）が残っている場合（`legacyFilesNote`）。

#### [MODIFY] `features/tt/internal/kdb/backlog/ops_pipeline.go`

*   **Description**: `Distill`、`Dump`、`Merge`、`Unpack`、`Restore` を削除する。`Pack` を書き戻しにし、`Status` を基準との差分で報告する。
*   **Technical Design**:
    ```go
    // Pack writes the work store back to the corpus (changed records only).
    // It refuses when the work store is missing or not imported (R5).
    func (o Ops) Pack() (map[string]any, error)

    // StatusReport compares the work store with its base.
    type StatusReport struct {
        Dirty                bool     `json:"dirty"`
        ItemCount            int      `json:"item_count"`
        Added                int      `json:"added"`
        Changed              int      `json:"changed"`
        Deleted              int      `json:"deleted"`
        CorpusHash           string   `json:"corpus_hash"`
        DBHash               string   `json:"db_hash"`
        CorpusChangedSinceImport bool `json:"corpus_changed_since_import"`
        Reasons              []string `json:"reasons"`
        Warnings             []string `json:"warnings,omitempty"`
    }
    func (o Ops) StatusReport() (StatusReport, error)
    ```
*   **Logic**:
    *   `Pack`: (1) `openExistingStore`。(2) `ListAll` で全件、`BaseHashes` で基準を読む。(3) `WriteBack(o.P.CorpusDir, RecordsOf(items), base)`。(4) 新しい基準（`uuid -> RecordHash`）を `SetBase` で保存する。(5) 結果を `{"data": WriteBackResult}` で返す。
    *   `StatusReport`: (1) `openStore`（必要なら取り込む）。(2) 作業層の `ListAll` と基準を比べ、`Added`（基準に無い）、`Changed`（ハッシュが違う）、`Deleted`（基準にあって作業層に無い）を数える。`Dirty` は三つの合計が 0 より大きいとき true。(3) `CorpusHash` は `ReadCorpus` の結果。`DBHash` は `ContentHashOf`。(4) `CorpusChangedSinceImport` は、`meta` に保存した取り込み時の共有層のハッシュと今の共有層のハッシュが違うとき true。取り込み時の共有層のハッシュは `meta` の `corpus_hash` に保存する（`ImportRecords` の引数に追加する。下記）。(5) `Warnings` は `legacyFilesNote` の結果。
    *   `Status` は `StatusReport` を `{"data": rep}` で返す。
    *   `ImportRecords` の引数に共有層のハッシュを足す: `ImportRecords(recs []Record, branch, corpusHash string)`（`meta` に `corpus_hash` を保存）。

#### [MODIFY] `features/tt/internal/kdb/backlog/ops_crud.go`（追記）

*   **Description**: `Add`、`Update`、`Resolve`、`Get`、`List`、`ImportMD`、`MigrateUUIDs` は、`openStore` を経由する。挙動の変更は無い。
*   **Logic**: 既存のコードは `openStore` を使っているので、呼び出し側は変えない。`MigrateUUIDs` は `data/items.json` を読んでいる場合、その参照を削除する（引数の `--in`、`--out` で扱う形に保つ）。

#### [DELETE] `features/tt/internal/kdb/backlog/merge.go`、`collapse.go`

*   **Description**: `merge` と `distill` の処理。共有層の書き戻しに置き換わるため削除する。
*   **Logic**: 参照が残っていれば、ビルドで検出して直す。`Collapse` を使っていた `distillRecords` と `FindProblems` も、この削除に伴って削除する（`FileNameConflicts` も同じ）。

#### [MODIFY] `features/tt/internal/kdb/backlog/itemsio.go`

*   **Description**: JSON 配列ファイルの読み書き（`ReadRecords`、`WriteRecords`、`CompactRecordArrayBytes`、`readRawInput` の使われない部分）を削除する。
*   **Logic**: `ParseRecords`、`ParseRecordObject`、`CanonicalRecordBytes`、`writeFileBytes`、`writePyString` は残す（シャードと移行で使う）。

#### [MODIFY] `features/tt/internal/kdb/backlog/corpus.go`

*   **Description**: 旧 `corpus.go` の `Pack`、`ReadCorpus`、`readLegacyChunks`、`readRecordFiles`、`Unpack`、`manifestV2` を移したので、残りの共通部分だけにする。
*   **Technical Design**: `Manifest`、`ManifestChunk`、`LoadManifest`、`SHA256Hex`、`SHA256LF`、`ContentHashOf`、`writeIfChanged`、`safeChunkPath`、`readLegacyChunks`（移行で使う）を残す。`PackResult` は `WriteBackResult` に置き換える。`UnpackResult` は削除する。
*   **Logic**: 800 行を超えないよう、残りの部分を `corpus_legacy.go`（`readLegacyChunks`、`safeChunkPath`、`ManifestChunk`）に分けてもよい。

#### [MODIFY] `features/tt/internal/kdb/backlog/item.go`

*   **Description**: `SortKeys`、`Columns`、`RecordColumns` は変えない。`FormatVersion` の定義は `corpus_layout.go` へ移す（重複させない）。
*   **Logic**: `Record`、`Item` の型は変えない。

### builtin and track

#### [MODIFY] `features/tt/internal/kdb/builtin/builtin.go`

*   **Description**: `PipelineRunner` を `Pack` だけにする。`Distill`、`Dump`、`Merge` を削除する。`Op` は `pack` だけを受ける。
*   **Technical Design**:
    ```go
    type PipelineRunner interface {
        Pack(ctx context.Context, p paths.Paths) error
    }
    func Op(ctx context.Context, op string, p paths.Paths, prefer string) error // only "pack"
    ```

#### [MODIFY] `features/tt/internal/kdb/track/track.go`

*   **Description**: 組み込みの KDB（backlog）の同期は `pack` だけを実行する。外部の KDB（registry の delegate）は従来どおり `distill`、`dump`、`merge`、`pack` を実行する。
*   **Logic**: `systematizeEntry` の `stages` を、`builtin.IsBuiltin(e.ID)` のとき `[pack]` にする。`EntryStatusOf` が先に取り込みを行うので、`pack` の時点で作業層がある。

#### [MODIFY] `features/tt/internal/kdb/backlog/register.go`

*   **Description**: 登録する runner を `Status` と `Pack` だけにする（`PipelineRunner` の変更に合わせる）。
*   **Logic**: `Ops.Status`（`StatusRunner`）と `Ops.Pack`（`PipelineRunner`）を登録する。

### CLI and help

#### [MODIFY] `features/tt/cmd/kdb_backlog.go`

*   **Description**: `kdbBacklogOps` は `add`、`list`、`get`、`update`、`resolve`、`status`、`pack`、`import-md`、`migrate-uuids`。`distill`、`dump`、`merge`、`unpack`、`restore` は未知の操作として扱う（exit 2）。
*   **Logic**:
    *   `ops := backlog.Ops{P: p, Notes: &notes}`。成功時、`notes` が空でなければ `fields["notes"] = notes` を付け、`notes` の各行を標準エラーに `tt kdb backlog: <note>` の形で出す。
    *   `merge` の `--prefer` を読む処理を削除する。`parseKdbArgs` の `--prefer` は、残すかどうかを実装時に確認する（使われなければ削除する）。

#### [MODIFY] `features/tt/cmd/kdb_backlog_help.go`

*   **Description**: 廃止した操作のヘルプを削除し、`pack` と `status` と `add` を新形式に合わせて書く。
*   **Logic**: 共有層は `items/<aa>/<bb>/<uuid>.json`、作業層は `data/<branch-id>/backlog.sqlite`、作業層が無いときの取り込み、書き戻しは変わったレコードだけ、基準、旧形式の自動移行、`BL_BRANCH` の説明を書く。`local_id` を参照に使わない説明は残す。

#### [MODIFY] `features/tt/cmd/kdb_help.go`

*   **Description**: `kdb-track systematize` の説明にある「distill, dump, merge, then pack」を、組み込みの KDB は pack だけ、と直す。

#### [MODIFY] `features/tt/internal/kdb/paths/paths.go` の環境変数の説明

*   **Description**: `BL_TMP_DIR` と `BL_DATA_DIR` の説明を、`BL_BRANCH` を含めて更新する（`kdb_backlog_help.go` の `wsFlags` の文面）。

## Step-by-Step Implementation Guide

すべての手順で、先にテストを書き、失敗（レッド）を確かめてから実装する（coding-rules §2 の TDD）。テストの実行は、スクリプトを使う。単体の確認は `scripts/process/build.sh --skip-frontend` で行う。

1.  **ブランチ ID（paths）**
    *   `features/tt/internal/kdb/paths/branch_test.go`（新規）に `TestBranchID`（表駆動: `main`、`feature/x`、`feature-x`、`.hidden`、日本語のブランチ名、64 バイト超、`CON`）と `TestCurrentBranch`（一時 Git リポジトリで `main`、detached）を書く。
    *   `paths_test.go` の `TestForEntry_SharedLayout` を、`DataDir` が `data/<BranchID>` になる期待に変え、`TestBuiltinBacklogEntry` を `DistillCmd` 等が空になる期待に変える。
    *   レッドを確認する → `branch.go` を作り、`paths.go` を変える → グリーン。
2.  **シャードの配置と読み込み（corpus_layout、corpus_read）**
    *   `corpus_layout_test.go`（新規）に `TestShardRel`（正常、大文字の uuid は小文字になる、不正な uuid はエラー）、`TestShardOK`。
    *   `corpus_read_test.go`（新規）に `TestReadCorpus_Format3RoundTrip`（ファイルを手で `items/aa/bb/` に置く）、`TestReadCorpus_Format3RejectsWrongShard`（位置と uuid の不一致）、`TestReadCorpus_Format3RejectsLocalID`、`TestReadCorpus_Format2Flat`、`TestReadCorpus_DuplicateUUIDAcrossShards`、`TestReadCorpus_FileNameConflictIgnoringCase`。
    *   レッド → 実装 → グリーン。
3.  **旧形式の移行（corpus_migrate）**
    *   `corpus_migrate_test.go`（新規）に、検証シナリオ 8、9、15、16 に対応する表駆動テスト:
        *   `TestMigrate_LegacyChunksToSharded`（format_version 1、chunk に 5 件）
        *   `TestMigrate_DamagedFormat1WithOrphans`（format_version 1、chunks 空、直下に 8 件）
        *   `TestMigrate_FlatFormat2`
        *   `TestMigrate_IsIdempotent`（2 回目は `nil`、バイト列が変わらない）
        *   `TestMigrate_FailsWithoutWritingOnBadChunk`（sha256 不一致で、何も書かれない）
        *   `TestMigrate_NoManifestDoesNothing`
    *   レッド → `corpus_migrate.go` → グリーン。
4.  **書き戻し（corpus_write）**
    *   `corpus_write_test.go`（新規）に `TestWriteBack_WritesOnlyChangedRecords`（基準と同じ内容のファイルは `Written` に入らない、ファイルの更新時刻が変わらない）、`TestWriteBack_NewRecordIsNewShardFile`、`TestWriteBack_RemovesOnlyBaseRecords`（基準に無い他ブランチのファイルは消えない）、`TestWriteBack_RejectsInvalidInputBeforeWriting`、`TestWriteBack_WritesManifestV3`、`TestWriteBack_NoLocalIDInFiles`。
    *   レッド → `corpus_write.go` → グリーン。
5.  **作業層（schema、store）**
    *   `store_test.go` に `TestStore_ImportRecordsSetsBaseAndMeta`、`TestStore_SetBaseReplacesTable`、`TestStore_ImportedFlagIsFalseForEmptyDB`（`Open` だけでは `Imported` が false）、`TestStore_ImportRollsBackOnError`。
    *   `store_test.go` の `TestStore_DumpJSONRoundTrip` を削除する。
    *   `schema.sql` と `store.go` を変える → グリーン。
6.  **openStore、Pack、Status（ops）**
    *   `ops_test.go` の廃止した操作のテスト（`TestOps_PipelineRoundTrip`、`TestOps_RestoreReassignsLocalIDs`、`TestOps_TwoClonesNoCorpusConflict`、`TestOps_MergeFileNameConflict`、`TestOps_MergeConflictAbsorbed`、`TestOps_MergeRequiresDump`、`TestOps_DistillCollapsesIdenticalDuplicatesInData`、`TestOps_RestoreAndPackNeedDataJSON`、`TestAdapters_DistillProblemsInMessage`）を削除する。
    *   新規の試験（`ops_workstore_test.go`）:
        *   `TestOps_StatusImportsWhenStoreMissing`（検証 3。作業層が無い状態で `Status` を呼ぶと、共有層から全件取り込まれ、`dirty` は false）
        *   `TestOps_ImportFailureCreatesNoStore`（検証 11、12。壊れたファイルで `Status` が失敗し、作業層のファイルが残らない）
        *   `TestOps_PackRefusesWhenStoreMissing`（検証 4。作業層が無いと `Pack` は拒否し、共有層のファイルは一つも消えない）
        *   `TestOps_PackRefusesUnimportedStore`
        *   `TestOps_PackRemovesDeletedBaseRecordOnly`（検証 5、6。他のブランチの追加は残る）
        *   `TestOps_PackAfterRenameWritesNewContent`（`update --file-name` の後、同じ uuid のファイルが書かれる）
        *   `TestOps_BranchesDoNotShareStore`（検証 8。`BL_BRANCH` を変えると別の作業層になる）
        *   `TestOps_StatusCountsAddedChangedDeleted`
        *   `TestOps_NotesReportMigrationAndLegacyFiles`
    *   レッド → `ops_crud.go`、`ops_pipeline.go` を変える → グリーン。
7.  **builtin と track**
    *   `builtin_test.go` の `TestRegisteredOps` を、`pack` だけになる期待にする。
    *   `track_test.go` の `TestSystematize_DirtyBuiltinRunsPipeline` を、組み込み KDB は `pack` だけが動く期待にする。
    *   レッド → `builtin.go`、`track.go`、`register.go` を変える → グリーン。
8.  **CLI と help**
    *   `tests/tt/tt_kdb_backlog_test.go` と `tests/tt/tt_kdb_backlog_corpus_test.go` を書き換える（下記 Tests 一覧）。
    *   `kdb_backlog.go`、`kdb_backlog_help.go`、`kdb_help.go` を変える。
    *   レッド → 実装 → グリーン。
9.  **repro テストの期待値（R9）**
    *   `features/tt/internal/kdb/backlog/cache_loss_repro_test.go` と `tests/tt/tt_kdb_cache_loss_repro_test.go` を、新しい挙動の期待に書き換える。
        *   作業層が無い読み取り → 空ではなく全件（R4）
        *   作業層が無い `pack` → 拒否し、削除ゼロ（R5）
        *   壊れた共有層 → 作業層を作らずに失敗
        *   `systematize` が共有層を空にしない（R5、検証 4）
        *   旧形式の回復（検証 16）
    *   ファイル名は変えない（033 からの連続性のため）。ヘッダーの `REPRO-PIN` の文言は「新しい挙動を固定する」に書き換える。
10. **既存の共有層の移行（リポジトリ）**
    *   `tt kdb backlog status` を、このリポジトリのワークスペースで実行する。移行（format_version 2 から 3）が自動で行われる。
    *   移行の結果を `git status` で確かめ、`shared/kdb/backlog/corpus/` だけを commit する（`data/` は gitignore のため対象外）。
    *   移行の後、`status` の `dirty` が false であることを確かめる（検証 14）。
11. **ドキュメント**（Documentation の節）
12. **統合と検証**（Verification Plan）

## Verification Plan

### Automated Verification

1.  **Build & Unit Tests**:
    ```bash
    ./scripts/process/build.sh
    ```
    *   レッド確認の段階では `./scripts/process/build.sh --skip-frontend` を使ってよい（最終検証はフラグなし）。

2.  **KDB の統合テスト（tt カテゴリのうち KDB に関係する試験）**:
    ```bash
    ./scripts/process/integration_test.sh --categories "tt" --specify "TestKdb|TestCacheLossRepro"
    ```
    *   **Log Verification**: `TestKdbBacklogRoundTrip`、`TestKdbBacklogCRUD`、`TestKdbTrackSystematizeBacklog`、`TestKdbBacklogMigratesLegacyChunkCorpus`、`TestKdbBacklogGitMergeNoConflict` がすべて PASS であること。ログに `SKIP` が出ないこと。

3.  **リポジトリの共有層の移行確認（コマンドの結果で確かめる）**:
    ```bash
    ./bin/tt kdb backlog status
    ./bin/tt kdb backlog status
    ```
    *   1 回目で `notes` に移行の記録があり、2 回目で `notes` が無いこと。`dirty` は両方とも false。
    *   `shared/kdb/backlog/corpus/items/` 直下に `.json` が無いこと。

    > 注: `bin/tt` は `build.sh` の成果物。`tt` は利用者の PATH の旧版（v0.9.4）を使わないよう、必ず `bin/tt` を使う。

4.  **E2E Tests**: 不要。理由: この変更は CLI と共有層のファイル形式だけで、画面（GUI）を含まない。`tt` の挙動は統合テスト（`tests/tt`）で確かめる。

### 総合判定

全テスト完了後、`.cursor/rules/testing-rules.mdc` §9 の総合判定を実施し、その結果を本計画書の末尾に記録する。特に次を確認する。

*   スキップされたテストが無いこと（`t.Skip` を使っていないこと）
*   `TestKdbBacklogMigratesLegacyChunkCorpus` が、移行の実行を実際に確かめていること（`notes` の内容）
*   検証シナリオ 4（作業層が無い書き戻しの拒否）と 5（削除の差分）が、試験で確かめられていること

## Tests 一覧

### 単体・パッケージ（`features/tt/internal/kdb/...`）

| ファイル | 種別 | 内容 |
| :--- | :--- | :--- |
| `paths/branch_test.go` | NEW | `TestBranchID`（表駆動）、`TestCurrentBranch` |
| `paths/paths_test.go` | MODIFY | `TestForEntry_SharedLayout` を `data/<branch-id>` に、`TestBuiltinBacklogEntry` を pack だけに |
| `backlog/corpus_layout_test.go` | NEW | `TestShardRel`、`TestShardOK` |
| `backlog/corpus_read_test.go` | NEW | 形式 3、形式 2、位置の不一致、local_id、重複、file_name の大文字小文字 |
| `backlog/corpus_migrate_test.go` | NEW | 移行の 6 試験（手順 3） |
| `backlog/corpus_write_test.go` | NEW | 書き戻しの試験（手順 4） |
| `backlog/store_test.go` | MODIFY | `ImportRecords`、`SetBase`、`Imported`、`TestStore_DumpJSONRoundTrip` 削除 |
| `backlog/ops_workstore_test.go` | NEW | 手順 6 の試験 |
| `backlog/ops_test.go` | MODIFY | 廃止した操作の試験を削除。CRUD の試験は `BL_BRANCH` を使う形に |
| `backlog/pipeline_test.go` | MODIFY | Collapse、FindProblems、Merge、ReadRecords の試験を削除。Pack の試験を WriteBack に移す |
| `backlog/item_test.go` | MODIFY | `FormatVersion` を 3 に合わせる（必要な箇所のみ） |
| `backlog/cache_loss_repro_test.go` | REWRITE | 新しい挙動（R9） |
| `builtin/builtin_test.go` | MODIFY | `pack` だけを受ける |
| `track/track_test.go` | MODIFY | 組み込み KDB の同期は `pack` だけ |

### CLI 試験（`tests/tt/`）

| ファイル | 種別 | 内容 |
| :--- | :--- | :--- |
| `tt_kdb_backlog_test.go` | MODIFY | `blEnv` に `BL_BRANCH` を追加。`TestKdbBacklogRoundTrip` を、pack と status の往復に書き換える。`TestKdbBacklogMergeConflict`、`TestKdbBacklogMergeWithoutDumpFails` を削除。`TestKdbBacklogPathEnvOverrides` から `BL_TMP_DIR` を削除 |
| `tt_kdb_backlog_corpus_test.go` | MODIFY | `TestKdbBacklogGitMergeNoConflict` を、シャードのパスで検証する。`TestKdbBacklogMigratesLegacyChunkCorpus` を、最初の `status` で自動移行されることを検証する形に。`TestKdbBacklogMergeFileNameConflict`、`TestKdbBacklogRestoreReassignsLocalIDs` を削除（新しい試験は ops 側）。`TestKdbBacklogHelpDescribesPerRecordCorpus` を新しいヘルプの文言に |
| `tt_kdb_cache_loss_repro_test.go` | REWRITE | 手順 9 の試験 |
| `tt_kdb_track_test.go` | MODIFY（必要なら） | systematize の出力の期待値 |

## Documentation

`prompts/specifications` と `prompts/manifest` のうち、次の内容を含む文書を新しい挙動に合わせて更新する。更新の元は `prompts/manifest/code_content/` 以下のテンプレートとする（`prompt-manifest-update` スキルの手順で、`.cursor` などの配布先へ反映する）。

*   `prompts/manifest/code_content/capabilities/knowledge-database.md`: 共有層と作業層の配置、ブランチ ID、取り込みと書き戻し、旧版の tt を使わないこと（仕様 034 の R12）。
*   `prompts/manifest/code_content/procedures/create-backlog-item.md`: `items/<aa>/<bb>/<uuid>.json` の説明。
*   `distill`、`dump`、`merge`、`unpack`、`restore` を説明している文書: `grep` で列挙し、すべて書き換えるか削除する。

*注: `tt prompt update` と `scripts/code/prompt/*.sh` は、このプロセスでは実行しない（user rule）。配布は別の作業として扱う。*

## Step-by-Step Implementation の補足: コミットの区切り

*   手順 1 から 4（paths、corpus）は、それぞれ 1 コミット（テストと実装を一緒に）。
*   手順 5 から 7（store、ops、builtin、track）は 1 から 2 コミット。
*   手順 8 と 9（CLI、repro）は 1 から 2 コミット。
*   手順 10（リポジトリの共有層の移行）は 1 コミット（`shared/kdb/backlog/corpus/` だけ）。
*   手順 11（ドキュメント）は 1 コミット。

## 完了後の作業（本計画の範囲外）

*   利用者環境の `tt`（v0.9.4）の更新。
*   作業層の再取り込み（`git pull` 後の最新化）の仕組み。
*   旧作業層（`data/items.json`、`data/backlog.sqlite`）の扱いの決定。

## 総合判定結果

実施日: 2026-12-03。対象: コミット `d351645` から `c63cba7` まで。検証は `./scripts/process/build.sh`（PASS）と `./scripts/process/integration_test.sh --categories "tt" --specify "TestKdb|TestCacheLossRepro"`（PASS）を、コミット後に再実行して行った。

**判定**: ⚠️ 条件付き確認完了

#### テスト結果サマリ
- 全テスト数: 単体 186 件（`features/tt/internal/kdb/...`、`go test -v` の PASS 行を数えた）、統合 49 件（PASS 行を数えた）
- 成功: 単体 186 件、統合 49 件
- 失敗: 0 件
- 事実上スキップ: 0 件

#### チェック項目の結果

| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | 今回の実行で SKIP は 0 件。新規の試験に `t.Skip` は無い。既存の条件付き `t.Skip` が `track_test.go`（`git` または `bash` が無いとき）と `delegate_test.go`（`bash` が無いとき）に残る。今回の作業より前からあり、この環境では条件が成立せず発動していない。 |
| 2 | 部分的なエラー | ✅ | 単体と統合の両ログに WARN、ERROR、panic は無い。以前の `tt` 全体実行では docker の後始末による WARN 行が出たが、KDB と無関係の既存の出力。 |
| 3 | 迂回処理による偽成功 | ✅ | 作業層が無いときの共有層からの取り込みは、設計された主経路（R4）であり、失敗時の代替経路ではない。作業層が無いときの書き戻しは拒否されることを、試験で確かめた。 |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | 統合試験は `blEnv()` で `BL_BRANCH` を固定し、`bin/tt.exe`（ビルド成果物）を使う。インストール済みの tt v0.9.4 は使っていない。`./bin/tt.exe kdb backlog status` は `dirty` が false で、未取り込みの警告は出ていない。 |
| 5 | テスト間の依存・順序 | ✅ | 各試験は `t.TempDir` または独立したワークスペースを使う。単独実行の確認は、カタログ試験（`TestCatalogCodeContentKdbSuite`）で行った。他の試験の単独実行は今回行っていない。 |
| 6 | カバレッジの妥当性 | ✅ | 検証シナリオ 4 は `TestOps_PackRefusesWhenStoreMissing` と `TestKdbReproPackRefusesWithoutStore`。検証シナリオ 5 は `TestOps_PackRemovesOnlyDeletedBaseRecord`（計画書の名前とは異なる）。検証シナリオ 8 は `TestOps_BranchesDoNotShareStore`。旧形式の移行は `TestKdbBacklogMigratesLegacyChunkCorpus` が `notes` の文言で確かめる。 |
| 7 | 外部システムの状態 | ✅ | ビルドは成功し、統合試験の前提（`bin/tt.exe` の生成）を満たした。 |

#### 判定理由

全テストと両方の検証コマンドが成功し、テストログに異常の兆候は無い。ただし、次の条件が残るため ✅ とはしない。

1.  以前の `tt` カテゴリ全体の実行は、カタログ試験の修正の前に行われた。修正後は、カタログ試験を単独で通すことだけを確認した。カテゴリ全体の再実行は、本判定の時点では行っていない。
2.  利用者の PATH にある tt v0.9.4 は、新しい形式の共有層を扱えない版である。この版で共有層へ書き込むと、新しい形式と食い違うおそれがあるため、運用ルールで使用を禁じている。利用者が tt を更新するまでは、この版で共有層を書き換えないこと。
3.  旧作業層の `data/items.json` と `data/backlog.sqlite` は、この版では使われず、削除もされていない。警告が出ている。これらに未反映の作業があるかは、利用者が判断する必要がある。
4.  `.cursor`、`.agent`、`.claude`、`.codex` に配備された skill の写しは更新していない。`tt prompt update` による反映は、利用者の判断で行う。
5.  `git pull` で共有層が変わったとき、作業層は自動では更新されない。`status` が `corpus_changed_since_import` で検出するが、更新は利用者が `status` を実行して行う。
6.  `.kotoshiro/tokotachi/.gitignore` には `.cache/` が 10 行あり、HEAD の時点で既にこの状態だった。統合試験がこのファイルに追記する既存の挙動は、本件では変更していない。
