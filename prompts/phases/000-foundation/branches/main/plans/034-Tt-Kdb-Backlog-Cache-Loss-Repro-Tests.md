# 034-Tt-Kdb-Backlog-Cache-Loss-Repro-Tests

> **Source Specification**: [033-Tt-Kdb-Backlog-Cache-Loss-Repro-Tests.md](../ideas/033-Tt-Kdb-Backlog-Cache-Loss-Repro-Tests.md)

## Goal Description

backlog の SQLite キャッシュ（`shared/kdb/backlog/data/backlog.sqlite`）と中間ファイル（`data/items.json`）が
失われた状態で、`tt kdb backlog` と `tt kdb-track systematize` がどう振る舞うかを、**現状の挙動を固定する再現テスト**
として追加する。製品コードは変更しない。試験は二つの層に置く。

- パッケージ試験: `features/tt/internal/kdb/backlog/cache_loss_repro_test.go`（`TestCacheLossRepro_*`）
- CLI 試験: `tests/tt/tt_kdb_cache_loss_repro_test.go`（`TestKdbRepro*`）

## User Review Required

- 試験は「現状を固定する」形（成功する試験）であり、望ましい挙動を書いて落とす形ではない。修正の仕様で期待を反転する
  前提である（仕様 Q1）。TDD のレッドは、製品コードを変えないため、次のように読み替える。
  - 試験の期待は、仕様に書いた「現在の挙動」である。最初の実行で期待と実際が食い違った場合、その食い違いを
    記録し、試験と仕様の期待を実際に合わせて直す（仕様 Q4）。食い違いは製品の不具合の発見でもあるため、必ず報告する。
  - 試験が「通りすぎる」ことを防ぐため、対照の試験（壊れた DB、正しい復旧、キャッシュありの `systematize`）を置く。
    各断言が実際に失敗しうることは、実装中に断言を一時的に反転して確かめる（変異確認。コミットしない）。
- backlog 項目としての仮の決定の登録は、手元の `tt` が古い版（v0.9.4）のため行っていない（仕様の確認事項）。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| R1: キャッシュ無しで `list`、`status`、`get` が成功または `item not found` になり、DB ファイルが作られ、出力に `cache` が出ない | `tests/tt/tt_kdb_cache_loss_repro_test.go` の `TestKdbReproLostCacheReadCommands`、`TestKdbReproLostCacheStatusInWorktree`。`cache_loss_repro_test.go` の `TestCacheLossRepro_OpenCreatesMissingDatabase`、`TestCacheLossRepro_ReadOpsCreateMissingDatabase` |
| R2: `ReadRecords` が欠落を 0 件として読む。`merge` は成功し `[]` を書く。`restore` は失敗する | `cache_loss_repro_test.go` の `TestCacheLossRepro_ReadRecordsTreatsMissingAsEmpty`、`TestCacheLossRepro_MergeWithoutDataWritesEmptyData`、`TestCacheLossRepro_RestoreWithoutDataFails`。CLI の `TestKdbReproLostCacheRestoreAndMerge` |
| R3: `Pack` が空の入力を拒否せず、既存の corpus ファイルを削除する。`Ops.Pack` は存在だけを確認する | `cache_loss_repro_test.go` の `TestCacheLossRepro_PackAcceptsEmptyAndRemovesCorpusFiles` |
| R4: 実際の git worktree で `systematize` が corpus を空にする | `TestKdbReproWorktreeSystematizeEmptiesCorpus`（CLI）。`TestCacheLossRepro_PipelineOnLostCacheEmptiesCorpus`（パッケージ） |
| R5: ワークスペースが cwd で決まり、別の場所に DB と corpus ができる | `TestKdbReproCwdSelectsWorkspace`（CLI） |
| R6: 未共有のアイテムがキャッシュとともに失われ、検知できない | `TestKdbReproUnsharedItemsLostWithCache`（CLI） |
| R7: 壊れた DB は失敗として報告される | `TestCacheLossRepro_CorruptDatabaseFails`（パッケージ）、`TestKdbReproCorruptDatabaseFails`（CLI） |
| R8: 正しい復旧の流れと、キャッシュありの `systematize` が `skip` になる | `TestCacheLossRepro_UnpackRestoreRecovers`（パッケージ）、`TestKdbReproWorktreeRecoveryByUnpackRestore`（CLI） |
| R9: 現状固定、`REPRO-PIN` コメント、接頭辞、一時ディレクトリのみ、`t.Skip` 禁止、`t.Logf` で証拠を出す | 全ての試験ファイル（Technical Design の共通ルール） |
| R10: 製品コードを変えない | `features/tt/` の `_test.go` 以外は変更しない。Step-by-Step の最終確認で `git diff --stat` を確かめる |
| O1: ロックされた DB の試験 | `TestCacheLossRepro_LockedDatabaseFails`（パッケージ） |
| O2: 結果の記録 | 本計画書の末尾「実行結果の記録」に、各試験のログの要点を書く |
| 仕様のシナリオ 1〜10 | シナリオ 1 は `TestKdbReproLostCacheReadCommands`。2 は `TestKdbReproLostCacheStatusInWorktree`。3 は `TestKdbReproLostCacheRestoreAndMerge`。4 は `TestCacheLossRepro_PackAcceptsEmptyAndRemovesCorpusFiles`。5 は `TestKdbReproWorktreeSystematizeEmptiesCorpus`。6 は `TestKdbReproCwdSelectsWorkspace`。7 は `TestKdbReproUnsharedItemsLostWithCache`。8 は `TestKdbReproCorruptDatabaseFails`。9 は `TestKdbReproWorktreeRecoveryByUnpackRestore`。10 は `TestCacheLossRepro_LockedDatabaseFails` |

## Proposed Changes

テストを先に書く規約のため、`_test.go` のみを追加する。依存の順（末端のパッケージ試験、次に CLI 試験）に並べる。

### features/tt/internal/kdb/backlog

#### [NEW] `features/tt/internal/kdb/backlog/cache_loss_repro_test.go`

*   **Description**: `Open`、`ReadRecords`、`MergeFiles` を通る `Ops.Merge`、`Pack`、`Ops` の各操作が、キャッシュ欠落の状態でどう振る舞うかを固定する。
    git は使わない。同じパッケージ（`package backlog`）の既存部品を再利用する。
*   **再利用する既存部品**（同パッケージの `_test.go`）:
    *   `newOps(t)`（`ops_test.go`）: 一時ディレクトリに `features/backlog/{corpus,data}`、`tmp/kdb/backlog` を持つ `Ops` を返す。
    *   `flagsOf(t, allowed, args...)`、`GetFlags`、`ListFlags`（`ops_test.go`、`ops_crud.go`）
    *   `mkRecord(phase, branch, fileName, title)`、`listJSON(t, dir)`（`pipeline_test.go`）
*   **Technical Design**:
    *   共通ルール: 各試験の先頭に `// REPRO-PIN: ...` のコメントを置く。確かめた事実は `t.Logf` で出す。コメントは英語で書く。
    *   補助関数（このファイルの中）:

```go
package backlog

// reproRecords returns two valid records for a corpus (distinct uuid and file_name).
func reproRecords() []Record {
	return []Record{
		mkRecord("000-foundation", "main", "first-item", "first item"),
		mkRecord("000-foundation", "main", "second-item", "second item"),
	}
}

// reproLostCache returns an Ops whose corpus holds reproRecords() while the
// cache, data/items.json and the tmp dump do not exist (a fresh worktree).
func reproLostCache(t *testing.T) Ops {
	t.Helper()
	o := newOps(t)
	_, err := Pack(reproRecords(), o.P.CorpusDir)
	require.NoError(t, err)
	for _, p := range []string{o.P.DBPath, o.P.DataJSON, o.P.TmpJSON} {
		_, statErr := os.Stat(p)
		require.True(t, os.IsNotExist(statErr), "%s must not exist", p)
	}
	return o
}

func requireNoFile(t *testing.T, path string) {
	t.Helper()
	_, err := os.Stat(path)
	require.True(t, os.IsNotExist(err), "%s must not exist yet", path)
}
```

    *   試験の一覧と断言:

| 試験 | 手順 | 断言 |
| :--- | :--- | :--- |
| `TestCacheLossRepro_OpenCreatesMissingDatabase` | `newOps`。`requireNoFile(DBPath)`。`Open(DBPath)` | エラー無し。ファイルが存在する。`Count()` が 0 |
| `TestCacheLossRepro_ReadOpsCreateMissingDatabase` | 操作ごとに新しい `newOps`。`List(flagsOf(t, ListFlags))`、`Get(flagsOf(t, GetFlags, "--uuid", "00000000-0000-4000-8000-000000000000"))`、`StatusReport()` を呼ぶ | 各操作の後に DB ファイルが存在する。`List` の `total` が 0。`Get` は `CodeOf(err) == 1` で `item not found` を含む。`StatusReport` は `ItemCount` が 0 で、`Reasons` に `corpus manifest missing` を含む |
| `TestCacheLossRepro_ReadRecordsTreatsMissingAsEmpty` | `ReadRecords(t.TempDir()/nope.json)` | エラー無しで 0 件 |
| `TestCacheLossRepro_MergeWithoutDataWritesEmptyData` | `newOps`。`Dump()`。`requireNoFile(DataJSON)`。`Merge("")` | エラー無し。戻りの `data.restored` が `true`。`DataJSON` の内容を `strings.TrimSpace` すると `[]` |
| `TestCacheLossRepro_RestoreWithoutDataFails` | `newOps`。`Restore()` | `CodeOf(err) == 1` で `data/items.json not found` を含む。DB ファイルは作られていない（`Restore` は存在確認の後に開くため） |
| `TestCacheLossRepro_PackAcceptsEmptyAndRemovesCorpusFiles` | `newOps`。`Pack(reproRecords(), CorpusDir)`。`Pack([]Record{}, CorpusDir)`。もう一度 `Pack(reproRecords(), …)`。`WriteRecords(DataJSON, []Record{})`。`o.Pack()`。`DataJSON` を削除して `o.Pack()` | 空の `Pack` はエラー無しで `Removed == 2`、`ItemCount == 0`、`items/` の `*.json` が 0 件。`o.Pack()` は成功し `PackResult.Removed == 2`。`DataJSON` 欠落では `data/items.json not found` を含む |
| `TestCacheLossRepro_PipelineOnLostCacheEmptiesCorpus` | `reproLostCache`。`StatusReport()`、`Distill()`、`Dump()`、`MergeResult("")`、`Pack()` を順に呼ぶ | `StatusReport` は `Dirty`、`ItemCount == 0`、`Reasons` に `db content differs from corpus`。`Distill`、`Dump`、`MergeResult` はエラー無し。`Pack` は `Removed == 2`。最後に `items/` の `*.json` が 0 件で、`ReadCorpus` が 0 件を返す |
| `TestCacheLossRepro_CorruptDatabaseFails` | `DBPath` の親を作り、`bytes.Repeat([]byte("x"), 1024)` を書く。`Open(DBPath)` | エラーで、`failed to migrate the database` を含む。ファイルの内容が書いたバイト列のまま |
| `TestCacheLossRepro_UnpackRestoreRecovers` | `reproLostCache`。`Unpack()`、`Restore()`、`StatusReport()` | `Restore` の結果の `restored == 2`。`Dirty == false`、`ItemCount == 2`。`items/` は 2 件のまま |
| `TestCacheLossRepro_LockedDatabaseFails`（O1） | `newOps`。`Open(DBPath)` を作って閉じる。別の `sql.Open("sqlite", DBPath)` から `Conn` を取り、`BEGIN EXCLUSIVE` を実行したまま保持。`Open(DBPath)` を呼び、経過時間を測る | エラーで、メッセージに `locked` を含む。経過時間を `t.Logf` で出す（約 5 秒）。終了時に `ROLLBACK` する |

*   **Logic**: ロック試験は `busy_timeout`（製品側の 5 秒）に任せ、試験側でタイムアウトを延ばさない（testing-rules §7 のケース B）。
    経過時間の下限は断言しない（環境により変わるため）。

### tests/tt

#### [NEW] `tests/tt/tt_kdb_cache_loss_repro_test.go`

*   **Description**: 実際の `tt` バイナリ（`bin/tt.exe`）と実際の git worktree を通して、R1、R2、R4〜R8 の経路を固定する。
    `package integration_test`。
*   **再利用する既存部品**（`tests/tt/`）:
    *   `newBacklogWorkspace(t, module)`、`blEnv()`、`blRun`、`blMustOK`、`blAdd`、`blData`、`blSync`（`tt_kdb_backlog_test.go`、`tt_kdb_backlog_corpus_test.go`）
    *   `requireGit`、`blGit`、`blGitMust`、`runKdbTT`、`mustWrite`、`firstLineJSON`、`blFixedManifest`
*   **Technical Design**（新しく置く補助関数）:

```go
const (
	reproModule     = "shared/kdb/backlog"
	reproCorpusPath = "shared/kdb/backlog/corpus"
	reproMissingUUID = "00000000-0000-4000-8000-000000000000"
)

func reproDBPath(ws string) string    { return filepath.Join(ws, "shared", "kdb", "backlog", "data", "backlog.sqlite") }
func reproDataJSON(ws string) string  { return filepath.Join(ws, "shared", "kdb", "backlog", "data", "items.json") }
func reproItemsDir(ws string) string  { return filepath.Join(ws, "shared", "kdb", "backlog", "corpus", "items") }

// reproListJSON returns the *.json file names of dir (nil when dir does not exist).
func reproListJSON(t *testing.T, dir string) []string

// reproFileSHA256 returns the hex SHA-256 of a file.
func reproFileSHA256(t *testing.T, path string) string

// runKdbTTIn runs tt with an explicit working directory (runKdbTT pins it to a temp dir).
func runKdbTTIn(t *testing.T, dir string, env []string, args ...string) (stdout, stderr string, code int)

// reproFirstJSON parses the first JSON line of stdout on success, of stderr on failure.
func reproFirstJSON(t *testing.T, stdout, stderr string, code int) map[string]any

// reproReasons returns the "reasons" strings of a status data object.
func reproReasons(data map[string]any) []string

// reproSystematize runs `tt kdb-track systematize --workspace ws` and returns the parsed JSON and exit code.
func reproSystematize(t *testing.T, ws string) (map[string]any, int)

// reproBacklogEntry returns entries[0] of a systematize result.
func reproBacklogEntry(t *testing.T, m map[string]any) map[string]any

// newSharedRepo builds a git repository whose corpus holds two committed items.
// .gitignore contains "tmp/" and "shared/kdb/*/data/" (as the real repository does),
// so the cache and data/items.json are untracked.
func newSharedRepo(t *testing.T) string {
	t.Helper()
	requireGit(t)
	ws := newBacklogWorkspace(t, reproModule)
	blGitMust(t, ws, "init", "-q")
	mustWrite(t, filepath.Join(ws, ".gitignore"), "tmp/\nshared/kdb/*/data/\n")
	blAdd(t, ws, "first item")
	blAdd(t, ws, "second item")
	blSync(t, ws, "") // dump, merge, pack
	blGitMust(t, ws, "add", "-A")
	blGitMust(t, ws, "commit", "-q", "-m", "shared corpus")
	// require: git status --porcelain is empty and items/ holds 2 files
	return ws
}

// newWorktree adds a detached git worktree of repo. It has the committed corpus
// but neither backlog.sqlite nor data/ (untracked in the repository).
func newWorktree(t *testing.T, repo string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), "wt")
	blGitMust(t, repo, "worktree", "add", "-q", "--detach", wt)
	// require: no DB file, no data directory, items/ holds 2 files
	return wt
}
```

    *   共通ルール: 各試験の先頭に `// REPRO-PIN: ...`。`t.Logf` で、終了コード、失敗 JSON の `error`、削除されたファイル数を出す。
        `blEnv()` を使い、`TT_WORKSPACE`、`BL_*`、`KDB_REGISTRY` を除く。`git` が無ければ `requireGit` が `t.Fatalf` で失敗させる。
    *   試験の一覧と断言:

| 試験 | 手順 | 断言 |
| :--- | :--- | :--- |
| `TestKdbReproLostCacheReadCommands` | `newBacklogWorkspace(t, reproModule)`。DB が無いことを確かめる。`list`、DB を削除して `status`、DB を削除して `get --uuid reproMissingUUID`（`blRun`） | `list` は終了コード 0、`total == 0`。`status` は終了コード 0、`item_count == 0`、`reasons` に `corpus manifest missing`。`get` は終了コード 1、`error` に `item not found`。各操作の後に DB ファイルが存在する。全ての出力（小文字化）が `cache` を含まない |
| `TestKdbReproLostCacheStatusInWorktree` | `newSharedRepo`、`newWorktree`。worktree で `status` | `dirty == true`、`item_count == 0`、`reasons` に `db content differs from corpus`。出力が `cache` を含まない |
| `TestKdbReproLostCacheRestoreAndMerge` | `newBacklogWorkspace`。`restore`。`dump`。`merge` | `restore` は終了コード 1、`error` に `data/items.json not found`。`merge` は成功し、`data.restored == true`。`data/items.json` の内容を `strings.TrimSpace` すると `[]` |
| `TestKdbReproWorktreeSystematizeEmptiesCorpus` | `newSharedRepo`、`newWorktree`。worktree で `reproSystematize` | 終了コード 0、`ok == true`、`entries[0]` が `id == backlog`、`ok == true`、`action == systematized`。`add_candidates` に `reproCorpusPath`。worktree の `items/` の `*.json` が 0 件。`git status --porcelain` の ` D` で始まる行が 2 件。`manifest.json` が `blFixedManifest`。元のリポジトリの `items/` は 2 件のままで、`git status --porcelain` が空 |
| `TestKdbReproCwdSelectsWorkspace` | `newSharedRepo`。`features/x` を作る。ルートの DB の SHA-256 を控える。`blEnv()` で、cwd を `features/x`、`--workspace` なしで `kdb backlog status`。続けて同じ cwd で `kdb-track systematize` | `status` は終了コード 0、`item_count == 0`、`reasons` に `corpus manifest missing`。`features/x/shared/kdb/backlog/data/backlog.sqlite` が存在する。ルートの DB の SHA-256 が変わらない。`systematize` は終了コード 0。`features/x/shared/kdb/backlog/corpus/manifest.json` が存在する。ルートの `items/` が 2 件のままで、`git status --porcelain -- shared/kdb/backlog/corpus` が空 |
| `TestKdbReproUnsharedItemsLostWithCache` | `newBacklogWorkspace`。`blAdd` で 1 件。`list` で `total == 1` を確かめる。DB を削除。`status`、`list` | `status` は終了コード 0、`item_count == 0`。`list` の `total == 0`。`data/items.json` と `tmp/kdb/backlog/items.json` が存在しない。出力（小文字化）が `cache`、`lost`、`deleted` を含まない |
| `TestKdbReproCorruptDatabaseFails` | `newBacklogWorkspace`。`mustWrite` で DB の場所に 1 KB の `x` を書く。`list` | 終了コード 1。`ok == false`。`error` に `failed to migrate the database`。ファイルの内容が変わらない |
| `TestKdbReproWorktreeRecoveryByUnpackRestore` | `newSharedRepo`、`newWorktree`。worktree で `unpack`、`restore`、`status`、`list`、`reproSystematize`。続けて元のリポジトリで `reproSystematize` | `status` の `dirty == false`。`list` の `total == 2`。`systematize` の `entries[0].action == skip` で、`add_candidates` が空、`items/` が 2 件のまま。元のリポジトリの `action == skip` で、corpus が変わらない |

*   **Logic**: 破壊経路の試験（`TestKdbReproWorktreeSystematizeEmptiesCorpus`）は、`systematize` を `--id` なしで実行する。
    実際の運用（`pre-sync-knowledge-compile` スキル）と同じ呼び方にするためである。

## Step-by-Step Implementation Guide

1.  **パッケージ試験を書く（末端）**:
    *   `features/tt/internal/kdb/backlog/cache_loss_repro_test.go` を新規作成し、Proposed Changes の補助関数と 10 個の試験を書く。
    *   開発中の速いフィードバックのため、`features/tt` ディレクトリで `backlog` パッケージの `TestCacheLossRepro` だけを直接実行して確かめてよい
        （testing-rules §4 の「特定ディレクトリでの開発作業」の例外）。最終の検証は必ずスクリプトで行う。
2.  **最初の実行で期待を確かめる**:
    *   期待どおりなら次へ進む。食い違った項目は、実際の挙動を記録し、試験と仕様（033）の期待を実際に合わせて直す。
        食い違いの内容は、最終報告で必ず示す（製品の不具合の発見として扱う）。
3.  **変異確認**:
    *   断言を一時的に反転し（例: `Removed == 2` を `Removed == 0` にする）、試験が失敗することを確かめて、元に戻す。コミットしない。
4.  **パッケージ試験をコミットする**:
    *   `git add features/tt/internal/kdb/backlog/cache_loss_repro_test.go`、`git commit -m "test(tt): pin backlog behavior when the SQLite cache is lost (package)"`。
5.  **CLI 試験を書く**:
    *   `tests/tt/tt_kdb_cache_loss_repro_test.go` を新規作成し、補助関数と 8 個の試験を書く。
    *   `bin/tt.exe` は `scripts/process/build.sh` が作る。ビルドの後に試験を流す。
6.  **ビルド＋単体テスト**:
    *   `scripts/process/build.sh` を実行する。失敗したら、次へ進まずに直す。
7.  **CLI 試験を流して期待を確かめる**:
    *   `scripts/process/integration_test.sh --categories "tt" --specify "TestKdbRepro"` を実行する。
    *   食い違いは手順 2 と同じに扱う。断言の変異確認も行う。
8.  **CLI 試験をコミットする**:
    *   `git commit -m "test(tt): pin backlog and systematize behavior when the cache is lost (cli)"`。
9.  **回帰確認**:
    *   既存の KDB 試験を流し、補助関数の追加が既存の試験に影響していないことを確かめる。
10. **仕様と計画書を更新する**:
    *   食い違いがあれば、仕様（033）の期待を直す。本計画書の末尾「実行結果の記録」に、ログの要点を書く。
    *   `git diff --stat main~N` などで、`features/tt/` の `_test.go` 以外が変更されていないこと（R10）を確かめる。
11. **遠方知識の記録**:
    *   `record-far-knowledge` スキルに従って判定し、「no update」または記録の結果を報告する。`git push` は行わない（ユーザーが明示したときだけ）。
12. **Verification Plan の実行**（下記）。

## Verification Plan

### Automated Verification

1.  **Build & Unit Tests**（パッケージ試験を含む）:
    ```bash
    ./scripts/process/build.sh
    ```
    *   **Log Verification**: ログに `TestCacheLossRepro_` の各試験が `PASS` で出ること。`SKIP` が無いこと。
        `t.Logf` の出力（`REPRO-PIN` の事実、経過時間）が出ていること。

2.  **Integration Tests**（CLI 試験。ビルドの成功後に実行する）:
    ```bash
    ./scripts/process/integration_test.sh --categories "tt" --specify "TestKdbRepro"
    ```
    *   **Log Verification**: 8 個の `TestKdbRepro*` が `PASS` であること。`TestKdbReproWorktreeSystematizeEmptiesCorpus` のログに、
        削除されたファイル数と `git status --porcelain` の削除行が出ていること。

3.  **既存の KDB 試験の回帰確認**:
    ```bash
    ./scripts/process/integration_test.sh --categories "tt" --specify "TestKdbBacklog|TestKdbTrack|TestKdbPaths"
    ```

4.  **E2E Tests**: 追加の画面は無い。CLI 試験（`tests/tt/`）が、実際のバイナリと実際の git worktree を通る E2E の役割を持つ。
    手動のコマンド実行は、検証の代替にしない。

本変更は GUI、LLM、taskengine、template に触れないため、これらのカテゴリは実行しない。
オプションなしの全カテゴリ実行は、本変更の検証には使わない。

### セルフレビュー（testing-rules §8.4）

1.  **網羅性**: 全試験が成功すれば、調査で挙げた六つの事実と、その対照（壊れた DB の失敗、正しい復旧、キャッシュありの `skip`）が、
    実行で確かめられたと言える。
2.  **証拠の十分性**: 終了コード、JSON の値、ファイルの有無と件数、`git status` の結果、ファイルの SHA-256 を確かめる。
3.  **迂回の排除**: 破壊経路は、モックを使わず、実際の `tt` と実際の git worktree を通る。元のリポジトリが変わらないことも確かめ、
    削除が worktree の中だけで起きたことを示す。
4.  **依存関係**: パッケージ試験（末端）が先に成立していることを前提に、CLI 試験を読む。

### 総合判定（testing-rules §9）

全試験の完了後、次を確認して、総合判定を「実行結果の記録」に書く。

- スキップされた試験が無いこと。`SKIP`、`WARN` がログに無いこと。
- 試験のログに `panic`、`ERROR` が無いこと（`tt` が失敗 JSON を出す試験の想定内の出力を除く）。
- 各試験が単独（`--specify` で 1 件だけ）でも通ること（順序に依存しない）。
- 食い違いがあった場合、その内容と、仕様の直しを示すこと。

## Documentation

#### [MODIFY] `prompts/phases/000-foundation/branches/main/ideas/033-Tt-Kdb-Backlog-Cache-Loss-Repro-Tests.md`
*   **更新内容**: 試験名の対応表に `TestKdbReproLostCacheStatusInWorktree` を足す。実行で分かった期待の食い違い（ロックの失敗メッセージなど）を反映する。

## 実行結果の記録

### 実行したコマンド

1. `./scripts/process/build.sh`: 成功（76 秒）。`TestCacheLossRepro_*` の 10 件が `PASS`。
2. `./scripts/process/integration_test.sh --categories "tt" --specify "TestKdbRepro"`: 8 件が `PASS`（約 7 秒）。
3. `./scripts/process/integration_test.sh --categories "tt" --specify "TestKdbBacklog|TestKdbTrack|TestKdbPaths"`: 失敗 0 件。
4. 8 件の CLI 試験のうち、7 件を `--specify "^名前$"` で単独実行して `PASS`。残る 1 件（`TestKdbReproWorktreeSystematizeEmptiesCorpus`）は、
   変異確認の実行で単独実行されている。
5. 変異確認: パッケージ試験（`Removed` の期待値、エラー文言）と CLI 試験（削除件数、`action`）の断言を一時的に反転し、
   それぞれ `FAIL` になることを確かめて元に戻した（コミットしていない）。

### 期待と実際の食い違い

食い違いは無かった。調査（コード読解）で予想した全ての挙動が、実行で確かめられた。

| 確かめた事実 | 実測の証拠 |
| :--- | :--- |
| 欠落した DB は黙って作られる | `Open` が成功して 0 行の DB を作る。`list`、`status`、`get` も DB を作る。出力に `cache` が出ない |
| 欠落した `data/items.json` の扱いが操作で違う | `restore` は `data/items.json not found`（終了コード 1）。`merge` は成功して `[]` を書く |
| `pack` が空の入力を拒否しない | `Pack([]Record{})` が 2 件を削除し、エラーが無い。`Ops.Pack` も空の `data/items.json` で成功する |
| 新しい worktree の `systematize` が corpus を空にする | 終了コード 0、`ok: true`、`action: systematized`。コミット済みの 2 ファイルが削除された（`git status` に削除 2 件）。元のリポジトリは変化なし |
| cwd がワークスペースになる | サブディレクトリで `status` が別の空のキャッシュを作る。`systematize` はサブディレクトリに空の corpus を作り、ルートの corpus は変わらない |
| 未共有のアイテムは検知できずに消える | キャッシュ削除の後、`item_count` と `total` が 0。出力に喪失を示す語が無い |
| 壊れた DB は失敗する | 終了コード 1、`failed to migrate the database: file is not a database (26)`。ファイルは変わらない |
| ロックされた DB は失敗する | 約 5.2 秒後に `failed to migrate the database: database is locked (5) (SQLITE_BUSY)` |
| 正しい復旧は成り立つ | `unpack` と `restore` の後に `dirty: false`、2 件。`systematize` は `skip` |

### 副次的な発見

- 壊れた DB とロックされた DB が、どちらも `failed to migrate the database` で始まる同じ形のエラーになる。ロックは移行の失敗ではないため、
  原因の分類としては誤解を招く（仕様 Q5）。

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- 追加した試験: パッケージ 10 件、CLI 8 件（計 18 件）
- 成功: 18 件
- 失敗: 0 件
- 事実上スキップ: 0 件

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | 追加した試験に `t.Skip` は無い。ビルドのログの `SKIP: file already exists` は、無関係な既存試験（`TestWriteFileWithMode_Skip_Existing`）の製品側の表示である |
| 2 | 部分的なエラー | ✅ | `panic`、`ERROR` は、追加した試験のログに無い。`tt` が失敗 JSON を出す試験の出力は、想定内である |
| 3 | 迂回処理による偽成功 | ✅ | 破壊経路は、実際の `tt.exe` と実際の `git worktree` を通る。モックは無い |
| 4 | アダプタ・設定の誤適用 | ✅ | 組み込みの backlog が使われ、`entries[0].id == backlog` を確かめた。作業ディレクトリと環境変数は `blEnv()` で固定した |
| 5 | テスト間の依存・順序 | ✅ | 試験は一時ディレクトリだけを使い、単独実行でも通る |
| 6 | カバレッジの妥当性 | ✅ | 仕様の R1〜R10 と任意要件 O1 に、試験が対応している（Requirement Traceability を参照） |
| 7 | 外部システムの状態 | ✅ | 外部システムは使わない。`git` は 2.53.0 |

#### 判定理由
再現テストは、現状の挙動を固定する形のため、成功することは「危険な挙動が実際に起きる」ことの証拠になる。変異確認で断言が実際に
失敗しうることを確かめ、対照の試験（壊れた DB、正しい復旧、キャッシュありの `systematize`）で「無いときだけ危険」であることを切り分けた。
修正は含めていないため、危険な挙動そのものは残っている。
