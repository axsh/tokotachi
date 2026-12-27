# 037-Hierarchical-Branch-Paths

> **Source Specification**: `prompts/phases/000-foundation/branches/main/ideas/036-Hierarchical-Branch-Paths.md`

## Goal Description

スラッシュを含むブランチ名を、worktree、状態ファイル、バックログ、メモリ、ドキュメントのすべてで階層ディレクトリとして扱えるようにする。作成前の検証で他のブランチのデータを保護し、既存の平坦な保存先からデータを失わずに移行する。

## User Review Required

None.

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| R1: ブランチ名と経路の検証 | `pkg/branchpath`、CLI、`tokotachi.go`、`pkg/state`、バックログのパス解決 |
| R2: worktree 作成時のデータ保護 | `pkg/worktree/worktree.go` |
| R3: 子 worktree の再帰検出と安全な削除 | `pkg/worktree/worktree.go`、`pkg/action/delete.go` |
| R4: 状態ファイルの再帰走査 | `pkg/state/state.go` |
| R5: `_runs/` の Git 除外 | `.gitignore`、`scaffold.yaml` |
| R6: バックログ項目と旧 Markdown | `features/tt/internal/kdb/backlog/` |
| R7: バックログ作業ストアの階層化と移行 | `features/tt/internal/kdb/paths/paths.go`、`backlog/migrate_branch.go` |
| R8: メモリの階層化、探索、移行 | `record/branch.go`、`emitter/branch_skills.go`、`memory/frontmatter.go`、移行スクリプト |
| R9: 削除後の空ディレクトリの後片付け | `pkg/action/delete.go`、`pkg/action/close.go` |
| R10: 手順書と配布物 | `prompts/manifest/`、カタログ、各エージェントへの配布物 |
| O1、O2 | 任意要件のため実施しない |

## Proposed Changes

### 保存先

| データ | スラッシュなし | スラッシュあり（`feature/team/foo`） |
| :--- | :--- | :--- |
| worktree | `work/<branch>/` | `work/feature/team/foo/` |
| 状態ファイル | `work/<branch>.state.yaml` | `work/feature/team/foo.state.yaml` |
| バックログ | `data/<BranchID>/backlog.sqlite` | `data/feature/team/foo/backlog.sqlite` |
| メモリ | `prompts/memory/branches/BR-<slug>-<merge-base>/skills/` | `prompts/memory/branches/feature/team/foo/BR-<merge-base>/skills/` |

ディレクトリ作成は既存の `git worktree add` と `os.MkdirAll` を使う。`work/.codestatus.lock` は変更しない。

### テスト（先行作成）

#### [NEW] テストファイル

- `pkg/branchpath/branchpath_test.go`
- `pkg/worktree/hierarchical_test.go`
- `pkg/state/hierarchical_test.go`
- `pkg/action/hierarchical_test.go`
- `features/tt/internal/kdb/backlog/hierarchical_test.go`
- `features/tt/internal/agent/record/branch_hierarchical_test.go`
- `features/tt/internal/prompt/memory/frontmatter_hierarchical_test.go`
- `features/tt/internal/prompt/emitter/branch_skills_hierarchical_test.go`
- `tests/tt/tt_hierarchical_branch_test.go`
- `tests/tt/tt_hierarchical_branch_backlog_test.go`
- `tests/tt/tt_hierarchical_branch_memory_test.go`
- `tests/tt/tt_hierarchical_branch_docs_test.go`

内容は Verification Plan に記載する。

### 共通の検証

#### [NEW] `pkg/branchpath/branchpath.go`

```go
package branchpath

func Validate(branch string) error
func CheckPath(root, branch string) error
func IsLink(info os.FileInfo) bool
```

* **Logic**:
  * `Validate` は次を拒否する。空文字列、`@`、先頭の `-`、`..`、`@{`、末尾の `.`、制御文字（0x20 未満と 0x7f）、空白、`~ ^ : ? * [ \ < > " |`。
  * `/` で分割した各要素について、空要素、`.` で始まる要素、`.lock` で終わる要素、Windows 予約名（`CON`、`PRN`、`AUX`、`NUL`、`COM1`〜`COM9`、`LPT1`〜`LPT9`）を拒否する。予約名は大文字小文字を区別せず、最初の `.` より前の部分で比較する。
  * `CheckPath` は、`root` から各要素を順に `os.Lstat` する。シンボリックリンク、または Windows のジャンクション（`os.ModeIrregular`）があればエラーにする。存在しない要素に達したら終了する。
  * 検証対象は、管理対象のルート（`work/` など）より下の各要素とする。

### worktree と状態管理

#### [MODIFY] `pkg/worktree/worktree.go`

* **Logic**:
  * `Create` の先頭で `checkCreate(branch)` を実行する。
  * `branchpath.Validate(branch)` と `branchpath.CheckPath(filepath.Join(m.RepoRoot, "work"), branch)` を呼ぶ。状態ファイル `branch+".state.yaml"` の経路も確認する。
  * 作成先の各親について、`.git` を持つ worktree、通常ファイル、または対応する `<親>.state.yaml` があればエラーにする。
  * ローカル Git ブランチを `git -C <RepoRoot> for-each-ref --format=%(refname) refs/heads` で直接読み取る。dry-run でも実際のブランチを確認するためである。作成対象の親または子にあたるブランチがあればエラーにする。リポジトリでない一時ディレクトリでは、この読み取りを省略する。
  * 作成先を `os.Lstat` する。
    * 存在しない場合は続行する。
    * シンボリックリンクまたは通常ファイルの場合はエラーにする。
    * `.git` を持つディレクトリの場合は、既存の動作を維持する。
    * `.git` のないディレクトリで内容がある場合は、パスを含むエラーを返す。
    * `.git` のない空ディレクトリの場合は、dry-run でなければ `os.Remove` で削除する。
  * 検証がすべて成功した後に、既存の `Prune` と worktree 作成を行う。
  * `FindNestedWorktrees` は `<worktree>/work/` を `filepath.WalkDir` で走査する。ディレクトリに `.git` があれば、相対パスを `filepath.ToSlash` で返して `filepath.SkipDir` とする。リンクはたどらない。
  * `Remove` は、ブランチ名と経路を検証する。dry-run ではファイルを直接削除しない。削除対象の内部に子 worktree が残っている場合は、削除前にエラーにする。

#### [MODIFY] `pkg/state/state.go`

* **Logic**:
  * `ScanStateFiles` を `filepath.WalkDir` に変更する。
  * `work/` がなければ空のマップを返す。
  * `work/` より下のディレクトリに `.git` があれば `filepath.SkipDir` とする。リンクのディレクトリには入らない。
  * 通常ファイルで名前が `.state.yaml` で終わるものを読み、`work/` からの相対パスから接尾辞を除いてスラッシュ区切りのブランチ名にする。破損ファイルは従来どおり読み飛ばす。
  * `func CheckBranch(repoRoot, branch string) error` を追加し、`branchpath.Validate` と、worktree および状態ファイルの経路を検証する。

#### [MODIFY] `pkg/action/delete.go`、`pkg/action/close.go`

* **Logic**:
  * `Delete` と `Close` の先頭、状態ファイルを読む前に `state.CheckBranch` を実行する。
  * 深さの上限で子が残る場合、または子の削除に失敗した場合は、親を削除せずエラーを返す。
  * 親を削除する直前に子 worktree を再検出し、残っていればエラーにする。dry-run では子が残るため、この再検出を省略する。
  * dry-run では、状態ファイルの削除と後片付けを行わない。
  * 状態ファイルを削除した後、`work/<branch>` の親から `work/` の手前まで、空のディレクトリだけを `os.Remove` する。リンクまたは空でないディレクトリに達したら停止する。失敗は警告にする。
  * `Close` は最後に `Delete` を呼ぶため、同じ後片付けが適用される。

#### [MODIFY] `features/tt/cmd/common.go`、`features/tt/cmd/create.go`、`features/tt/cmd/open.go`、`tokotachi.go`

* **Logic**:
  * CLI の `InitContext` とライブラリの `validateBranch` に `branchpath.Validate` を追加する。`main` と `master` の禁止は維持する。
  * `tt create`、`tt open`、ライブラリの作成処理は、既存 worktree の有無を確認する前に `state.CheckBranch` を実行する。
  * `tt open --dry-run` が状態ファイルを書き込まないようにする。

### バックログ

#### [MODIFY] `features/tt/internal/kdb/paths/paths.go`

```go
type Paths struct {
    // 既存フィールドは維持する
    DataRoot     string // shared/kdb/backlog/data
    LegacyDBPath string // 旧形式の backlog.sqlite。移行不要なら空
    Hierarchical bool
}
```

* **Logic**:
  * `resolveBranch` で、取得したブランチ名が空でなければ `branchpath.Validate` を実行する。
  * 既定の保存先で、ブランチ名に `/` が含まれる場合は `filepath.Join(dataRoot, filepath.FromSlash(p.Branch))` を使う。それ以外は `BranchID(p.Branch)` を維持する。
  * `DataRoot` は `filepath.Dir(p.CorpusDir)/data` とする。スラッシュを含む既定の保存先では、`LegacyDBPath` を `data/<BranchID>/backlog.sqlite` に設定する。
  * `BL_DATA_DIR` または `BL_DB_PATH` がある場合は、明示された保存先を使い、`LegacyDBPath` を空にする。
  * パス解決ではファイルを移動しない。

#### [NEW] `features/tt/internal/kdb/backlog/migrate_branch.go`

```go
func (o Ops) prepareBranchStore() error
```

* **Logic**:
  1. `Hierarchical` でなければ何もしない。
  2. `branchpath.CheckPath` で保存先の経路を確認する。
  3. データルートより下の各親に `backlog.sqlite` があれば衝突エラーにする。
  4. 旧 DB が存在する場合、または移行が必要な場合は、`data/.branch-migration.lock` を `internal/filelock` で取得する。最大5秒待ち、取得できなければエラーにする。
  5. ロック取得後に新旧の存在を再確認する。
  6. 新旧の両方がある場合は、両方のパスを含むエラーにする。
  7. 旧 DB だけがある場合:
     * 旧 DB を直接開き、`meta.branch` を読む。対象ブランチと一致しない場合は、旧 DB を残してエラーにする。
     * 新しい保存先の親を作成し、同じディレクトリ内の一時ファイルへ `VACUUM INTO ?` で複製する。
     * 複製先で `PRAGMA quick_check` を実行し、`meta.branch` を再確認する。
     * 複製先を新しい DB 名へ `os.Rename` する。
     * 旧 DB と `-wal`、`-shm` を削除し、旧ディレクトリが空なら削除する。
     * 移行元と移行先を `o.note` で通知する。
     * 確定前に失敗した場合は一時ファイルを削除し、旧 DB を残してエラーを返す。
  8. 新しい DB が既存の場合も、`meta.branch` が空でなく対象ブランチと異なればエラーにする。

#### [MODIFY] `features/tt/internal/kdb/backlog/ops_crud.go`、`ops_pipeline.go`

* **Logic**:
  * `openStore` と `openExistingStore` の先頭、corpus の移行より前に `prepareBranchStore` を呼ぶ。
  * `legacyWarnings` は `o.P.DataRoot` が設定されていればそれを使い、未設定なら従来の `filepath.Dir(o.P.DataDir)` を使う。
  * `removeEmptyStore` は、データルートに達するまで空の親ディレクトリを削除する。

#### [MODIFY] `features/tt/internal/kdb/backlog/item.go`、`ops_crud.go`、`importmd.go`

* **Logic**:
  * `CheckBranchName(v string) error` を追加する。`/` を含まない値は既存の `CheckName("branch", v)` と同じにする。`/` を含む値は各要素が `^[A-Za-z0-9._-]+$` に一致し、`.` と `..` でないことを確認する。
  * `Add` と `parseSelector` のブランチ検証を `CheckBranchName` に置き換える。`phase` は `CheckName` のままにする。
  * `mdPathRE` を次に変更する。
    ```go
    mdPathRE = regexp.MustCompile(`(?:^|/)prompts/phases/([^/]+)/branches/(.+)/backlogs/(\d+)-([^/]+)\.md$`)
    ```
    貪欲な `(.+)` により、末尾の `backlogs/` が境界になる。取り込み時にブランチ名を検証し、不正な場合は警告して取り込まない。

### メモリ

#### [MODIFY] `features/tt/internal/agent/record/branch.go`

* **Logic**: ブランチ名に `/` が含まれ、`branchpath.Validate` を通る場合は、`id = git.Branch + "/BR-" + short` とする。それ以外は従来の `BR-<slug>-<short>` を使う。`Slugify` 自体は変更しない。

#### [MODIFY] `features/tt/internal/prompt/emitter/branch_skills.go`

* **Logic**:
  * `prompts/memory/branches/` を再帰的に走査する。
  * 直下のディレクトリは、既存互換のため、その直下に `skills/` があれば旧形式として読む。仕様上の旧形式は `BR-*` だが、既存の探索は名前で制限していないため、直下のパッケージは従来どおり読む。
  * 3階層以上下のディレクトリで、名前が `BR-` で始まり `skills/` を持つものは、新形式として読む。
  * 読み込んだ `skills/` の内部は探索しない。リンクはたどらない。
  * `BranchID` は `prompts/memory/branches/` からのスラッシュ区切りの相対パスとする。

#### [MODIFY] `features/tt/internal/prompt/memory/frontmatter.go`

* **Logic**: パスを `/` に正規化し、`memory` 要素の直後が `var` または `schemas` である場合に除外する。ブランチ内の `var`、`schemas` では除外しない。

#### [NEW] `scripts/utils/migration/migrate_memory_branch_packages.sh`

* **Logic**:
  * Bash から Python を呼び出す。`--help`、既定の dry-run、`--apply`、繰り返し可能な `--map <旧ID>=<ブランチ名>`、`--root <dir>` に対応する。
  * `prompts/memory/var/intake/` の JSON イベント、`index.db` の `intake_events`、`prompts/memory/var/logs/agent-notify.ndjson` から、元のブランチ名と旧 ID を集める。
  * `prompts/memory/branches/` 直下の旧パッケージごとに対応を調べる。
  * 元のブランチ名が一意でスラッシュを含む場合、旧 ID の末尾から merge-base を取り、`<branch>/BR-<merge-base>/` へディレクトリ全体を移動する。
  * `--map` は、その旧 ID について利用者の指定を優先する。
  * 不明、曖昧、移行先が既存、移行先の経路がリンク、のいずれでも旧ディレクトリを残して警告する。
  * 過去のイベントは書き換えない。

### Git 除外設定とドキュメント

#### [MODIFY] `.gitignore`、`catalog/originals/axsh/go-standard-project/scaffold.yaml`

* **Logic**: 既存の `prompts/phases/*/branches/*/_runs/` を残し、`prompts/phases/*/branches/**/_runs/` を追加する。後者は任意の深さに一致する。

#### [MODIFY] プロンプト

* **Logic**:
  * `procedures/create-specification.md`（`ideas`）、`procedures/create-implementation-plan.md`（`plans`）、`procedures/test-generator.md`（`plans`）、`procedures/create-reproducible-report.md`（`_runs/procedures`）に次を記載する。
    > `[Branch]` には、現在の Git ブランチ名をそのまま使う。スラッシュを含む場合も置換しない。ディレクトリが存在しない場合は、`mkdir -p "prompts/phases/[Phase]/branches/[Branch]/<種類>"` で親を含めて作成する。シェルコマンドに渡すパスは引用符で囲む。
  * 各手順書の `git add` などで引用符のないブランチパスを引用符で囲む。
  * `procedures/investigate.md` はすでに対応済みであることを確認し、引用符の説明がなければ補う。
  * `refs/vibe-coding-standard.md` の `{branch_id}` を、現在作業中の Git ブランチ名そのもの（例: `feature/team/foo`）と定義する。
  * `policies/project-instructions.md` のディレクトリ構造に、ブランチ名をそのまま使うことを追記する。
  * `procedures/systematize-far-knowledge.md` に新旧の配置を記載する。過去のイベントの旧 ID ではなく、イベントの `branch_package.branch` と `merge_base` から現在の配置先を求める。変更可能範囲を `prompts/memory/branches/**/skills/` にする。
  * `capabilities/knowledge-database.md`、`procedures/create-backlog-item.md`、`features/tt/cmd/kdb_backlog_help.go` に、スラッシュを含むブランチの保存先を追記する。
  * 変更したプロンプトをカタログへ反映する。カタログに無関係な未コミット変更があるファイルは、該当箇所だけを変更する。
  * 前回と同様に、別 worktree で dry-run 後に `tt prompt update --target all` を実行し、関連する配布物だけを本体へ反映する。

## Step-by-Step Implementation Guide

1. - [x] **テストの先行作成とレッド確認**:
   * 既存の API を使う統合テストと単体テストを先に作成する。
   * `./scripts/process/build.sh --skip-frontend` の後、`./scripts/process/integration_test.sh --categories tt --specify "TestHierarchicalBranch"` を実行し、失敗を記録する。
   * 新しい API を使う単体テストは、その API を実装する直前に作成し、失敗を確認する。
2. - [x] **worktree と状態管理**:
   * 共通検証、作成前の検証、状態走査、子 worktree の検出、削除後の後片付けを実装する。
   * ビルドと関連テストが成功したらコミットする。
3. - [x] **バックログ**:
   * 項目の検証、旧 Markdown、保存先、移行を実装する。
   * ビルドと関連テストが成功したらコミットする。
4. - [x] **メモリ**:
   * ID、探索、除外判定、移行スクリプトを実装する。
   * ビルドと関連テストが成功したらコミットする。
5. - [x] **Git 除外設定とドキュメント**:
   * 除外設定、手順書、ヘルプ、カタログを更新し、デプロイしてコミットする。
6. - [x] **Verification Plan の実行**:
   * 以下の検証と総合判定を実施し、本計画書に記録する。
   * 遠方知識を記録して `git push` する。

## Verification Plan

### テスト項目

1. **共通検証（単体）**: 正常な `main`、`feature/team/foo`、日本語ブランチを許可する。空文字列、`/a`、`a/`、`a//b`、`../x`、`a/../b`、`a\\b`、`C:/x`、`a/CON`、`a/.hidden`、`a/b.lock` を拒否する。
2. **状態走査（単体）**: 1階層と3階層の状態、worktree 内の状態ファイル、破損ファイル、`work/` なしを確認する。
3. **worktree（単体）**: 空の残骸、内容のある残骸、通常ファイル、親 worktree、dry-run、子 worktree の再帰検出を確認する。
4. **削除（単体）**: 子の削除失敗時に親が残ること、空ディレクトリの後片付けを確認する。
5. **メモリとバックログ（単体）**: メモリ ID の生成、新旧配置の探索、`var` と `schemas` の除外範囲、バックログ項目のブランチ検証をテーブル駆動で確認する。
6. **統合テスト**:
   * `TestHierarchicalBranchCreateSafety`: 実際の一時 Git リポジトリで `tt create feature/team/foo` を実行する。`feature` の作成と dry-run、逆方向の衝突、不正な名前を確認する。既存 worktree の再作成は成功する。
   * `TestHierarchicalBranchDelete`: 子 worktree `child/nested` を持つ親を削除する。子にアクティブな状態がある場合は親も残る。兄弟ブランチが残る場合と、最後のブランチを削除する場合を `delete` と `close` で確認する。
   * `TestHierarchicalBranchState`: `tt list --json` に階層内の状態が表示される。
   * `TestHierarchicalBranchBacklogItems`: 追加、取得、更新、解決、`phase` の拒否、不正なブランチ、旧 Markdown のファイル指定とディレクトリ指定。
   * `TestHierarchicalBranchBacklogMigration`: 旧 DB の未 `pack` データを移行する。初回が `pack` の場合、新旧競合、破損した旧 DB、明示的な保存先、旧ファイル警告、`tt kdb-track` を確認する。
   * `TestHierarchicalBranchMemory`: 新旧のメモリを4エージェントへ配布し、再デプロイ後も残ることを確認する。`skills`、`var`、`schemas` を含むブランチを使う。移行スクリプトの dry-run、適用、曖昧な対応を確認する。
   * `TestHierarchicalBranchGitignore`: 本体とカタログの設定を一時 Git リポジトリで確認する。
   * `TestHierarchicalBranchDocs`: 本体、カタログ、配布物の手順書を確認する。

### テスト項目のセルフレビュー

* **網羅性**: R1 から R10 を単体テストまたは統合テストで確認する。
* **証拠の十分性**: エラーだけでなく、保護対象ファイルの内容が残ること、移行後のデータが一致することを確認する。
* **迂回排除**: 統合テストはビルド済みの `tt` を一時リポジトリで実行する。
* **依存関係**: 共通検証から各機能、統合テストの順に実装する。各統合テストは独立した一時ディレクトリを使う。
* **観点**: 正常系、不正入力と境界値、実際の Git と SQLite、移行前後のデータ一致、作成と削除の状態遷移、環境変数による保存先の指定、空ディレクトリや一時ファイルの残存を確認する。

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```
2. **Integration Tests**:
   ```bash
   ./scripts/process/integration_test.sh --categories tt --specify "TestHierarchicalBranch"
   ./scripts/process/integration_test.sh --categories tt --specify "TestTtCreate|TestTtDelete|TestTtOpen|TestTtClose"
   ./scripts/process/integration_test.sh --categories tt --specify "TestKdbBacklog|TestKdbRepro|TestKdbTrackSystematizeBacklog|TestKdbPaths"
   ./scripts/process/integration_test.sh --categories tt --specify "TestCatalogCodeContentKdbSuite|TestInvestigateWorkflow"
   ```
   * **Log Verification**: 新規テストがすべて実行され、成功すること。意図したエラー以外の `panic` やスキップがないこと。無関係な未コミット変更によるカタログテストの失敗は、別 worktree で切り分ける。
3. **E2E Tests**:
   Web 画面はないため、`tests/tt/` で実際の CLI を実行する上記の統合テストを E2E 相当とする。
   #### [NEW] `tests/tt/tt_hierarchical_branch_test.go` ほか
   * **テストケース**: 上記の `TestHierarchicalBranch*`
   * **検証ポイント**: CLI の終了コード、出力、作成・保持・削除されたファイル。

### 総合判定

全テスト完了後、`.cursor/rules/testing-rules.mdc` §9 の7項目を確認し、本計画書に総合判定結果を記録する。

### 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- 全テスト数: 単体テスト 1,490 件、統合テスト 134 件（いずれもサブテストを含む）
- 成功: 単体テスト 1,490 件、統合テスト 133 件（本体の作業ツリー）
- 失敗: 統合テスト 1 件（本体の作業ツリーのみ。下記の無関係な未コミット変更が原因）
- 事実上スキップ: 0 件

`./scripts/process/build.sh` は成功した。新規の統合テスト `TestHierarchicalBranch*` 8 件と、既存の worktree およびバックログの統合テストはすべて成功した。本体の作業ツリーでは、既存の `TestCatalogCodeContentKdbSuite` が、作業開始前から存在したカタログの `capabilities/knowledge-database.md` の未コミット変更により失敗した。この変更を含まない別 worktree では、同テストと調査ワークフロー、今回のドキュメントおよび Git 除外設定のテストがすべて成功した。

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | スキップされたテストはない。フロントエンドの省略は、フロントエンドプロジェクトが存在しないためである |
| 2 | 部分的なエラー | ✅ | panic はない。単体テストの警告とエラーは、DB ロック、スキーマ検証、既存ファイルの保持などを確認する既存テストの想定出力と、既存のプロンプトサイズおよびテンプレートに関する警告である |
| 3 | 迂回処理による偽成功 | ✅ | 移行テストは、未 pack のバックログデータと新旧メモリの内容を移行後に確認している |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | ビルド済みの `tt` を一時 Git リポジトリで実行し、実際のファイルと SQLite を確認した |
| 5 | テスト間の依存・順序問題 | ✅ | 各統合テストは独立した一時ディレクトリを使う。ドキュメントと Git 除外設定のテストは、単独の絞り込みと全体の実行の両方で成功した |
| 6 | カバレッジの妥当性 | ✅ | R1 から R10 を単体テストと統合テストで確認した |
| 7 | 外部システムの状態 | ✅ | ローカルの一時 Git リポジトリ、ローカルの bare リモート、SQLite を使用した |

#### 判定理由
スラッシュを含むブランチ名の作成、一覧表示、削除、バックログとメモリの保存および移行、ドキュメントの配布を確認できた。不正な名前や衝突時に既存データが残ることも確認した。

#### デプロイ記録
別 worktree で `tt prompt update --target all --dry-run` を実行した後、`tt prompt update --target all` が Cursor、Antigravity、Codex、Claude Code のすべてで成功した。`source_digest` は `f0405c37e55a820f339d63214a46cd31d4562183c5f88bcdb3cb5fa6d231e85e` から `33fbe35ab92c89f5312bf2d75c4e2969e17b78c9425dbfd942b1c2852c49dd70` に変わった。関連する36個の配布ファイルに今回の変更だけを反映し、作業開始前からの未コミット変更は保持した。

## Documentation

`prompts/specifications` は存在しない。上記のプロンプトと CLI ヘルプを更新する。
