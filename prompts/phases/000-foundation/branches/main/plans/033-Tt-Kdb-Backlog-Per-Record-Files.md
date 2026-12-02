# 033-Tt-Kdb-Backlog-Per-Record-Files

> **Source Specification**: [032-Tt-Kdb-Backlog-Per-Record-Files.md](../ideas/032-Tt-Kdb-Backlog-Per-Record-Files.md)

## Goal Description

`tt kdb backlog` の Git 共有用 corpus を、チャンク（100 件ごとの JSON 配列）から、1 レコード 1 ファイル
（`corpus/items/<file_name>.json`）に置き換える。あわせて次を行う。

- ファイルの主キーを `uuid` にし、テーブルの主キー `(phase, branch, local_id)` はファイル・dump・merge の
  どこにも保存しない。`restore` のときに DB 側で `local_id` を振り直す。
- DB の `items` テーブルに `file_name` 列と、大文字小文字を区別しないユニーク索引を加え、ユニーク制約を
  DB・`add`/`update`・`merge`/`distill`/`pack`/`restore`・corpus の読み込みで検証する。
- `manifest.json` を固定内容（形式の目印のみ）にし、`content_hash` を Git に保存せず計算する。
- レコードの並びを日付順（`created_at`、同日は `file_name`）にする。
- `create-backlog-item` スキルとヘルプを新形式に合わせ、リポジトリの `shared/kdb/backlog/corpus/` を新形式に移行する。

## User Review Required

1. **仮の決定を実装に取り込む。** 次の 2 件は backlog 上で未決着のまま、仕様の仮案どおり実装する。
   答えが変わったら該当の定数・必須判定を直す（変更箇所は 1 か所にまとめる）。
   - `backlog:eeb04763-4900-421c-90dd-ef3473fbb243`: `file_name` は ASCII の `[A-Za-z0-9._-]`、1〜128 文字、大文字小文字無視で一意。
     変更箇所は `features/tt/internal/kdb/backlog/filename.go` の `MaxFileNameLen`・`fileNameRE`。
   - `backlog:3824560e-f931-4ef4-b3a2-a8fb1e26ae7a`: `add` の `--file-name` を必須にする。
     変更箇所は `ops_crud.go` の `Add` の `f.Need(...)`。
2. **`backlog:5316cfe5-0771-42ab-9cd5-9d15eea432fb`（論理キー衝突時の自動再採番）は本方針で不要になった。**
   計画の完了時に、取り下げ（`resolve --state 取り下げ`）にしてよいかを、実装完了の報告で確認する。
3. **破壊的な変更が 3 つある。**
   - `add` が `--file-name` なしでは失敗する（既存の自動化があれば直す。リポジトリ内でこのコマンドを呼ぶのは `create-backlog-item` スキルだけ）。
   - `pack` の結果 JSON から `chunk_count` が無くなり、`file_count`・`written`・`removed` が加わる。
   - `migrate-uuids` が出力する JSON から `local_id` が消える。
4. **`local_id` の番号が変わる。** リポジトリの既存 corpus を移行したあとの `restore` で、`local_id` は
   `(created_at, uuid)` の順に振り直される。既存 5 件は同じ日付なので、`uuid` の辞書順になる。
   文書の参照は `backlog:<uuid>` なので壊れない。
5. **移行した corpus を commit すると、本仕様の検討中にローカルで足した backlog 項目（`005`〜`007`）も共有される。**
   意図どおりかを、移行の前に確認する。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| 識別子の整理: テーブルの主キーは DB のみ、ファイルに保存しない | `item.go` の `Record`（`local_id` を持たない型）、`itemsio.go`、`corpus.go`、`ops_pipeline.go`（dump・data は `Record`） |
| R1: 1 レコード 1 ファイル `items/<file_name>.json`、オブジェクト、`local_id` なし、列順、整形、平ら、書き直さない、対応しない `*.json` を削除 | `corpus.go` の `Pack`・`writeIfChanged`、`itemsio.go` の `CanonicalRecordBytes` |
| R2: `file_name` 列、NOCASE ユニーク索引、uuid 索引維持、旧 DB の列追加・埋め戻し | `schema.sql`、`store.go` の `Open`・`migrateSchema`・`GetByFileName` |
| R3: `file_name` の規則（ASCII、1〜128、先頭末尾のドット、予約名、一意は NOCASE、違反は終了コード 2） | `filename.go` の `CheckFileName`、`ops_crud.go`、`corpus.go` の読み込み検証 |
| R4: `add --file-name` 必須、重なりは終了コード 1 と案内付き失敗 JSON、`update --file-name`、`get --file-name`、`update`/`resolve` の `--uuid`、`list --match` の対象に `file_name` | `ops_crud.go`（`selectItem`・`fileNameConflictErr`）、`listfilter.go` |
| R5: `file_name` を持たないレコードは uuid を名前にする（旧チャンク、`import-md`、旧 DB） | `item.go` の `NormRecord`、`importmd.go`、`store.go` の `migrateSchema` |
| R6: manifest を固定内容、`content_hash` を計算、読み込みの個別検証、旧形式の読み込みと `pack` での移行 | `corpus.go`（`manifestV2`・`ContentHashOf`・`ReadCorpus`・`readLegacyChunks`・`Pack`） |
| R7: 日付順（`created_at`、同日は `file_name`）、`--sort file_name` | `item.go` の `SortItems`・`SortRecords`、`store.go` の `ListAll`、`listfilter.go` |
| R8: merge は uuid で同一性、`file_name` 競合の報告、同 uuid・異 `file_name` は重複、`distill` の検証項目、論理キーの判定の廃止、`restore`/`pack` の拒否 | `collapse.go`、`merge.go`、`ops_pipeline.go` |
| R9: `local_id` を保存せず、restore で `(phase, branch)` ごとに `(created_at, uuid)` の順で `000` から振り直す | `item.go` の `AssignLocalIDs`、`store.go` の `ReplaceRecords`、`ops_pipeline.go` の `restoreInto` |
| R10: スキルとヘルプの更新 | `procedures/create-backlog-item.md`（REPO と BASE）、`kdb_backlog_help.go` |
| R11: 既存 corpus の移行、`dirty: false`、旧形式を新形式へ移すテスト | Step 14（移行コマンド）、`pipeline_test.go` と `tt_kdb_backlog_test.go` の旧形式の試験 |
| 設計上の決定: 参照は `backlog:<uuid>`、`local_id` を参照に使わない | スキル本文、ヘルプ（add の出力の説明） |
| 非ゴール: `local_id` を保存しない、日本語のファイル名を許さない、同じ uuid の 2 ファイルを自動統合しない | `corpus.go`（`local_id` を含むファイルは拒否）、`filename.go`、`merge.go`（競合として報告） |
| 検証シナリオ 1〜16 | 「Verification Plan」の対応表 |
| 確認事項 Q1（決着）: `phase` と `branch` は保存、`local_id` は保存しない | `Record` に `Phase`・`Branch` を持たせ、`LocalID` を持たせない |
| 任意要件（`rename-suggest`、`file_name` の変更履歴） | 先送り。仕様で「本仕様の範囲外」とされているため実装しない |

## Proposed Changes

パッケージの略称: `BL` = `features/tt/internal/kdb/backlog`。依存関係の順（型、検証、読み書き、DB、操作、CLI の文言）に並べる。
テストを先に書く（TDD）。同じコンポーネントの中では `_test.go` を先に記述する。

### 1. 型と検証（`BL`）

#### [NEW] `features/tt/internal/kdb/backlog/filename_test.go`

*   **Description**: `CheckFileName` の表駆動試験。
*   **Technical Design**:
    ```go
    func TestCheckFileName(t *testing.T) {
        long128 := strings.Repeat("a", 128)
        cases := []struct {
            name    string
            in      string
            wantErr bool
        }{
            {"simple", "acs-implicit-tag-keeps-baseline", false},
            {"mixed case", "Acs.Implicit_Tag-1", false},
            {"uuid", "550e8400-e29b-41d4-a716-446655440000", false},
            {"128 chars", long128, false},
            {"129 chars", long128 + "a", true},
            {"empty", "", true},
            {"japanese", "日本語", true},
            {"space", "a b", true},
            {"slash", "a/b", true},
            {"backslash", `a\b`, true},
            {"leading dot", ".hidden", true},
            {"trailing dot", "name.", true},
            {"reserved CON", "CON", true},
            {"reserved lower nul", "nul", true},
            {"reserved with ext part", "com1.backup", true},
            {"reserved prefix only is ok", "console", false},
            {"lpt9", "LPT9", true},
        }
        // each wantErr case: CodeOf(err) == 2 (usage error); message contains the offending value
    }
    ```

#### [NEW] `features/tt/internal/kdb/backlog/filename.go`

*   **Description**: `file_name` の規則を 1 か所に集める。
*   **Technical Design**:
    ```go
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
    func CheckFileName(s string) error

    // FileNameKey is the case-insensitive comparison key of a file_name.
    func FileNameKey(s string) string { return strings.ToLower(s) }

    // RecordFileName returns the corpus file name of a file_name ("<file_name>.json").
    func RecordFileName(fileName string) string { return fileName + ".json" }
    ```
*   **Logic**: 次の順に検査し、最初に当たった理由を `usageErr("invalid file_name '%s' (%s)", ...)` で返す。
    1. 空: 「must not be empty」
    2. 文字種: `fileNameRE` に合わない（「allowed: ASCII letters, digits, dot, underscore, hyphen」）
    3. 長さ: `len(s) > MaxFileNameLen`（ASCII なのでバイト数で数える）
    4. 先頭が `.`、または末尾が `.`
    5. 予約名: `strings.ToLower(s)` の最初の `.` より前の部分が `reservedFileNames` にある（`com1.backup` も拒否。`console` は拒否しない）

#### [MODIFY] [features/tt/internal/kdb/backlog/item_test.go](features/tt/internal/kdb/backlog/item_test.go)

*   **Description**: `NormItem` の試験を `NormRecord` に置き換え、`Record` と `Item` の変換、`AssignLocalIDs`、並びの試験を足す。
*   **Technical Design（試験関数）**:
    *   `TestNormRecord_DefaultsAndTypes`: 入力 `{"phase":"p","branch":"b","local_id":"7","uuid":"U","title":"t","state_date":"","kind":nil,"problem":true}`。
        期待: `Record` に `local_id` の値が現れない（型に項目が無い）、`State == "未確認"`、`StateDate == nil`、`Problem == "True"`、`FileName == "U"`（uuid が既定）。
    *   `TestNormRecord_FileNameKeptWhenPresent`: `file_name` が空でなければ uuid で置き換えない。空文字なら uuid になる。
    *   `TestNormRecord_RejectsNested`: 配列・オブジェクトの値はエラー（既存どおり）。
    *   `TestRecordItemConversion`: `Item.Record()` は `LocalID` を落とす。`Record.ToItem("007")` は `LocalID == "007"` で他の列が一致する。`StateDate` の nil と空文字の違いが往復で保たれる。
    *   `TestAssignLocalIDs`（表駆動）:
        1. 同じ `(phase, branch)` の 3 件（`created_at` が `2026-11-02`、`2026-11-01`、`2026-11-01`。後の 2 件は uuid が `aaaa...` と `bbbb...`）。期待: 古い日付で uuid の小さい順に `000`、`001`、最も新しい日付が `002`。
        2. 別の `(phase, branch)` は `000` から振り直される。
        3. uuid の大文字小文字が順序に影響しない（小文字化して比べる）。
        4. 同じ入力を 2 回渡すと同じ結果（決定的）。入力の並びを入れ替えても同じ結果。
        5. 1001 件で `local_id` が `1000`（4 桁）になる。
    *   `TestSortItemsAndRecords_DateOrder`: `created_at` の昇順、同じ日は `file_name` の小文字化した昇順、さらに同じなら uuid の昇順。
    *   `TestValidators`: 既存を維持（`CheckLocalID` などは DB の表示番号の検証として残る）。
    *   `TestRecordEqual_NullVersusEmptyStateDate`: 既存の `TestItemEqual_...` を `Record` に対して行う。

#### [MODIFY] [features/tt/internal/kdb/backlog/item.go](features/tt/internal/kdb/backlog/item.go)

*   **Description**: ファイル用の `Record`（`local_id` なし）と DB 用の `Item`（`local_id` あり、`file_name` 追加）を分ける。
*   **Technical Design**:
    ```go
    // Columns is the column order of the items table (DB view). file_name is last so
    // that "ALTER TABLE ... ADD COLUMN" on an old database keeps the same order.
    var Columns = []string{
        "phase", "branch", "local_id", "slug", "title", "state", "state_date", "kind",
        "ask_to", "due", "origin", "decision", "problem", "current_handling", "options",
        "questions", "after_decision", "history", "created_at", "updated_at", "uuid", "file_name",
    }

    // RecordColumns is the key order of every stored/exchanged record (corpus file,
    // dump, data/items.json). It has no local_id: the table primary key is never saved.
    var RecordColumns = []string{
        "phase", "branch", "file_name", "slug", "title", "state", "state_date", "kind",
        "ask_to", "due", "origin", "decision", "problem", "current_handling", "options",
        "questions", "after_decision", "history", "created_at", "updated_at", "uuid",
    }

    // SortKeys are the keys accepted by list --sort.
    var SortKeys = []string{"local_id", "updated_at", "created_at", "state", "title", "file_name"}

    const FormatVersion = 2        // corpus manifest format version written by Pack
    const LegacyFormatVersion = 1  // chunked corpus, read only
    // ChunkSize is removed.

    // Item is one backlog row as the database sees it. Field order equals Columns
    // (the JSON order of the CLI output).
    type Item struct {
        Phase, Branch, LocalID, Slug, Title, State string  // json: phase, branch, local_id, slug, title, state
        StateDate *string                                  // json: state_date (nil is JSON null)
        Kind, AskTo, Due, Origin, Decision, Problem string
        CurrentHandling, Options, Questions, AfterDecision, History string
        CreatedAt, UpdatedAt, UUID string
        FileName string                                   // json: file_name (new, last)
    }
    // (写す際は既存どおり 1 項目 1 行、各項目に json タグを付ける)

    // Record is one backlog record as stored in the corpus and exchanged by
    // dump/merge/pack/unpack/restore. The identity of a record is its UUID.
    type Record struct {
        Phase           string  `json:"phase"`
        Branch          string  `json:"branch"`
        FileName        string  `json:"file_name"`
        Slug            string  `json:"slug"`
        Title           string  `json:"title"`
        State           string  `json:"state"`
        StateDate       *string `json:"state_date"`
        Kind            string  `json:"kind"`
        AskTo           string  `json:"ask_to"`
        Due             string  `json:"due"`
        Origin          string  `json:"origin"`
        Decision        string  `json:"decision"`
        Problem         string  `json:"problem"`
        CurrentHandling string  `json:"current_handling"`
        Options         string  `json:"options"`
        Questions       string  `json:"questions"`
        AfterDecision   string  `json:"after_decision"`
        History         string  `json:"history"`
        CreatedAt       string  `json:"created_at"`
        UpdatedAt       string  `json:"updated_at"`
        UUID            string  `json:"uuid"`
    }

    func (it Item) Record() Record                 // drops LocalID
    func (r Record) ToItem(localID string) Item    // sets LocalID
    func RecordsOf(items []Item) []Record
    func (r Record) Equal(o Record) bool           // same rule as the old Item.Equal (nil state_date != "")
    func (it Item) Equal(o Item) bool              // unchanged semantics, now includes FileName

    // NormRecord builds a Record from a decoded JSON object. "local_id" and unknown
    // keys are ignored. Missing/null columns become "" (state defaults to 未確認,
    // state_date to nil). file_name defaults to uuid when missing or empty.
    func NormRecord(m map[string]any) (Record, error)

    // SortRecords / SortItems sort by created_at, then lower-cased file_name, then
    // lower-cased uuid (stable copy).
    func SortRecords(recs []Record) []Record
    func SortItems(items []Item) []Item

    // AssignLocalIDs gives every record a table primary key. Records are grouped by
    // (phase, branch); inside a group they are ordered by created_at, then lower-cased
    // uuid, and numbered "000", "001", ... (fmt.Sprintf("%03d", i)).
    func AssignLocalIDs(recs []Record) []Item
    ```
*   **Logic**:
    *   `NormRecord` は旧 `NormItem` と同じ変換（入れ子の拒否、`scalarString`、`state_date` の nil 規則）を `RecordColumns` に対して行う。`local_id` のキーは読まない。
    *   `file_name` が欠落、null、または空なら `uuid` の値を使う。`uuid` も空なら空のまま（`FindProblems` と `CheckStorable` が報告する）。
    *   `Key`・`KeyOf(Item)`・`Key.String()` は DB の `Item` 用に残す（`importmd.go` の `Keys` に使う）。`keyLess` と `Item` 向けの論理キー順の並べ替えは削除する。
    *   `NormItem`・`ParseItems` は削除する（`Record` 版に置き換え）。

### 2. 読み書き（`BL`）

#### [MODIFY] [features/tt/internal/kdb/backlog/pipeline_test.go](features/tt/internal/kdb/backlog/pipeline_test.go)

*   **Description**: チャンク・`content_hash`・論理キーを前提にした試験を、新形式の試験に書き直す。ヘルパー `mkItem` は `mkRecord(phase, branch, fileName, title)` に置き換える（`UUID: NewUUID()`、`CreatedAt: "2026-11-18"`、`StateDate: StrPtr("2026-11-18")`、`FileName` 引数）。旧形式の corpus を作るヘルパー `writeLegacyCorpus(t, dir, recs)`（1 チャンクに 100 件、`local_id` を連番で付けた配列を書き、manifest に `kdb`・`format_version: 1`・`content_hash`・`generated_at`・`chunk_size: 100`・`chunks[]`（`path`・`kind`・`count`・`sha256 = SHA256LF(file)`）を書く。`content_hash` は各 `sha256` の連結の SHA-256）を足す。
*   **Technical Design（試験関数。上から順に、下位から積み上げる）**:
    1. `TestCollapse_ByUUID`: 同じ uuid・同じ内容は 1 件に畳む（`collapsed == 1`）。同じ uuid で内容が違えば両方残し、`conflicts` に小文字の uuid が 1 件。uuid の大文字小文字違いは同一とみなす。uuid が空のレコードは互いに畳まない。出力は初出順。
    2. `TestFindProblems`: 空の phase、不正な state、空の title、不正な kind、空 uuid、不正 uuid、重複 uuid（大文字小文字違い）、`file_name` の空、形式違反（`"a b"`）、重複（`"Abc"` と `"abc"`、別 uuid）。各 `Problem.Key` は `file_name`（空なら uuid）。正常なレコードは何も報告されない。
    3. `TestFileNameConflicts`: 別 uuid で大文字小文字を除いて同じ名前の組が `FileNameConflict` として 1 件、`Items` に双方の uuid・title・file_name。同じ uuid は組にならない。名前順で決定的。
    4. `TestCanonicalRecordBytes_Golden`: 単一オブジェクトの整形を、期待する文字列そのもので比べる。
        ```text
        {
          "phase": "p",
          "branch": "b",
          "file_name": "f",
          "slug": "",
          "title": "日本語 \"q\" <&>",
          "state": "未確認",
          "state_date": null,
          "kind": "",
          "ask_to": "",
          "due": "",
          "origin": "",
          "decision": "",
          "problem": "a\nb\u0001",
          "current_handling": "",
          "options": "",
          "questions": "",
          "after_decision": "",
          "history": "",
          "created_at": "",
          "updated_at": "",
          "uuid": ""
        }
        ```
        （末尾は LF 1 つ。`local_id` が出ない。配列形 `CanonicalRecordArrayBytes` は同じオブジェクトを 2 文字ずつ字下げし、空なら `[]\n`。）
    5. `TestContentHashOf`: 入力の並びに依存しない。内容 1 つの変更で変わる。`file_name` の変更で変わる。定義どおりに独立に計算した値と一致する（`file_name + "\n" + SHA256Hex(CanonicalRecordBytes(r)) + "\n"` を、`file_name` の小文字化の昇順で連結し、SHA-256）。0 件でも定義された値（空文字列の SHA-256）になる。
    6. `TestPack_OneFilePerRecord`: 205 件を `Pack`。`items/` に 205 個の `<file_name>.json`。`chunk-*.json` が無い。`manifest.json` が `manifestV2` とバイト単位で一致。各ファイルが 1 つの JSON オブジェクトで、`local_id` の文字列を含まない。`PackResult{ItemCount: 205, FileCount: 205, Written: 205, Removed: 0}`。
    7. `TestPack_Idempotent`: 2 回目の `Pack`（入力の順を入れ替え）で `Written == 0`、`Removed == 0`、`ContentHash` が同じ、全ファイルの更新時刻が不変（1 回目の記録と比較）、manifest のバイト列が不変。
    8. `TestPack_AddingRecordTouchesOnlyThatFile`: 3 件を `Pack` してから 4 件目を足して `Pack`。`Written == 1`、manifest のバイト列が不変、既存 3 ファイルの更新時刻が不変。
    9. `TestPack_RemovesStaleAndLegacyFiles`: `items/` に旧 `chunk-0000.json`、対応しない `stale.json`、`NOTES.txt` を置いて `Pack`。`chunk-0000.json` と `stale.json` が消え、`NOTES.txt` は残り、`Removed == 2`。
    10. `TestPack_RenameRemovesOldFile`: `file_name: "Abc"` で `Pack` したあと、同じ uuid の `file_name: "abc"`（大文字小文字だけの変更）で `Pack`。`items/` を `os.ReadDir` で読むと `abc.json` だけが実在の名前で並ぶ（大文字小文字を区別するファイルシステムでも、しないものでも同じ結果）。続けて `file_name: "xyz"` に変えると `abc.json` が消えて `xyz.json` だけになる。
    11. `TestPack_RejectsInvalidInputBeforeWriting`: 重複 uuid、同じ uuid で内容違い、`file_name` の大文字小文字違い重複、不正な `file_name`。いずれも `CodeOf(err) == 1`。`items/` にもファイルが 1 つも作られない（検証が書き込みより前）。
    12. `TestReadCorpus_V2RoundTrip`: `Pack` してから `ReadCorpus`。戻り値が `SortRecords(入力)` と等しい（`state_date` の nil が保たれる）。ハッシュが `ContentHashOf` と一致。`Unpack` が書く配列を `ReadRecords` で読み直しても等しい。
    13. `TestReadCorpus_RejectsBadV2Files`（表駆動。いずれも `Pack` した corpus のファイルを壊し、エラーに壊したファイル名が含まれる）: 中身の `file_name` がファイル名と違う、`local_id` キーが書かれている、トップレベルが配列、不正な JSON、別ファイルと uuid が同じ、別ファイルと `file_name` が大文字小文字違いで同じ（別のファイル名で中身を同じ名前にして `file_name` 不一致として報告されることも含む）、ファイル名が規則違反、v2 の corpus に旧 `chunk-0000.json` が残っている（「legacy chunk file」と案内）。
    14. `TestReadCorpus_ManifestProblems`: manifest 無し（`manifest not found` を含む）、`kdb` が `backlog` でない、`format_version` が 1 でも 2 でもない、不正な JSON。
    15. `TestReadCorpus_CRLFCheckoutStillReads`: レコードファイルを CRLF に書き換えても読める。直後の `Pack` は書き直さない（`Written == 0`）。
    16. `TestReadCorpus_LegacyV1`: `writeLegacyCorpus` で 205 件（3 チャンク）。`ReadCorpus` が 205 件を返し、各 `file_name == uuid`、`local_id` は読み捨て。チャンクの sha256 を壊すと `sha256 mismatch`、件数を壊すと `count mismatch`、`content_hash` を壊すと `content_hash does not match`。`Pack(読み込んだレコード, 同じ dir)` のあと、`chunk-*.json` が無く、manifest が `manifestV2`、`items/<uuid>.json` が 205 個。
    17. `TestMergeRecords_*`:
        *   `UnionAndPrefer`: 同じ uuid・内容違い（`Title`）が 1 件の競合（`Conflicts == [uuid]`、`ConflictCount == 1`、両方残る）。`prefer "tmp"` は tmp 側、`prefer "data"` は data 側を残し競合 0、競合なしなら日付順に並ぶ。`prefer "bogus"` は終了コード 2。
        *   `IdenticalCollapsed`: 同一レコードは 1 件（`Collapsed == 1`）。
        *   `SameUUIDDifferentFileName`: 同じ uuid で `file_name` だけ違う 2 件は uuid の競合（`prefer` で解ける）。
        *   `DifferentUUIDSameFileName`: 別 uuid で `file_name` が `"X"` と `"x"`。`FileNameConflicts` が 1 件（双方の uuid・title・file_name を含む）、`ConflictCount == 1`、`prefer` を付けても解けない、両方残る。
        *   `NoLocalIDInvolved`: 別の uuid で、同じ `(phase, branch)` の 2 件は、`file_name` が違えば競合にならない。
    18. `TestMergeFiles_ConflictWritesAndReturnsErr`: 競合時に統合結果が書かれ（両方残る）、`ErrMergeConflict` を返す。
    19. `TestReadRecords_BOMEmptyAndMissing`: BOM 付き・空・存在しない・オブジェクト 1 つ・要素が配列、の扱い（既存どおり）。`local_id` を含む旧形式の要素は読めて `local_id` が捨てられる。
    20. `TestListFilter`: 既存の観点に加えて、`--match` が `file_name` に当たる、`--sort file_name`、`--sort local_id` が `(phase, branch, local_id)` の順、既定の並びが日付順、`Order: "desc"` の反転。
*   **Verification Point**: `go build` は通り、これらの試験がコンパイルできない（未定義）か期待不一致で失敗する（レッド）。

#### [MODIFY] [features/tt/internal/kdb/backlog/itemsio.go](features/tt/internal/kdb/backlog/itemsio.go)

*   **Description**: 配列の読み書きを `Record` に切り替え、単一オブジェクトの整形を足す。
*   **Technical Design**:
    ```go
    func ParseRecords(raw []byte, source string) ([]Record, error)   // JSON array; "local_id" ignored
    func ParseRecordObject(raw []byte, source string) (map[string]any, error) // exactly one JSON object
    func ReadRecords(path string) ([]Record, error)                   // missing/empty file -> no records; "-" is stdin
    func WriteRecords(path string, recs []Record) error               // canonical array
    func CanonicalRecordBytes(r Record) []byte                        // one object, indent 2, trailing LF
    func CanonicalRecordArrayBytes(recs []Record) []byte              // array, indent 2, trailing LF ("[]\n" when empty)
    func CompactRecordArrayBytes(recs []Record) ([]byte, error)       // one compact JSON line (dump format)
    func recordValues(r Record) []string                              // RecordColumns order (state_date "" when nil)
    ```
*   **Logic**:
    *   `writeRecordObject(b *strings.Builder, r Record, base string)` が 1 つのオブジェクトを書く。`base` は括弧の字下げ（単一ファイルは `""`、配列の要素は `"  "`）、項目はその内側に 2 文字足して字下げする。項目は `RecordColumns` の順。`state_date` が nil のときだけ `null`、それ以外は `writePyString`。区切りのカンマと改行は旧 `CanonicalArrayBytes` と同じ規則。
    *   `ParseRecordObject` は、トップレベルがオブジェクトでなければ `bizErr("%s must contain a single JSON object")`、末尾に余計なデータがあれば既存と同じ「trailing data」エラー。BOM は除く。
    *   `readRawInput`・`parseRawObjects`・`writePyString`・`writeFileBytes`・`utf8BOM` は維持する。
    *   `ReadItems`・`WriteItems`・`CanonicalArrayBytes`・`CompactArrayBytes`・`itemValues`・`ParseItems` は削除する。DB 用の値の並び（`Columns` 順）は `store.go` の `itemValues` に移す。

#### [NEW] `features/tt/internal/kdb/backlog/filename_conflict.go`（`collapse.go` に同居させてよい）

*   **Description**: ユニーク制約の違反を表す型。
*   **Technical Design**:
    ```go
    // ConflictParty identifies one side of a conflict.
    type ConflictParty struct {
        UUID     string `json:"uuid"`
        Title    string `json:"title"`
        FileName string `json:"file_name"`
    }

    // FileNameConflict is a group of records with different uuids whose file_name
    // is equal ignoring case.
    type FileNameConflict struct {
        FileName string          `json:"file_name"` // lower-cased key
        Items    []ConflictParty `json:"items"`
    }

    func FileNameConflicts(recs []Record) []FileNameConflict // sorted by FileName; items in input order
    ```
*   **Logic**: `FileNameKey(r.FileName)` ごとにグループ化し、グループ内の uuid（小文字）が 2 種類以上あるものだけを返す。`file_name` が空のレコードは対象にしない。

#### [MODIFY] [features/tt/internal/kdb/backlog/collapse.go](features/tt/internal/kdb/backlog/collapse.go)

*   **Description**: 同一性を uuid に変え、検証項目に `file_name` を加える。
*   **Technical Design**:
    ```go
    func Collapse(recs []Record) (out []Record, collapsed int, conflicts []string)
    func FindProblems(recs []Record) []Problem
    func CheckStorable(recs []Record) error
    func Label(r Record) string // file_name, else uuid, else "(unidentified)"
    ```
*   **Logic**:
    *   `Collapse`: 同一性キーは `strings.ToLower(r.UUID)`。uuid が空のレコードは `fmt.Sprintf("\x00#%d", index)` をキーにして互いに畳まない。既存の `seen`/`order` の方式（同一キーで内容が同じなら `collapsed++`、違えば追加して `conflicts` に（初出順で一度だけ）小文字の uuid を足す）を維持する。出力は初出順。
    *   `FindProblems`: 各レコードについて、`phase` か `branch` が空なら `"empty phase or branch"`、不正な state、不正な kind（空は許す）、空 title、空 uuid、不正な uuid 形式、`file_name` が空なら `"empty file_name"`、それ以外は `CheckFileName` が返した理由で `"invalid file_name: <理由>"`。続けて、小文字化した uuid の重複（`Key` は双方の `Label` を `", "` で連結、文は `"duplicate uuid: <uuid>"`）、`FileNameConflicts` の各組（`Key` は双方の uuid を連結、文は `"duplicate file_name (case-insensitive): <名前>"`）。`Problem.Key` は `Label(r)`。
    *   `CheckStorable`: `Pack` と `restore` が書き込み・DB 置換の前に呼ぶ。次の順に最初の失敗を `bizErr` / `bizErrExtra` で返す。
        1. 各レコードの `CheckFileName(r.FileName)` が失敗: `bizErr("record %s has an invalid file_name: %v", Label(r), err)`。
        2. uuid（小文字）の重複: `bizErrExtra({"conflicts": [uuid...]}, "duplicate uuid in input: ...; run distill first")`。
        3. `FileNameConflicts` が空でない: `bizErrExtra({"file_name_conflicts": fnc}, "duplicate file_name (case-insensitive) across different uuids: <名前の一覧>; rename one of them with 'tt kdb backlog update --uuid <uuid> --file-name <new name>'")`。
    *   `hasKey`・`keyStrings`（`Key` 用）は不要になれば削除する。

#### [MODIFY] [features/tt/internal/kdb/backlog/merge.go](features/tt/internal/kdb/backlog/merge.go)

*   **Technical Design**:
    ```go
    type MergeSummary struct {
        DataBefore        int                `json:"data_before"`
        TmpCount          int                `json:"tmp_count"`
        Count             int                `json:"count"`
        Collapsed         int                `json:"collapsed"`
        ConflictCount     int                `json:"conflict_count"`     // len(Conflicts) + len(FileNameConflicts)
        Conflicts         []string           `json:"conflicts"`          // uuids: same uuid, different content
        FileNameConflicts []FileNameConflict `json:"file_name_conflicts"`
        Prefer            string             `json:"prefer"`
    }
    func MergeRecords(data, tmp []Record, prefer string) ([]Record, MergeSummary, error)
    func MergeFiles(tmpPath, dataPath, outPath, prefer string) (MergeSummary, error)
    ```
*   **Logic**:
    *   `prefer` が `""`・`"tmp"`・`"data"` 以外なら `usageErr("--prefer must be tmp or data")`。
    *   同一性は小文字の uuid（空の uuid は対象外）。`prefer == "tmp"` なら、tmp 側に同じ uuid がある data 側のレコードを落とす。`prefer == "data"` なら逆。
    *   data、tmp の順に結合して `Collapse`。`FileNameConflicts(merged)` を求める。競合が 0 件のときだけ `SortRecords`。`Conflicts` と `FileNameConflicts` は空でも `[]`（JSON の `null` にしない）。
    *   `MergeFiles` は `ReadRecords`・`WriteRecords` を使い、競合があっても統合結果を書き、`ErrMergeConflict` を返す（既存の挙動）。

#### [MODIFY] [features/tt/internal/kdb/backlog/errors.go](features/tt/internal/kdb/backlog/errors.go)

*   `ErrMergeConflict` のメッセージを `"merge conflict: same uuid with different content, or duplicate file_name"` に変える。

#### [MODIFY] [features/tt/internal/kdb/backlog/corpus.go](features/tt/internal/kdb/backlog/corpus.go)

*   **Description**: corpus を 1 レコード 1 ファイルにする。チャンクの生成（`BuildChunks`）、manifest の生成（`manifestBytes`）、`chunkNameRE`、`Chunk`、`safeChunkPath` の書き出し側を削除し、旧チャンクの読み込みだけを残す。
*   **Technical Design**:
    ```go
    // manifestV2 is the whole content of manifest.json written by Pack. It never changes
    // while records are added or edited, so it cannot conflict in Git.
    const manifestV2 = "{\n  \"kdb\": \"backlog\",\n  \"format_version\": 2\n}\n"

    var legacyChunkRE = regexp.MustCompile(`^chunk-\d{4}\.json$`)

    // Manifest is manifest.json (format 2 uses only KDB and FormatVersion; format 1 uses all).
    type Manifest struct {
        KDB           string          `json:"kdb"`
        FormatVersion int             `json:"format_version"`
        ContentHash   string          `json:"content_hash,omitempty"`
        GeneratedAt   string          `json:"generated_at,omitempty"`
        ChunkSize     int             `json:"chunk_size,omitempty"`
        Chunks        []ManifestChunk `json:"chunks,omitempty"`
    }
    type ManifestChunk struct { Path, Kind string; Count int; SHA256 string } // json: path, kind, count, sha256 (unchanged)

    type PackResult struct {
        ItemCount   int    `json:"item_count"`
        FileCount   int    `json:"file_count"`
        Written     int    `json:"written"`
        Removed     int    `json:"removed"`
        ContentHash string `json:"content_hash"`
        Corpus      string `json:"corpus"`
    }
    type UnpackResult struct { ItemCount int; ContentHash, Out string } // json unchanged

    func ContentHashOf(recs []Record) string
    func Pack(recs []Record, corpusDir string) (PackResult, error)
    func ReadCorpus(corpusDir string) ([]Record, string, error)
    func Unpack(corpusDir, outJSON string) (UnpackResult, error)
    func LoadManifest(corpusDir string) (*Manifest, error)  // (nil, nil) when absent; unchanged
    func SHA256Hex(data []byte) string                      // unchanged
    func SHA256LF(data []byte) string                       // unchanged (legacy chunk verification)
    func writeIfChanged(path string, data []byte) (bool, error)
    ```
*   **Logic**:
    *   `ContentHashOf(recs)`: `SortRecords` ではなく `file_name` の小文字化の昇順（同じなら uuid の昇順）に並べ、各レコードについて `r.FileName + "\n" + SHA256Hex(CanonicalRecordBytes(r)) + "\n"` を `strings.Builder` に連結し、`SHA256Hex([]byte(連結))` を返す。`local_id` は入力に存在しない。
    *   `writeIfChanged(path, data)`: 既存ファイルを読めて、`bytes.ReplaceAll(既存, "\r\n", "\n")` が `data` と等しければ `false`（書かない）。それ以外は `writeFileBytes` で書いて `true`。
    *   `Pack(recs, corpusDir)`:
        1. `_, collapsed, conflicts := Collapse(recs)`。`collapsed > 0 || len(conflicts) > 0` なら `bizErrExtra({"conflicts": conflicts, "collapsed": collapsed}, "duplicate uuids in input; run distill first")`。
        2. `CheckStorable(recs)`。失敗したらそのまま返す（ここまでファイルに触れない）。
        3. `items/` を `os.MkdirAll`。`wanted := map[string]bool{}`（キーは `RecordFileName(r.FileName)`、大文字小文字を区別する完全一致）。
        4. `os.ReadDir(items)` で、ディレクトリでなく名前が `.json` で終わり、`wanted` に無いものを `os.Remove`（旧 `chunk-NNNN.json` と、名前変更・大文字小文字だけの変更で古くなったファイルを含む）。件数を `Removed` に数える。`.json` 以外のファイルは触らない。
        5. 各レコードを `writeIfChanged(items/<file_name>.json, CanonicalRecordBytes(r))`。書いた件数を `Written` に数える。
        6. `writeIfChanged(manifest.json, []byte(manifestV2))`。
        7. `PackResult{ItemCount: len(recs), FileCount: len(recs), Written, Removed, ContentHash: ContentHashOf(recs), Corpus: corpusDir}`。
    *   `ReadCorpus(corpusDir)`:
        1. `LoadManifest`。`nil` なら `bizErr("corpus manifest not found: <path>")`。`KDB != "backlog"` なら `bizErr("manifest kdb is not backlog")`。
        2. `switch m.FormatVersion`: `1` は `readLegacyChunks`、`2` は `readRecordFiles`、それ以外は `bizErr("unsupported corpus format_version %d")`。
        3. どちらも `[]Record` を得て、`return SortRecords(recs), ContentHashOf(recs), nil`。
    *   `readLegacyChunks(corpusDir, m)`: 既存の `ReadCorpus` のチャンクの検証（`safeChunkPath`、ファイルの存在、`SHA256LF(data) == ch.SHA256`、`ParseRecords` の件数が `ch.Count`、全体の `content_hash`）をそのまま行い、エラー文も維持する（`chunk sha256 mismatch`、`chunk count mismatch`、`manifest content_hash does not match chunks`、`missing chunk`、`unsafe chunk path`）。`ParseRecords` は `local_id` を捨て、`file_name` を uuid で補う。
    *   `readRecordFiles(corpusDir)`: `items/` を `os.ReadDir`（ディレクトリが無ければ 0 件）。ディレクトリを除く。名前が `.json` で終わらないものは無視。各 `.json` について:
        - 名前が `legacyChunkRE` に合うものは `bizErr("legacy chunk file %s found in a format_version 2 corpus; its records must exist as per-record files; delete it with git rm after checking", name)`。
        - 中身を読み、`ParseRecordObject`。`m["local_id"]` のキーがあれば `bizErr("%s: local_id must not be stored in corpus files", name)`。
        - `NormRecord(m)`。`want := strings.TrimSuffix(name, ".json")`。`r.FileName != want` なら `bizErr("%s: file_name %q does not match the file name", name, r.FileName)`。`CheckFileName(want)` が失敗したら `bizErr("%s: %v", name, err)`。
        - すべて読んだあと、uuid の重複（小文字）と `file_name` の重複（`FileNameConflicts`）を検査し、どちらかがあれば、該当するファイル名を含む `bizErr`。
    *   `Unpack(corpusDir, outJSON)`: `ReadCorpus` のあと `WriteRecords(outJSON, recs)`（`SortRecords` 済み）。`UnpackResult{ItemCount, ContentHash, Out}`。

### 3. DB（`BL`）

#### [MODIFY] [features/tt/internal/kdb/backlog/store_test.go](features/tt/internal/kdb/backlog/store_test.go)

*   **Technical Design（試験関数）**:
    *   `TestStore_UUIDAndNextID`: 既存に加え、`FileName` を持つ `Item` を `Insert`。同じ名前を大文字小文字だけ変えて `Insert` すると `UNIQUE` を含むエラー。`GetByFileName("ABC")` が `abc` の行を返す（大文字小文字無視）。存在しない名前は `ok == false`。
    *   `TestStore_OpenMigratesLegacyDB`: `database/sql` と `modernc.org/sqlite`（`_ "modernc.org/sqlite"`）で、旧スキーマ（`file_name` 列なし、`PRIMARY KEY (phase, branch, local_id)`、`items_uuid` 索引）の DB ファイルを手で作り 2 行を入れる。`Open` したあと、`PRAGMA table_info(items)` に `file_name` があり、2 行とも `file_name == uuid`。同じ名前で `Insert` すると `UNIQUE` で失敗（索引ができている）。`ListAll` が 2 件を返す。もう一度 `Open` しても失敗せず、何も変わらない。
    *   `TestStore_UpdateReplaceAllAndList`: 並びの期待を「`created_at` の昇順、同日は `file_name` の小文字化の昇順」に直す。重複キーの `ReplaceAll` の失敗はロールバックされる（既存）。`file_name` の重複を含む `ReplaceAll` も失敗してロールバックされる。
    *   `TestStore_ReplaceRecordsAssignsLocalIDs`: 同じ `(phase, branch)` の 3 件と別 `(phase, branch)` の 1 件を `ReplaceRecords`。`GetByUUID` で `local_id` が `AssignLocalIDs` の規則どおり。もう一度同じ入力で `ReplaceRecords` しても `local_id` が変わらない。
    *   `TestStore_DumpJSONRoundTrip`: `DumpJSON` の出力に文字列 `local_id` が含まれない。`ReadRecords` が `SortRecords(RecordsOf(items))` と等しい。
    *   `TestSchemaEmbedded`: `Schema()` に `items_file_name` と `COLLATE NOCASE` が含まれる。

#### [MODIFY] [features/tt/internal/kdb/backlog/schema.sql](features/tt/internal/kdb/backlog/schema.sql)

*   **Technical Design**:
    ```sql
    -- Backlog knowledge DB (SQLite cache). Applied by backlog.Open.
    -- The table primary key (phase, branch, local_id) is a position inside THIS database only.
    -- It is never written to corpus files, dump or data/items.json; restore reassigns local_id.
    -- uuid is the identity of a record (corpus file, dump, merge). file_name is the
    -- human-readable corpus file name, unique ignoring case.
    CREATE TABLE IF NOT EXISTS items (
      phase TEXT NOT NULL,
      branch TEXT NOT NULL,
      local_id TEXT NOT NULL,
      slug TEXT NOT NULL DEFAULT '',
      title TEXT NOT NULL DEFAULT '',
      state TEXT NOT NULL DEFAULT '未確認',
      state_date TEXT,
      kind TEXT NOT NULL DEFAULT '',
      ask_to TEXT NOT NULL DEFAULT '',
      due TEXT NOT NULL DEFAULT '',
      origin TEXT NOT NULL DEFAULT '',
      decision TEXT NOT NULL DEFAULT '',
      problem TEXT NOT NULL DEFAULT '',
      current_handling TEXT NOT NULL DEFAULT '',
      options TEXT NOT NULL DEFAULT '',
      questions TEXT NOT NULL DEFAULT '',
      after_decision TEXT NOT NULL DEFAULT '',
      history TEXT NOT NULL DEFAULT '',
      created_at TEXT NOT NULL DEFAULT '',
      updated_at TEXT NOT NULL DEFAULT '',
      uuid TEXT NOT NULL,
      file_name TEXT NOT NULL DEFAULT '',
      PRIMARY KEY (phase, branch, local_id)
    );
    CREATE UNIQUE INDEX IF NOT EXISTS items_uuid ON items(uuid);
    CREATE UNIQUE INDEX IF NOT EXISTS items_file_name ON items(file_name COLLATE NOCASE);
    ```

#### [MODIFY] [features/tt/internal/kdb/backlog/store.go](features/tt/internal/kdb/backlog/store.go)

*   **Technical Design**:
    ```go
    func Open(dbPath string) (*Store, error) // calls migrateSchema(db) BEFORE applying schemaSQL
    func migrateSchema(db *sql.DB) error
    func (s *Store) GetByFileName(name string) (Item, bool, error)  // WHERE file_name = ? COLLATE NOCASE
    func (s *Store) ReplaceRecords(recs []Record) error             // s.ReplaceAll(AssignLocalIDs(recs))
    func itemValues(it Item) []string  // Columns order; state_date "" when nil; file_name last
    ```
*   **Logic**:
    *   `migrateSchema`: `PRAGMA table_info(items)` を読む。行が 0 件（表が無い）なら何もしない（`schemaSQL` が作る）。`file_name` 列が既にあれば何もしない。表があり `file_name` 列が無いときだけ、1 つのトランザクションで `ALTER TABLE items ADD COLUMN file_name TEXT NOT NULL DEFAULT ''` と `UPDATE items SET file_name = uuid WHERE file_name = ''` を実行する（旧データのファイル名は uuid）。その後、`Open` が `schemaSQL` を適用して `items_file_name` 索引を作る。`schemaSQL` の `CREATE UNIQUE INDEX` は、列が揃ってから実行される。
    *   `scanItem` の `Scan` の末尾に `&it.FileName` を足す。`itemArgs` は `state_date`（7 番目、添字 6）の位置が変わらないことをそのまま使う。
    *   `ListAll` の SQL: `SELECT <colList> FROM items ORDER BY created_at, file_name COLLATE NOCASE, uuid`。
    *   `DumpJSON(path)`: `ListAll` の結果を `RecordsOf` で `Record` にし、`CompactRecordArrayBytes` で書く。
    *   `ReplaceAll`・`UpsertAll`・`Insert`・`Upsert`・`Update`・`GetByKey`・`GetByUUID`・`NextLocalID`・`Count` は、`Columns` に `file_name` が加わる以外は変えない。`Update` は主キー以外の列（`file_name` を含む）をすべて書き換える。

### 4. 操作（`BL`）

#### [MODIFY] [features/tt/internal/kdb/backlog/ops_test.go](features/tt/internal/kdb/backlog/ops_test.go)

*   **Description**: 既存の試験を新しい引数に合わせ、新しい要件の試験を足す。ヘルパー: `addItem(t, o, title, extra...)` は、`extra` に `--file-name` が無ければ `--file-name` に `testFileName(title)`（小文字化し、英数字以外を `-` にして連続を 1 つに畳み、先頭に `t-` を付ける）を付ける。
*   **Technical Design（試験関数）**:
    *   `TestOps_AddRequiresFileName`: `--file-name` なしは終了コード 2（メッセージに `--file-name`）。
    *   `TestOps_AddInvalidFileNames`（表駆動）: `日本語`、`a b`、`.x`、`x.`、129 文字、`CON` はいずれも終了コード 2。
    *   `TestOps_AddFileNameConflict`: 1 件目 `Acs-Tag`、2 件目 `acs-tag`（別の title）。2 件目は `CodeOf == 1`。`OpError.Extra["conflict"]` に 1 件目の `file_name`・`uuid`・`title`、`Extra["requested_file_name"] == "acs-tag"`。メッセージに `unique` と `serial number` が含まれる。`List` の `total` が 1 のまま（作られていない）。`--id` を省略した 2 回目の `add` で、`local_id` の採番がずれない（次の `add` が `001`）。
    *   `TestOps_AddDefaultsAndAutoID`: 既存の確認に `FileName` が指定どおりであることを足す。
    *   `TestOps_GetByUUIDAndKey`: 既存を維持。
    *   `TestOps_GetByFileName`: `--file-name`（大文字小文字違いでも）で取得できる。別の項目の uuid との組み合わせは終了コード 1（`does not match`）。存在しない名前は終了コード 1。不正な名前は終了コード 2。
    *   `TestOps_UpdateAndResolveByUUID`: `--phase --branch --id` なしで `--uuid` だけで `update`・`resolve` ができる。`--uuid` と別項目のキーの組み合わせは終了コード 1。
    *   `TestOps_UpdateFileName`: 名前の変更が反映される。他の項目と重なれば終了コード 1（`conflict` の中身を確認）。自分の名前の大文字小文字だけの変更は許される。不正な名前は終了コード 2。`--title` と同時に指定できる。
    *   `TestOps_PipelineRoundTrip`: 既存の流れ（distill、dump、merge、pack、status、unpack、restore）に加え、`corpus/items/<file_name>.json` が項目ごとに実在すること、manifest が `manifestV2` と一致すること、名前変更後の `pack` で古いファイルが消えること、ファイルに `local_id` が出ないこと、`restore` 後の `local_id` が `AssignLocalIDs` の規則どおりであること、`status` が `dirty: false`（`corpus_hash == db_hash`）であること。
    *   `TestOps_RestoreReassignsLocalIDs`: `data/items.json` に、同じ `(phase, branch)` で `created_at` の異なる 3 件と、別の `(phase, branch)` の 1 件を（`local_id` なしで）書く。`Restore` 後、`Get --uuid` で `local_id` が `created_at` の順に `000`、`001`、`002`、別グループは `000`。
    *   `TestOps_TwoClonesNoCorpusConflict`（検証シナリオ 4）: 2 つの `Ops`（別の DB・data・tmp、同じ `CorpusDir`）。クローン A で `add`、クローン B で `add`（どちらも DB 内では `local_id` が `000`）。A が `dump`、`merge`、`pack`。B が `dump`、`unpack`、`merge`（`ConflictCount == 0`、`restored == true`）、`pack`。B の `list` に両方が出て `local_id` が重複せず、`corpus/items/` に 2 ファイルが並び、manifest のバイト列が A の `pack` 直後と同じ。
    *   `TestOps_MergeFileNameConflict`（検証シナリオ 12）: DB に `file_name: "x"` の項目、`data/items.json` に別 uuid で `file_name: "X"` のレコード。`Merge` は `restored == false`、`MergeSummary.FileNameConflicts` が 1 件で双方の uuid・title・file_name を含む。`MergeResult` は `ErrMergeConflict`。`Distill` と `Pack` は終了コード 1 で、メッセージに `file_name` が含まれる。`update --uuid <ローカルの項目> --file-name <別名>` のあと、`unpack` ではなく手で data を戻して `Merge` すると競合が消える。
    *   `TestOps_MergeConflictAbsorbed`: 既存の試験を、同じ uuid で title が違う競合に直す（`other := a` のコピーで uuid は同じ）。回復手順（`Merge("data")`）も維持。
    *   `TestOps_DistillCollapsesIdenticalDuplicatesInData`: 同じ uuid・同じ内容の重複を畳んで `data/items.json` を書き直す（`local_id` なしで）。
    *   `TestOps_StatusWithLegacyCorpus`: `writeLegacyCorpus` で旧形式の corpus を作り、`Unpack` と `Restore` のあと `StatusReport` が `Dirty == false`（旧形式でも、`corpus_hash == db_hash`）。
    *   `TestOps_MigrateUUIDs`: 既存の観点を維持。出力の各レコードで `file_name == uuid`、`local_id` が出力 JSON に無い。
    *   `TestOps_ListFilters`: 既存を維持。`--match` が `file_name` に当たる。
    *   `TestAdapters_StatusAndPipeline`・`TestAdapters_DistillProblemsInMessage`: 型の変更に合わせる。
    *   `TestOps_RestoreAndPackNeedDataJSON`・`TestOps_MergeRequiresDump`: 既存を維持。

#### [MODIFY] [features/tt/internal/kdb/backlog/importmd_test.go](features/tt/internal/kdb/backlog/importmd_test.go)

*   `TestParseMarkdownItem_Fields` に `it.FileName == it.UUID` を足す。`TestOps_ImportMD` に、取り込んだ項目を `Get --uuid` して `file_name == uuid` を確かめる観点を足す。

#### [MODIFY] [features/tt/internal/kdb/backlog/ops_crud.go](features/tt/internal/kdb/backlog/ops_crud.go)

*   **Technical Design**:
    ```go
    var (
        AddFlags = []string{"phase", "branch", "id", "file-name", "slug", "title", "kind", "ask-to", "due", "origin",
            "problem", "current-handling", "options", "questions", "after-decision", "history", "state",
            "state-date", "decision"}
        GetFlags     = []string{"uuid", "file-name", "phase", "branch", "id"}
        UpdateFlags  = []string{"uuid", "phase", "branch", "id", "file-name", "slug", "title", "state", "state-date", "kind",
            "ask-to", "due", "origin", "decision", "problem", "current-handling", "options", "questions",
            "after-decision", "history", "append-history"}
        ResolveFlags = []string{"uuid", "phase", "branch", "id", "state", "decision"}
        ListFlags    = []string{"phase", "branch", "state", "kind", "match", "include-closed", "limit", "offset", "sort", "order"}
    )

    // selector is a validated item selector.
    type selector struct {
        uuid     string // lower-cased
        fileName string
        phase, branch, id string
    }
    func parseSelector(f Flags, allowFileName bool) (selector, error)           // validation only (usage errors, exit 2)
    func (sel selector) find(s *Store) (Item, error)                            // lookups and cross-checks (exit 1)
    func fileNameConflictErr(requested string, other Item) *OpError
    ```
*   **Logic**:
    *   `parseSelector`: `haveUUID := f.Get("uuid") != ""`、`haveName := allowFileName && f.Get("file-name") != ""`、`haveKey := phase/branch/id のどれかが空でない`。どれも無ければ `usageErr("give --uuid, or --phase --branch --id")`（`allowFileName` なら末尾に `, or --file-name`）。キーがあれば `f.Need("phase","branch","id")`、`CheckName`（phase、branch）、`CheckLocalID`。uuid があれば `CheckUUID` のあと小文字化。名前があれば `CheckFileName`。
    *   `find`: 与えられたセレクタごとに検索する（uuid は `GetByUUID`、名前は `GetByFileName`、キーは `GetByKey`）。見つからなければ `bizErr("item not found: uuid %s")`、`bizErr("item not found: file_name %s")`、`bizErr("item not found: %s/%s/%s")`。複数のセレクタが与えられ、見つかった項目の uuid が一致しなければ、uuid とキーの組は既存どおり `bizErr("uuid %s does not match key %s/%s/%s")`、名前が絡む組は `bizErr("--file-name %s does not match the item selected by the other selectors")`。
    *   `Get`: `parseSelector(f, true)`、`openStore`、`find`。結果は `{"item": item}`。
    *   `Add`: `f.Need("phase", "branch", "title", "kind", "file-name")`、`CheckName` 2 つ、`CheckFileName(f.Get("file-name"))`、`CheckKind`、`CheckState`、`CheckDate`、`--id` があれば `CheckLocalID`（既存順を維持し、`CheckFileName` は `CheckKind` の後）。`openStore` のあと、ループの前に `GetByFileName` を引き、あれば `fileNameConflictErr` を返す。`Item` に `FileName: f.Get("file-name")` を入れる。`Insert` が `UNIQUE` を含むエラーを返したとき、まず `GetByFileName` を引き直し（見つかれば `fileNameConflictErr` を返す。並行した別プロセスとの競合に備える）、そうでなく `attempt < maxAttempts` なら採番をやり直す（既存）。
    *   `Update`: `parseSelector(f, false)`。`file-name` を `fieldFlags` に加える。`f.Has("file-name")` のとき `CheckFileName`。`find` で得た項目 `it` に対し、`file-name` が与えられ、`it.FileName` と完全一致でなければ、`GetByFileName(新名)` を引き、別の uuid の項目があれば `fileNameConflictErr`。同じ項目（大文字小文字だけの変更）は許す。`s.Update` の失敗時は、`GetByFileName` を引き直して別の uuid の項目が見つかれば `fileNameConflictErr`、そうでなければ `bizErr("database error: %v")`。結果は `GetByUUID(it.UUID)` で読み直す。`--id` 系のメッセージは既存のまま。
    *   `Resolve`: `parseSelector(f, false)` と `find`。残りは既存。結果は `GetByUUID` で読み直す。
    *   `fileNameConflictErr`:
        ```go
        return bizErrExtra(map[string]any{
            "requested_file_name": requested,
            "conflict": map[string]any{"file_name": other.FileName, "uuid": other.UUID, "title": other.Title},
        }, "file_name '%s' is already used by item %s (title: %q); file_name must be unique ignoring case. "+
            "Choose a name that tells this item apart (what it decides, for which scope) instead of appending a serial number",
            requested, other.UUID, other.Title)
        ```
    *   `List`: `ListFilter` へ渡す条件は既存どおり。並びの既定は日付順（`ListFilter` 側）。
    *   `ImportMD`: `ParseMarkdownItems` が返す `Item` は `FileName == UUID`。`UpsertAll` のまま。
    *   `MigrateUUIDs`: `NormRecord`、`WriteRecords`。出力 JSON のキーに `local_id` が出ない。戻りのキー（`count`、`assigned`、`logical_uuid_removed`、`out`）は同じ。

#### [MODIFY] [features/tt/internal/kdb/backlog/listfilter.go](features/tt/internal/kdb/backlog/listfilter.go)

*   **Logic**:
    *   `Match` は `title`、`problem`、`slug`、`file_name` のいずれかに当たれば残す。
    *   `--sort`: `SortKeys`（`file_name` を含む）以外は使い方の誤り。`items = SortItems(items)`（日付順）のあと、`o.Sort != ""` なら安定ソート。`sortField` は `local_id` に対して `phase + "\x00" + branch + "\x00" + local_id`、`file_name` に対して `strings.ToLower(it.FileName)` を返す。`Sort == ""` で `Order == "desc"` は既定の並びの反転（既存）。
    *   コメントの `title, problem and slug` を更新する。

#### [MODIFY] [features/tt/internal/kdb/backlog/importmd.go](features/tt/internal/kdb/backlog/importmd.go)

*   `ParseMarkdownItem` の `Item` 生成を `id := NewUUID(); it := Item{Phase: phase, Branch: branch, LocalID: localID, Slug: slug, Title: title, UUID: id, FileName: id}` にする。`ImportResult.Keys` は `phase/branch/local_id` のまま（取り込み時点の DB 内の位置）。

#### [MODIFY] [features/tt/internal/kdb/backlog/ops_pipeline.go](features/tt/internal/kdb/backlog/ops_pipeline.go)

*   **Logic**:
    *   `distillItems` を `distillRecords(recs []Record, label string) (DistillReport, []Record, int)` に変える。`Collapse` → `FindProblems` に加え、`Collapse` の各 uuid の競合を `Problem{Key: uuid, Problem: "duplicate uuid with different content"}` として足す。`DistillResult` は DB の行を `RecordsOf` で `Record` にして検査し、`data/items.json` は `ReadRecords`、問題なく畳みがあった場合は `WriteRecords(o.P.DataJSON, SortRecords(collapsed))` で書き直す（`Rewritten`）。
    *   `Dump`: 戻りは `{"path": ..., "item_count": n}`（変更なし）。`DumpJSON` が `Record` 配列を書く。
    *   `MergeResult`: `MergeFiles` を使う（型は `Record`）。競合がなければ `restoreInto`。
    *   `restoreInto(s, dataJSON)`: `ReadRecords` → `Collapse`（畳みか競合があれば `bizErrExtra({"conflicts": ..., "collapsed": n}, "duplicate uuids in %s; run distill first")`）→ `CheckStorable` → `s.ReplaceRecords(recs)`（`local_id` を振り直す）。`len(recs)` を返す。
    *   `Pack`: `ReadRecords(o.P.DataJSON)` → `Pack(recs, o.P.CorpusDir)`。結果 JSON は `PackResult`（`file_count`・`written`・`removed` が加わり、`chunk_count` は無い）。
    *   `StatusReport`: `items, _ := s.ListAll()`、`DBHash = ContentHashOf(RecordsOf(items))`。manifest が無ければ理由 `"corpus manifest missing"`。あれば `ReadCorpus` を呼び（失敗はそのまま返す）、`CorpusHash` にそのハッシュを入れ、`DBHash` と違えば `"db content differs from corpus"`。`data/items.json` があれば `ReadRecords` して `ContentHashOf` を `DataHash` に入れ、違えば `"db content differs from data/items.json"`。

#### [MODIFY] [features/tt/internal/kdb/backlog/register.go](features/tt/internal/kdb/backlog/register.go)

*   型の変更（`Pack` の戻り値など）に追随する。振る舞いは変えない。

### 5. CLI の文言と試験

#### [MODIFY] [tests/tt/tt_catalog_code_content_kdb_suite_test.go](tests/tt/tt_catalog_code_content_kdb_suite_test.go)

*   `assertExpectedShared` の `create-backlog-item.md` の分岐に、次の必須文字列を足す（先にレッドにする）: `--file-name`、`file_name`、`ユニーク`、`backlog:<uuid>`、`--uuid`。禁止文字列として `--id <NNN>` を足す（`local_id` を参照や指定に使わせない）。BASE と REPO の完全一致の確認は既存のまま。

#### [MODIFY] [tests/tt/tt_kdb_backlog_test.go](tests/tt/tt_kdb_backlog_test.go)

*   **Description**: CLI の統合試験。ヘルパー `blAdd(t, ws, title, extra...)` は `extra` に `--file-name` が無ければ `--file-name` に `"t-" + hex(sha1(title))[:12]` を付ける。`blKeyArgs` は維持（DB の表示番号）。`blUUIDArgs(it)` を足す。
*   **Technical Design（試験関数）**:
    *   `TestKdbBacklogHelpWithoutDB`: 既存の確認を維持。
    *   `TestKdbBacklogHelpDescribesPerRecordCorpus`（新規。ヘルプの試験。**先にレッド**）: 全 14 操作のヘルプ本文に `chunk`（大文字小文字無視）が含まれない。`add` のヘルプに `--file-name`、`unique`、`serial number`。`get` のヘルプに `--file-name`。`update` と `resolve` のヘルプに `--uuid`。`list` のヘルプに `file_name`。`pack` のヘルプに `format_version`、`items/<file_name>.json`、`file_count`。`status` のヘルプに `file_name`。`restore` のヘルプに `local_id` と `reassign`。`merge` のヘルプに `file_name_conflicts`。
    *   `TestKdbBacklogCRUD`: `add` の結果に `file_name` が指定どおり。`--file-name` なしは終了コード 2。大文字小文字だけ違う名前の 2 件目は終了コード 1 で、失敗 JSON（`blRun` が返す JSON）の `conflict.file_name`・`conflict.uuid`・`conflict.title`・`requested_file_name`・`error`（`unique`）が期待どおり。`update --uuid ... --file-name ...` で名前が変わる。`get --file-name` で取得できる。`resolve --uuid` が動く。既存の確認（`--state` の制約など）は維持。
    *   `TestKdbBacklogListFilters`: `--match` が `file_name` に当たる。`--sort file_name`、`--sort local_id`。既定が日付順（`created_at` が同じなら `file_name` 順）。
    *   `TestKdbBacklogRoundTrip`: `pack` の結果に `file_count`・`written`・`removed`、`chunk_count` が無い。`corpus/items/<file_name>.json` が項目ごとに実在し、`manifest.json` が `{"kdb": "backlog", "format_version": 2}` の固定内容（バイト単位）。いずれのレコードファイルにも `local_id` が無い。全工程の再実行で `content_hash`・manifest が不変、`written == 0`。`status`・`unpack`・`restore`・`get --uuid`・更新後の dirty の確認は維持。
    *   `TestKdbBacklogMergeConflict`: 既存どおり（`a` の JSON をコピーして title を変え、同じ uuid の競合にする。`local_id` を含む JSON を data に書いても読める）。
    *   `TestKdbBacklogMergeFileNameConflict`（新規。検証シナリオ 12）: ローカルに項目 `x`、`data/items.json` に別 uuid で `file_name: "X"`。`merge` は終了コード 0、`restored == false`、`merge.file_name_conflicts` が 1 件で `items` に双方の uuid・title・file_name。`pack` と `distill` は終了コード 1。
    *   `TestKdbBacklogRestoreReassignsLocalIDs`（新規。検証シナリオ 2、4）: `data/items.json` に、`local_id` なし、同じ `(phase, branch)`、`created_at` の異なる 3 件を書いて `restore`。`list --include-closed 1` の `local_id` が `created_at` の順に `000`、`001`、`002`。
    *   `TestKdbBacklogGitMergeNoConflict`（新規。検証シナリオ 1、2、3。**git を使う。`git` が無ければ `t.Fatalf`**）: 一時ディレクトリに `origin` リポジトリを作り、registry・`.gitignore`（`shared/kdb/*/data/` と `tmp/`）・`pack` 済みの空 corpus（種として 1 件）を commit。`git clone` で `R1`、`R2` を作る。`R1` で `add`（`--file-name acs-implicit-tag-keeps-baseline`）、`pack`、commit。`R2` で `add`（`--file-name manifest-stable-id-field-name`）、`pack`、commit。`R2` で `git pull --no-rebase --no-edit <R1 のパス> <ブランチ>` が終了コード 0（衝突なし）。`R2` の `corpus/items/` に 3 ファイル（種、X、Y）が並び、`manifest.json` が変わっていない。`R2` で `unpack`、`dump`、`merge`（`restored == true`）を行い、`list` に種、X、Y の 3 件が出て `local_id` が重複しない。続けて、同じレコードの更新による衝突（検証シナリオ 3）として、`R1` と `R2` がともに種のレコードの `title` を別の値に更新して commit し、`R2` で再度 `git pull --no-rebase --no-edit` する。マージは終了コード 1 で衝突し、衝突したパス（`git diff --name-only --diff-filter=U`）が種のレコードの 1 ファイルだけで、`manifest.json` と他のレコードのファイルが含まれないこと。（決定的に衝突させるため、同じ項目の同じ `title` を別の値にする。別々の行を変えると git が自動で統合するので、衝突の試験には使わない。）
    *   `TestKdbBacklogMigratesLegacyChunkCorpus`（新規。検証シナリオ 8、9、14、15）: `writeLegacyCorpus` 相当を試験用に Go で書く（`local_id` 付きの配列 1 チャンクと、manifest の `sha256`・`content_hash` を `crypto/sha256` で計算）。`unpack` が成功し `item_count` が一致、`data/items.json` に `local_id` が無く `file_name == uuid`。`restore` のあと `pack` で、`chunk-0000.json` が消え、`manifest.json` が固定内容、`items/<uuid>.json` が並ぶ。2 回目の `pack` は `written == 0`。`status` が `dirty: false` で `corpus_hash == db_hash`。`list --include-closed 1` の件数が移行前と同じ。
    *   `TestKdbBacklogRejectsHandEditedRecordFiles`（新規。検証シナリオ 13、14）: `pack` した corpus のファイルに、中身の `file_name` とファイル名の食い違い、`local_id` の書き足し、をそれぞれ行い、`unpack` と `status` が終了コード 1 でファイル名を含むエラーを返す。
    *   `TestKdbBacklogNoPythonNoSqliteCLI`・`TestKdbBacklogPathEnvOverrides`・`TestKdbBacklogMergeWithoutDumpFails`: `add` に `--file-name` を付ける以外は維持。
    *   `TestKdbTrackSystematizeBacklog`・`TestKdbTrackSystematizeBacklogFailsOnInvalidItem`: 維持（後者は `local_id` なしの不正レコードを `restore` で作る。`file_name` は uuid で補われる）。
    *   `TestKdbPathsScriptsLayout`: 期待するファイルの `corpus/items/chunk-0000.json` を、`corpus/items/<blAdd が付けた file_name>.json` に直し、`chunk-0000.json` が無いことも確かめる。
    *   `TestKdbBacklogImportMDAndMigrateUUIDs`: 取り込んだ項目の `file_name == uuid`。`migrate-uuids` の出力ファイルに `local_id` が無く、`file_name` が uuid と等しい。

#### [MODIFY] [features/tt/cmd/kdb_backlog_help.go](features/tt/cmd/kdb_backlog_help.go)

*   **Description**: ヘルプ文（英語）を新形式に合わせる。`exCRUD` の説明に、重なりで失敗することを足す。各ページの変更点（`Input and output` の節の文言）:
    *   `kdb backlog`（親）: 末尾に `Items are identified by their uuid; reference an item in documents as backlog:<uuid>. local_id is a position inside the local database only: it is never stored in corpus files and is reassigned by restore, so do not use it as a reference.` を足す。
    *   `add`: 必須に `--file-name` を足す。`Required: --phase, --branch, --title, --kind, --file-name.` `--file-name` の説明: `file_name names the corpus file items/<file_name>.json. Use ASCII letters, digits, dot, underscore and hyphen, 1 to 128 characters (not starting or ending with a dot, not a Windows device name). It must be unique ignoring case. Pick a name that tells what the item decides. If the name is taken the command fails with exit 1 and prints the existing item under "conflict"; choose a more specific name instead of appending a serial number.` 前提の文の `The logical key (phase, branch, id) must not exist yet; otherwise exit 1.` はそのまま（DB 内の位置の重複）。出力の説明に `file_name` を加える。
    *   `get`: `tt kdb backlog get --file-name NAME` を足す。`file_name` はユニークなので 1 件に決まる。複数のセレクタを渡したときは同じ項目を指していなければ終了コード 1。
    *   `list`: `--match` の対象を `title`、`problem`、`slug` and `file_name` にする。`--sort` に `file_name` を足し、`default order: created_at, then file_name` にする。
    *   `update`: `tt kdb backlog update (--uuid UUID | --phase P --branch B --id NNN) [field flags]` にし、フィールドに `--file-name`（ユニーク。名前を変えた次の `pack` で corpus のファイルが改名される）を足す。
    *   `resolve`: `tt kdb backlog resolve (--uuid UUID | --phase P --branch B --id NNN) --state STATE [--decision TEXT]`。
    *   `status`: ハッシュの説明を、`Both hashes are computed from record contents: records sorted by file_name (ignoring case), each contributing its file_name and the SHA-256 of its canonical JSON; the result is the SHA-256 of the concatenation. local_id is not part of it.` に置き換える。`dirty` の条件の `corpus manifest is missing` は維持。
    *   `distill`: 検査項目の `duplicate logical keys` を `duplicate uuid, and file_name that is empty, malformed or duplicated ignoring case` にする。
    *   `dump`: `sorted by phase, branch, local_id` を `Records carry no local_id; they are sorted by created_at, then file_name, and written as a single JSON line.` にする。
    *   `merge`: `Rows with the same key` の説明を uuid 基準にする（`Records with the same uuid and identical content are kept once; the same uuid with different content (including a different file_name) is a conflict; different uuids with the same file_name (ignoring case) are a file_name conflict reported under merge.file_name_conflicts.`）。`--prefer` は uuid の競合だけを解く。`file_name` の競合は、ローカルの項目を `update --uuid ... --file-name ...` で改名してから、`unpack` で data を戻し `dump` と `merge` をやり直す、と書く。出力の例に `file_name_conflicts` を加える。
    *   `pack`: `Turn data/items.json into the Git-tracked corpus: one file items/<file_name>.json per record (a single JSON object with uuid and file_name, without local_id) and a fixed manifest.json ({"kdb":"backlog","format_version":2}). Files whose content did not change are not rewritten; files that no longer belong to a record (including legacy chunk-NNNN.json) are removed.` 出力: `{"ok":true,"data":{"item_count":N,"file_count":N,"written":N,"removed":N,"content_hash":"...","corpus":"..."}}`。前提: `data/items.json` に重複する uuid・file_name がない。
    *   `unpack`: 前提を `corpus/manifest.json exists and every record file matches its file name, has no local_id, and has a unique uuid and file_name. A legacy chunked corpus (format_version 1) is still read and verified.` にする。失敗の条件を、`a missing manifest, an invalid record file or a legacy chunk hash mismatch fails` にする。
    *   `restore`: 説明に `The table primary key is reassigned: within each (phase, branch) records are numbered 000, 001, ... in order of created_at, then uuid.` を足す。終了コードの `duplicate keys` を `duplicate uuid or file_name` にする。
    *   `import-md`: 取り込んだ行の `file_name` は uuid になる、を足す。
    *   `migrate-uuids`: 出力の配列に `local_id` が含まれず、`file_name` は uuid になる、を足す。

### 6. スキルとカタログ

#### [MODIFY] [prompts/manifest/code_content/procedures/create-backlog-item.md](prompts/manifest/code_content/procedures/create-backlog-item.md)

*   **Description**: R10 のとおり本文（日本語）を直す。REPO と BASE（次の項目）は同じ内容にする（`TestCatalogCodeContentKdbSuite` が完全一致を確認する）。
*   **Logic（本文の変更点）**:
    *   「2. 制約事項」の注意書きに足す: `file_name` はコーパスのファイル名で、大文字小文字を区別せずユニークである。項目の参照は `backlog:<uuid>` で書き、`local_id`（`--id`）は取り込みのたびに変わりうる DB 内の番号なので、文書や指示での参照に使わない。
    *   「3. ステータスと重なりの確認」の 2 に足す: 候補の名前が使われていないかを `tt kdb backlog get --file-name <候補>` で確かめる（見つからなければ終了コード 1 で、それは「使える」の意味）。`list --match` は `file_name` も検索する。
    *   「4. 新規作成」の冒頭に、新しい手順 1「ファイル名を考える」を足す。次の表と指針を書く。
        | 観点 | 指針 |
        | --- | --- |
        | 何を表すか | その項目が決める対象や問いを表す（例: `acs-implicit-tag-keeps-baseline`、`manifest-stable-id-field-name`） |
        | 表記 | 小文字の ASCII、単語はハイフンでつなぐ。日付や連番は、内容を表さないので入れない |
        | 長さ | 内容が分かる範囲で、目安は 80 文字まで。上限は 128 文字 |
        | 衝突したとき | ユニーク制約に当たったら、連番を付けずに名前を考え直す。失敗 JSON の `conflict` に既存の項目が出るので、それとの違い（対象、範囲、時期）を名前に足す |
    *   `add` のコマンド例に `--file-name "<内容に合う名前>"` を足す。
    *   「5. 答えが出たとき」の `--id <NNN>` を `--uuid <uuid>` に置き換える（`--phase`・`--branch` は不要）。禁止文字列 `--id <NNN>` が本文に残らないようにする。
    *   「4.」の 5（`backlogs/` に `.md` が増えていないことの確認）は維持し、`corpus/items/` に項目ごとの `<file_name>.json` ができることは `pack` の結果で確かめる、と足す。
    *   詳細なフラグ・終了コードは書き写さず、`tt help kdb backlog add` を読む既存の方針を保つ。`tt kdb backlog` と `systematize-knowledge-database` の言及は維持（ガード試験が見る）。

#### [MODIFY] [catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/procedures/create-backlog-item.md](catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/procedures/create-backlog-item.md)

*   REPO と同じ内容にする（バイト単位でコピー。EOL の違いはガード試験が正規化する）。

#### [MODIFY] 各エージェント向けの成果物（生成物。直接編集しない）

*   `.cursor/skills/create-backlog-item/SKILL.md`、`.claude/skills/create-backlog-item/SKILL.md`、`.codex/skills/create-backlog-item/SKILL.md`、`.agent/workflows/create-backlog-item.md` は、`tt prompt update --target all` で再生成する（`prompt-manifest-update` スキルの手順に従い、BEFORE と AFTER の `last_update.yaml` を比べる）。

### 7. 既存 corpus の移行

#### [MODIFY] `shared/kdb/backlog/corpus/`（コマンドで生成。手編集しない）

*   旧 `items/chunk-0000.json` が消え、項目ごとの `items/<uuid>.json`（既存 5 件）と、検討中に足した項目のファイルができる。`manifest.json` が固定内容になる。手順は Step 14。

## Step-by-Step Implementation Guide

進捗は `[ ]` → `[x]`（進行中は `[/]`）で管理する。

1.  [x] **テスト（レッド）: 下位の型と検証**
    *   `filename_test.go` を作る。`item_test.go` を `Record`・`NormRecord`・`AssignLocalIDs`・並びの試験に書き換える。
    *   この時点で `./scripts/process/build.sh --backend-only` を実行する。`internal/kdb/backlog` のテストがコンパイルエラー（未定義の `Record`、`CheckFileName`、`AssignLocalIDs` など）で失敗することを確認し、失敗の理由を計画の末尾の「レッド記録」に書く（想定どおりの理由かを確かめる。環境の不調ではないこと）。
2.  [x] **テスト（レッド）: 読み書き・corpus・merge・DB・操作**
    *   `pipeline_test.go`、`store_test.go`、`ops_test.go`、`importmd_test.go` を Proposed Changes の試験の一覧どおりに書き換える（旧形式の corpus を作るヘルパー `writeLegacyCorpus` と `mkRecord` を含む）。
    *   `./scripts/process/build.sh --backend-only` が、同じ理由（未定義・期待不一致）で失敗することを確認し、レッド記録に追記する。
3.  [x] **実装: 型と検証**
    *   `filename.go` を作る。`item.go` に `Record`、`RecordColumns`、`Columns` の更新、`NormRecord`、`SortRecords`・`SortItems`（日付順）、`AssignLocalIDs`、変換関数を実装する。`NormItem`・`ParseItems`・論理キー順の並べ替えを削除する。
    *   注意: `internal/kdb/backlog` は 1 つのパッケージなので、Step 3 から Step 8 までは 1 つのコンパイル単位である。Step 3〜7 の途中では `./scripts/process/build.sh --backend-only` は未実装の層のコンパイルエラーで失敗する。途中では、コンパイルエラーの一覧が、実装した層の分だけ減っていくことだけを確認する。試験が通ることの確認は Step 8 の終わりにまとめて行う。
4.  [x] **実装: 読み書き**
    *   `itemsio.go` を `Record` 版に置き換える（`ParseRecords`、`ParseRecordObject`、`ReadRecords`、`WriteRecords`、`CanonicalRecordBytes`、`CanonicalRecordArrayBytes`、`CompactRecordArrayBytes`）。
5.  [x] **実装: uuid 基準の同一性と検証、merge**
    *   `collapse.go`（`Collapse`、`FindProblems`、`CheckStorable`、`Label`、`FileNameConflicts`）、`merge.go`、`errors.go` を実装する。
6.  [x] **実装: corpus**
    *   `corpus.go` を Proposed Changes のとおりに書き換える（`BuildChunks`、`manifestBytes`、書き出し側のチャンクの型を削除し、`readLegacyChunks` と `readRecordFiles` を実装する）。
7.  [x] **実装: DB**
    *   `schema.sql`、`store.go`（`migrateSchema`、`GetByFileName`、`ReplaceRecords`、`ListAll` の並び、`DumpJSON`、列の追加）を実装する。
8.  [x] **実装: 操作と、パッケージの全試験の確認**
    *   `ops_crud.go`（`selector`、`Add`・`Get`・`Update`・`Resolve` の変更、`fileNameConflictErr`、`MigrateUUIDs`）、`listfilter.go`、`importmd.go`、`ops_pipeline.go`、`register.go` を実装する。
    *   `./scripts/process/build.sh --backend-only` で `internal/kdb/backlog` の全試験が通ることを確認する。通らなければ、失敗した試験だけを直して再実行する。
    *   Step 1〜8 を 1 つのコミットにする（途中の状態では試験がコンパイルできないため）: `feat(tt): store backlog corpus as one file per record keyed by uuid`。
9.  [x] **テスト（レッド）: CLI の試験とガード試験**
    *   `tests/tt/tt_kdb_backlog_test.go` を Proposed Changes のとおりに書き換え・追加する。`tests/tt/tt_catalog_code_content_kdb_suite_test.go` に必須・禁止文字列を足す。
    *   `./scripts/process/build.sh --backend-only` が成功したあと、`./scripts/process/integration_test.sh --categories "tt" --specify "TestKdbBacklogHelpDescribesPerRecordCorpus|TestCatalogCodeContentKdbSuite"` を実行し、これら 2 つが想定どおりの理由（ヘルプに `--file-name` が無い、スキルに必須文字列が無い）で失敗することを確認し、レッド記録に書く。ほかの CLI の試験（`add` に `--file-name` を付ける・新形式の corpus など）は、Step 8 の実装で既に通る見込み。通らなければ想定外なので原因を調べる。
10. [x] **実装: ヘルプ**
    *   `kdb_backlog_help.go` を Proposed Changes のとおりに直す。
    *   `./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "tt" --specify "TestKdbBacklogHelp"` で `TestKdbBacklogHelpWithoutDB` と `TestKdbBacklogHelpDescribesPerRecordCorpus` が通ることを確認する。
    *   コミット: `docs(tt): update kdb backlog help for per-record corpus`。
11. [x] **実装: スキル**
    *   `prompts/manifest/code_content/procedures/create-backlog-item.md` を直し、BASE にコピーする。
    *   `tt prompt update --target all --dry-run`、問題がなければ `tt prompt update --target all` を実行する（`prompt-manifest-update` スキルの §5）。BEFORE と AFTER の `last_update.yaml` を比べ、4 つの成果物に `--file-name` と `--uuid` が含まれることを確かめる。
    *   `./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "tt" --specify "TestCatalogCodeContentKdbSuite"` が通ることを確認する。
    *   コミット: `docs: update create-backlog-item for per-record file_name`。
12. [x] **CLI の試験の全体**
    *   `./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "tt" --specify "TestKdbBacklog|TestKdbTrack|TestKdbPaths|TestKdb_|TestCatalogCodeContentKdbSuite"` を実行する。失敗した試験だけを `--specify` で絞って直し、最後に再度まとめて実行する。
13. [x] **移行前の確認**
    *   ローカルの backlog の項目を `./bin/tt kdb backlog list --include-closed 1` で読み、`total` を控える。ローカルに足した `005`〜`007` を共有してよいか、ユーザーへ確認する（User Review Required の 5）。
14. [x] **既存 corpus の移行**
    *   `./scripts/process/build.sh` で作った新しい `bin/tt` を使う（PATH 上の古い `tt` は使わない）。
    *   `./bin/tt kdb backlog distill`、`./bin/tt kdb backlog dump`、`./bin/tt kdb backlog unpack`（旧形式の corpus を読む）、`./bin/tt kdb backlog merge`、`./bin/tt kdb backlog pack` の順に実行する。`unpack` は `dump` のあとだが `merge` の前に行う（`dump` は `tmp/`、`unpack` は `data/` に書くので互いに上書きしない）。
    *   `./bin/tt kdb backlog status` が `dirty: false`、`./bin/tt kdb backlog list --include-closed 1` の `total` が Step 13 と同じであることを確認する。もう一度 `./bin/tt kdb backlog pack` を実行し、`written` が `0` であることを確認する。
    *   `git status` で `shared/kdb/backlog/corpus/items/chunk-0000.json` が消え、`items/<uuid>.json` が増え、`manifest.json` が固定内容になっていることを確かめる。
    *   corpus の commit は `.cursor/skills/systematize-knowledge-database/SKILL.md` に従う。コミット: `chore(kdb): migrate backlog corpus to per-record files`。
15. [x] **最終検証と総合判定**
    *   Verification Plan を実行し、総合判定を計画の末尾「総合判定結果」に記録する。
16. [x] **遠方知識の記録**
    *   `git push` の前に、`record-far-knowledge` スキルに従って `./scripts/code/agent/record.sh` を実行する（アーキテクチャの変更: データモデルとスキーマの変更、corpus の形式、識別子の整理）。まず `--dry-run --print-payload` で内容を確かめる。ノートの例: 「backlog のテーブルの主キー (phase, branch, local_id) は DB の中だけの位置情報で、corpus・dump・data/items.json には保存しない。レコードの識別子は uuid で、restore のたびに local_id を (created_at, uuid) の順で振り直す」「backlog の corpus は 1 レコード 1 ファイルで、manifest.json は固定内容にする。レコード数やハッシュを入れると、別々の追加のたびに衝突する」。
    *   backlog 項目 `5316cfe5-…` の取り下げについてユーザーに確認し、了承があれば `./bin/tt kdb backlog resolve --uuid 5316cfe5-0771-42ab-9cd5-9d15eea432fb --state 取り下げ --decision "ファイルに local_id を保存せず、restore で振り直す方針（仕様 032 の R9）により不要"` を実行する。

## Verification Plan

### Automated Verification

1.  **Build & Unit Tests**（開発中の高速確認は `--backend-only`、最終検証はフラグなし）:
    ```bash
    ./scripts/process/build.sh
    ```

2.  **Integration Tests**（`tests/tt/` はカテゴリ `tt`。KDB に関係する試験に絞る。オプションなしの全カテゴリ実行は行わない。GUI・LLM・taskengine・template は本変更に触れないので実行しない）:
    ```bash
    ./scripts/process/build.sh && ./scripts/process/integration_test.sh --categories "tt" --specify "TestKdbBacklog|TestKdbTrack|TestKdbPaths|TestKdb_|TestCatalogCodeContentKdbSuite"
    ```
    *   **Log Verification**: 次をログで確かめる。
        *   `TestKdbBacklogGitMergeNoConflict` のログに、`git pull` の衝突（`CONFLICT`）が出ていないこと（衝突を意図した部分の試験を除く）。
        *   どの試験にも `SKIP` が出ていないこと（`git` が無い環境は `Fatalf` で落ちる）。
        *   `--- PASS` の数が、`--specify` に合う試験の総数と一致すること。

3.  **E2E Tests（新規/追加）**: 本変更は GUI を持たず、利用者の入口は CLI（`tt kdb backlog`）である。E2E に相当するのは、ビルド済みの `tt` を外から実行する `tests/tt/` の統合試験で、次を追加・変更する。手動のコマンド実行は代替にしない。

    #### [MODIFY] [tests/tt/tt_kdb_backlog_test.go](tests/tt/tt_kdb_backlog_test.go)
    *   **テストケース**: `TestKdbBacklogGitMergeNoConflict`、`TestKdbBacklogMigratesLegacyChunkCorpus`、`TestKdbBacklogMergeFileNameConflict`、`TestKdbBacklogRestoreReassignsLocalIDs`、`TestKdbBacklogRejectsHandEditedRecordFiles`、`TestKdbBacklogHelpDescribesPerRecordCorpus`、および更新した `TestKdbBacklogCRUD`・`TestKdbBacklogRoundTrip`・`TestKdbBacklogListFilters`・`TestKdbPathsScriptsLayout`。
    *   **検証ポイント**: 別のクローンが別のレコードを足して pack しても、Git のマージが衝突せず、`manifest.json` が変わらない。同じレコードを別の行で更新したときの衝突は、そのレコードのファイル 1 つに限られる。旧形式の corpus が 1 回の `pack` で新形式に移る。ファイルに `local_id` が出ない。ユニーク制約が `add`・`update`・`merge`・`distill`・`pack`・`unpack` で守られる。

4.  **corpus の移行確認**（コマンドの結果で確かめる。Step 14）:
    ```bash
    ./bin/tt kdb backlog pack
    ./bin/tt kdb backlog status
    ```
    *   `status` の `dirty` が `false`。`pack` の `written` が `0`。`list --include-closed 1` の `total` が移行前と同じ。

### 検証シナリオ（仕様）と試験の対応

| 仕様の検証シナリオ | 試験 |
| :--- | :--- |
| 1（別々の追加でマージが衝突しない、`manifest.json` 不変、`local_id` なし） | `TestKdbBacklogGitMergeNoConflict`、`TestPack_AddingRecordTouchesOnlyThatFile`、`TestOps_TwoClonesNoCorpusConflict` |
| 2（unpack と restore で両方が出る、`local_id` の振り直し） | `TestKdbBacklogGitMergeNoConflict`、`TestKdbBacklogRestoreReassignsLocalIDs`、`TestOps_RestoreReassignsLocalIDs`、`TestAssignLocalIDs` |
| 3（同じレコードの更新の衝突は 1 ファイルに限られる） | `TestKdbBacklogGitMergeNoConflict` の後半 |
| 4（同時の `add` で `local_id` が重なる） | `TestOps_TwoClonesNoCorpusConflict`、`TestStore_ReplaceRecordsAssignsLocalIDs` |
| 5（大文字小文字違いの名前の拒否と案内） | `TestOps_AddFileNameConflict`、`TestKdbBacklogCRUD` |
| 6（規則違反の名前は終了コード 2） | `TestCheckFileName`、`TestOps_AddInvalidFileNames` |
| 7（`--file-name` なしは拒否） | `TestOps_AddRequiresFileName`、`TestKdbBacklogCRUD` |
| 8（旧形式の読み込みと `pack` での移行） | `TestReadCorpus_LegacyV1`、`TestKdbBacklogMigratesLegacyChunkCorpus` |
| 9（再 `pack` で何も変わらない） | `TestPack_Idempotent`、`TestKdbBacklogRoundTrip`、`TestKdbBacklogMigratesLegacyChunkCorpus` |
| 10（旧 DB の移行） | `TestStore_OpenMigratesLegacyDB` |
| 11（名前の変更と `--uuid` 指定） | `TestOps_UpdateFileName`、`TestOps_UpdateAndResolveByUUID`、`TestPack_RenameRemovesOldFile` |
| 12（別 uuid・同名の競合） | `TestMergeRecords_DifferentUUIDSameFileName`、`TestOps_MergeFileNameConflict`、`TestKdbBacklogMergeFileNameConflict` |
| 13（ファイル名と中身の不一致） | `TestReadCorpus_RejectsBadV2Files`、`TestKdbBacklogRejectsHandEditedRecordFiles` |
| 14（`local_id` を書き足したファイルの拒否） | `TestReadCorpus_RejectsBadV2Files`、`TestKdbBacklogRejectsHandEditedRecordFiles` |
| 15（リポジトリの corpus の移行と `dirty: false`） | Step 14 と Verification の 4 |
| 16（既定の並びは日付順） | `TestSortItemsAndRecords_DateOrder`、`TestListFilter`、`TestKdbBacklogListFilters` |

### テスト項目の設計とセルフレビュー

**下位から上位への順序**（下位の検証を前提に上位を検証する）:

1. `CheckFileName`（`filename_test.go`）→ `NormRecord`・変換・`AssignLocalIDs`・並び（`item_test.go`）
2. 整形（`CanonicalRecordBytes`、golden）→ `ReadRecords`・`WriteRecords`
3. `Collapse`・`FindProblems`・`FileNameConflicts`・`CheckStorable` → `MergeRecords`
4. `ContentHashOf` → `Pack`・`ReadCorpus`（新形式、旧形式）
5. `Store`（`Open` の移行、一意性、`ReplaceRecords`、`DumpJSON`）
6. `Ops`（`add`/`get`/`update`/`resolve`/`list`、パイプライン、2 つのクローン）
7. CLI（ビルド済みの `tt` を外から実行。ヘルプ、git マージ、旧形式の移行）

**観点チェックリストとの対応**: 正常系（`Pack`・`ReadCorpus` の往復、2 つのクローン）、異常系・境界値（`CheckFileName` の表、129 文字、予約名、`local_id` の書き足し、旧チャンクの混在）、外部連携の実動作（SQLite の実ファイル、ファイルシステム、実際の `git pull`）、データの一貫性（`Pack` した内容を `ReadCorpus` で読むと等しい、`content_hash` が計算で一致、`state_date` の null が保たれる）、状態遷移（名前の変更で古いファイルが消える、restore で `local_id` が変わる）、設定・構成の反映（`BL_*` の上書きで別の corpus に出る）、副作用（検証に失敗したときファイルが作られない、`.json` 以外のファイルが残る、更新時刻が変わらない）。

**セルフレビュー（§8.4 相当）**:

1. *網羅性*: 仕様の要件 R1〜R11 と検証シナリオ 1〜16 の全部に、少なくとも 1 つの試験が対応している（対応表を参照）。ユニーク制約は、DB（`Insert` の失敗）、`add`、`update`、`merge`、`distill`、`pack`、`unpack`、`restore` のそれぞれで別の試験がある。
2. *証拠の十分性*: 「エラーが出ない」だけでなく、ファイルの中身（`local_id` が無い、`file_name` がファイル名と等しい）、バイト列（`manifest.json` が固定内容）、更新時刻と `Written` の数（書き直さない）、`git` の衝突のパス（衝突が起きない、起きても 1 ファイル）を確かめる。
3. *迂回の排除*: `TestKdbBacklogGitMergeNoConflict` は実際の `git` のマージを使い、ファイルの手作業の複製で代用しない。旧形式の移行の試験は、旧形式を `writeLegacyCorpus` で作ったうえで、新形式の読み込み関数が実際にチャンクの検証を通ることを確かめる。`TestPack_RenameRemovesOldFile` は大文字小文字だけの変更を含み、ファイルシステムが大文字小文字を区別するかどうかに依存しない。
4. *依存関係*: 上位の試験（`Ops`、CLI）は、下位（`Pack`、`ReadCorpus`、`Store`）の試験が先に通ることを前提にしている（上の順序のとおり）。

**統合テストを要する理由**: ファイルシステムへの書き込み・読み取り、SQLite の操作、外部コマンド（git）の呼び出し、CLI のサブコマンドという、必須の基準にすべて当たるため、単体試験だけにしない。

### 総合判定の計画（全試験の完了後）

全試験が成功したあとも、「全試験成功」を機械的に「動作確認完了」としない。次を 1 つずつ確認し、結果を本計画の末尾の「総合判定結果」に、次の書式で記録する。

*   スキップされた試験の有無（ログに `SKIP`・`WARN`・`TODO` が無いか。`git` の有無で飛ばされていないか）。
*   部分的なエラーの見落とし（ログに `ERROR`・`panic` が無いか）。
*   迂回処理による偽成功（旧形式の corpus が、新形式として読まれていないか。`restore` の `local_id` の振り直しが、実際に `AssignLocalIDs` を通っているか）。
*   アダプタ・構成の誤適用（試験が PATH 上の古い `tt` ではなく、ビルド済みの `bin/tt` を使っているか。`ttBinary(t)` の解決先をログで確かめる）。
*   試験間の依存（`--specify` で 1 つだけ実行しても通るか。特に `TestKdbBacklogGitMergeNoConflict`、`TestKdbBacklogMigratesLegacyChunkCorpus`）。
*   カバレッジの妥当性（新規・変更した機能に、新しい試験があるか。既存の試験が通ったことで代用していないか）。
*   外部システムの状態（一時ディレクトリの `git` の設定、SQLite のファイルが前の試験の残りを使っていないか）。
*   リポジトリの corpus の移行結果（`dirty: false`、`written == 0`、件数が移行前と同じ）。

```markdown
### 総合判定結果


#### テスト結果サマリ
- 全テスト数: 36（`TestKdbBacklog|TestKdbTrack|TestKdbPaths|TestKdb_|TestCatalogCodeContentKdbSuite` に合う最上位の試験）。ほかに `internal/kdb/backlog` を含む全パッケージの単体試験が `./scripts/process/build.sh` で成功
- 成功: 36
- 失敗: 0
- 事実上スキップ: 0（ログに `SKIP` なし。`t.Skip` を使っていた 2 つの試験は `t.Fatalf` に直した）

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされた試験 | 問題なし | ログに `SKIP` なし。`t.Skip` だった 2 試験は `requireGit`（`t.Fatalf`）に変更 |
| 2 | 部分的なエラーの見落とし | 問題なし | ログに `panic` なし。`ERROR` などの文字列はテスト名由来 |
| 3 | 迂回による偽成功 | 問題なし | 旧形式は実際のチャンクと sha256 で作り、`unpack`・`pack` を通して移行を確認。`restore` の `local_id` 振り直しは日付の異なる 3 件で順序を確認 |
| 4 | アダプタ・構成の誤適用 | 問題なし | `ttBinary` は `bin/tt.exe` を使う。`bin/tt`（古い 3 月のビルド）は使わない。移行も `./bin/tt.exe` で実施 |
| 5 | 試験間の依存 | 問題なし | `TestKdbBacklogGitMergeNoConflict` と `TestKdbBacklogMigratesLegacyChunkCorpus` を単独で実行して成功 |
| 6 | カバレッジの妥当性 | 問題なし | 新規 6 試験と更新した試験が、検証シナリオ 1〜16 に対応 |
| 7 | 外部システムの状態 | 問題なし | 試験ごとに一時ディレクトリ、独立した git の identity とクローンを使う |
| 8 | リポジトリの corpus の移行 | 問題なし | `dirty: false`、再 `pack` の `written: 0`、`total` は移行前後とも 8 |

#### 判定理由
確認は上の表のとおり。全項目で問題は見つからなかった。`TestCatalogCodeContentKdbSuite` は、BASE のカタログに他の製品の名前が残っていたため一度失敗したが、該当箇所を取り除いて成功した。
```

### レッド記録

Step 1、Step 2、Step 9 で、実装の前に新しい試験が失敗することを確認した結果を、ここに追記する（試験名、失敗の理由、想定どおりかどうか）。

*   **Step 1・2（`internal/kdb/backlog` の試験）**: `./scripts/process/build.sh --backend-only` が、`internal/kdb/backlog` のテストのコンパイルエラーで失敗した。理由は、未定義の `Record`、`CheckFileName`、`FileNameKey`、`RecordFileName`、`NormRecord`、`Item.FileName` である。新しい試験が参照する型と関数がまだ無いための失敗で、想定どおり。環境の不調ではない。
*   **Step 8 の結果**: 実装後、同じ `--backend-only` ではなくフラグなしの `./scripts/process/build.sh` で、`internal/kdb/backlog` を含む全パッケージの試験が通った（コミット `a3f2174`）。
*   **Step 9**: `integration_test.sh --specify "TestKdbBacklog|TestKdbTrack|TestKdbPaths|TestKdb_|TestCatalogCodeContentKdbSuite"` で、失敗したのは想定した 2 つだけだった。
    *   `TestKdbBacklogHelpDescribesPerRecordCorpus`: ヘルプが旧形式のままで、`--file-name`、`unique`、`serial number`、`items/<file_name>.json`、`file_count`、`file_name_conflicts`、`reassign`、`backlog:<uuid>` などを含まず、`status`・`pack`・`unpack` のヘルプに `chunk` が残っているため。
    *   `TestCatalogCodeContentKdbSuite`: `create-backlog-item.md` に `--file-name` が無いため。
    *   新形式の corpus、git の実マージ（`TestKdbBacklogGitMergeNoConflict`）、旧形式からの移行、手編集の拒否、`file_name` の競合、`local_id` の振り直しの試験は、Step 8 の実装で最初から通った。想定どおり。
    *   `pack`・`unpack` のヘルプは、旧形式を読む・消す説明として `legacy` と一緒に `chunk` を書くので、試験は「`chunk` を含むなら `legacy` も含む」に緩めた（計画の「`chunk` を含まない」を、この2つの操作に限って修正）。

## Documentation

`prompts/specifications` 以下には backlog や KDB に関する既存の仕様書・ドキュメントが無い（確認済み）。利用者向けの説明の正本は `tt help kdb backlog ...` なので、次を更新する。

#### [MODIFY] [features/tt/cmd/kdb_backlog_help.go](features/tt/cmd/kdb_backlog_help.go)
*   **更新内容**: 親ページ（`kdb backlog`）と 14 操作（`add`・`get`・`list`・`update`・`resolve`・`status`・`distill`・`dump`・`merge`・`pack`・`unpack`・`restore`・`import-md`・`migrate-uuids`）の説明を新形式に合わせる（詳細は Proposed Changes の 5）。

#### [MODIFY] [prompts/manifest/code_content/procedures/create-backlog-item.md](prompts/manifest/code_content/procedures/create-backlog-item.md)
*   **更新内容**: ファイル名の命名指針、ユニーク制約への対応、`backlog:<uuid>` と `--uuid` の使い方（詳細は Proposed Changes の 6）。

#### [MODIFY] [prompts/phases/000-foundation/branches/main/ideas/032-Tt-Kdb-Backlog-Per-Record-Files.md](prompts/phases/000-foundation/branches/main/ideas/032-Tt-Kdb-Backlog-Per-Record-Files.md)
*   **更新内容**: 実装の完了時に、`status` を `draft` から `implemented` に変えるかをユーザーに確認する（計画では変えない）。
