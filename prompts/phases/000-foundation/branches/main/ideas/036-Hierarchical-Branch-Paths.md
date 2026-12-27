---
apiVersion: agent.meta/v1
id: Hierarchical-Branch-Paths
kind: idea
title: スラッシュを含むブランチ名を階層ディレクトリとして扱う
status: draft
---

# スラッシュを含むブランチ名を階層ディレクトリとして扱う

## 1. 背景 (Background)

Tokotachi (`tt`) では、`feature/team/foo` のようなスラッシュを含むブランチ名を、`feature/team/foo/` という階層ディレクトリとして扱いたい。

調査の結果、worktree、状態ファイル、バックログ DB のディレクトリ作成は、すでに親ディレクトリを含めて作成できる。`git worktree add` と `os.MkdirAll` が再帰的に作成するため、段階的な `mkdir` を追加する必要はない。

一方、次の問題がある。

- worktree 作成前の処理は、`.git` がない既存ディレクトリを再帰削除する。`work/feature/team/foo` がある状態で `tt create feature` を実行すると、`work/feature` 以下のデータが失われる。この削除は dry-run でも実行される。
- 状態ファイルの一括走査と、削除時の子 worktree の検出は、`work/` の直下だけを調べる。
- バックログ項目の `branch` はスラッシュを拒否し、旧 Markdown の取り込みも1階層のブランチだけを認識する。
- バックログの作業ストアとメモリのブランチスキルは、スラッシュを含むブランチ名を平坦な名前に変換して保存する。
- `.gitignore` は、階層内のブランチの `_runs/` を除外しない。

本仕様は、スラッシュを含むブランチ名の調査レポート（`tmp/branch-slash-investigation.md`、Git 管理外）の推奨事項1から5をすべて実現する。

## 2. 要件 (Requirements)

### 必須要件

#### R1: ブランチ名の検証

- worktree、状態ファイル、バックログの作業ストアを作成・削除する前に、ブランチ名を検証する。CLI と Go ライブラリの両方に適用する。
- Git のブランチ名規則に従わない名前を拒否する。空文字列、先頭または末尾の `/`、連続する `/`、`.` または `..` の要素、`.` で始まる要素、`.lock` で終わる要素、`..`、`@{`、制御文字、空白、`~`、`^`、`:`、`?`、`*`、`[`、`\` を含む。
- 絶対パスと Windows のドライブ指定を拒否する。Windows の予約名（`CON`、`PRN`、`AUX`、`NUL`、`COM1`〜`COM9`、`LPT1`〜`LPT9`。拡張子付きを含む）と、末尾が `.` の要素も拒否する。
- バックログの `BL_BRANCH` にも同じ検証を適用する。
- 作成先までの既存の経路にシンボリックリンクまたはジャンクションがあり、管理対象のルート外へ出る可能性がある場合は、ファイル操作の前にエラーにする。
- `main` と `master` の worktree 操作を禁止する既存の制限は維持する。

#### R2: worktree 作成時のデータ保護（推奨事項1）

- `tt create`、`tt open`、およびライブラリの `Manager.Create` は、削除や `git worktree prune` などの変更を行う前に、作成先と既存のブランチを確認する。
- 作成先が、他の worktree、状態ファイル、またはその他のファイルを含む `.git` なしのディレクトリである場合、何も削除せず、対象パスを含むエラーを返す。`.git` なしの空ディレクトリだけを削除できる。仮の決定は `backlog:522798ec-c397-408a-81c2-76c811d9c417` に記録した。
- 作成先が通常のファイルまたはシンボリックリンクである場合も、削除せずエラーにする。
- 作成先の親が既存の worktree である場合、その worktree の内部に作成せずエラーにする。
- ローカル Git ブランチに、作成対象の親または子にあたる名前が存在する場合も、変更前にエラーにする。例えば `feature/team/foo` があるときの `feature`、およびその逆である。
- dry-run では、通常実行と同じ検証を行い、ディレクトリやファイルを変更しない。
- 既存の有効な worktree を再度開く場合の動作は維持する。

#### R3: 子 worktree の再帰的な検出と安全な削除（推奨事項1）

- `FindNestedWorktrees` は、`<worktree>/work/` 以下を再帰的に調べ、`.git` を持つ worktree を `<worktree>/work/` からのスラッシュ区切りの相対パスで返す。
- 子 worktree を見つけた時点で、その子の内部への走査は止める。さらに深い子は、その子 worktree の削除処理が検出する。シンボリックリンクはたどらない。
- 検出した子 worktree を削除前の確認表示に含め、親より先に削除する。
- 子 worktree の削除に失敗した場合、または深さの上限により子が残る場合は、親 worktree を削除せずエラーを返す。`git worktree remove` の失敗後に行う直接削除でも、残っている子 worktree を削除しない。

#### R4: 状態ファイルの再帰的な走査（推奨事項2）

- `ScanStateFiles` は `work/` 以下を再帰的に調べ、`work/<branch>.state.yaml` をすべて読み込む。
- ブランチ名は `work/` からの相対パスをスラッシュ区切りにして求める。例えば `work/feature/team/foo.state.yaml` は `feature/team/foo` とする。
- `.git` を持つ worktree の内部には入らない。シンボリックリンクもたどらない。
- `work/` がない場合は空の結果を返す。破損した状態ファイルを読み飛ばす既存の動作は維持する。
- `tt list` と `tt list --update` は、階層内のブランチの状態を表示する。コード状態のバックグラウンド更新も、階層内のブランチを対象にする。

#### R5: `_runs/` の Git 除外（推奨事項2）

- 本体の `.gitignore` と、`catalog/originals/axsh/go-standard-project/base/` を配布する `catalog/originals/axsh/go-standard-project/scaffold.yaml` の両方で、任意の深さの `prompts/phases/<phase>/branches/<branch>/_runs/` を除外する。
- `ideas/`、`plans/`、`investigations/` の文書は引き続き Git で管理できる。

#### R6: バックログ項目のブランチ名（推奨事項3）

- バックログ項目の追加、および論理キーによる取得、更新、解決で、`branch` にスラッシュを許可する。
- 各要素に使える文字は、従来どおり英数字、`.`、`_`、`-` とする。スラッシュを含む場合は、空の要素、`.`、`..` を拒否する。
- `phase` の検証は分離し、従来どおりスラッシュを拒否する。
- 旧 Markdown の取り込みは、`prompts/phases/<phase>/branches/<branch>/backlogs/<NNN>-<Slug>.md` を任意の深さで認識する。ファイルを直接指定した場合と、ディレクトリを指定した場合の両方に対応する。
- 取り込み時の境界は、末尾の `/backlogs/<NNN>-<Slug>.md` とする。ブランチ名に `backlogs` が含まれていても、最後の該当ディレクトリを境界にする。
- 論理キーの表示形式 `<phase>/<branch>/<local_id>` は維持する。

#### R7: バックログ作業ストアの階層化と移行（推奨事項4）

- スラッシュを含むブランチの作業ストアは、`shared/kdb/backlog/data/<branch>/backlog.sqlite` に保存する。例えば `shared/kdb/backlog/data/feature/team/foo/backlog.sqlite` とする。
- スラッシュを含まないブランチは、既存の `data/<branch-id>/` を維持する。
- `tt kdb backlog` と `tt kdb-track` は同じ保存先を使う。
- 旧ファイルの警告は、作業ストアの深さにかかわらず、実際の `data/` 直下にある `items.json` と `backlog.sqlite` を調べる。
- 初回アクセス時に、旧形式の作業ストアがあれば、共有 corpus から新規作成する前に新しい保存先へ自動移行する。`pack` していない変更も含めて引き継ぐ。
- 移行の詳細は「3. 実現方針」に従う。

#### R8: メモリのブランチスキルの階層化と移行（推奨事項4）

- スラッシュを含むブランチのメモリパッケージは、`prompts/memory/branches/<branch>/BR-<merge-base>/skills/<id>/SKILL.md` に保存する。`<merge-base>` は従来どおり先頭8文字とする。
- スラッシュを含まないブランチは、既存の `prompts/memory/branches/BR-<slug>-<merge-base>/skills/` を維持する。
- `BranchPackageInfo.ID` に新しい相対パスを設定し、記録イベントから配置先を判断できるようにする。
- `ScanBranchSkills` は新旧両方の配置を探索し、4つのエージェントすべてに配布する。再デプロイによって既存の配布済みスキルを誤って削除しない。
- メモリ文書のコンパイルで除外するのは、`prompts/memory/var/` と `prompts/memory/schemas/` とする。ブランチ名に `var` や `schemas` が含まれることだけを理由に、メモリ文書を除外しない。
- 既存のメモリパッケージを階層配置へ移す移行スクリプトを提供する。

R7 と R8 の配置および移行方法の仮の決定は、`backlog:0142f621-3640-45b5-b581-6fb4b1531e01` に記録した。

#### R9: 削除後の空ディレクトリの後片付け（推奨事項5）

- `tt delete` と `tt close` で worktree と状態ファイルを削除した後、空になった中間ディレクトリだけを親へ向かって削除する。
- `work/` 自体は削除しない。空でないディレクトリに達したら停止する。
- 非再帰の `os.Remove` を使い、シンボリックリンクはたどらない。dry-run では削除しない。
- 後片付けに失敗した場合は警告を出し、worktree の削除結果は維持する。

#### R10: 手順書と配布物の統一（推奨事項5）

- 仕様書、実装計画、テスト、調査レポート、再現レポートを作成する手順書に、次の内容を明記する。
  - ブランチ名は、スラッシュを含めてそのままディレクトリに使う。
  - ディレクトリがない場合は、`mkdir -p "prompts/phases/[Phase]/branches/[Branch]/<種類>"` で親を含めて作成する。
  - シェルコマンドに渡すパスは引用符で囲む。
- `vibe-coding-standard.md` のブランチ識別子の定義を、現在の Git ブランチ名そのものに変更する。
- メモリの体系化手順とバックログの説明、CLI ヘルプを、新しい保存先に合わせる。
- 本体と `catalog/originals/axsh/go-standard-project/base/` の両方に存在する対象ファイルを更新し、Cursor、Antigravity、Codex、Claude Code に `tt prompt update --target all` で配布する。
- 既存の worktree、状態ファイル、ドキュメントの保存先はすでに階層パスを使っているため、移動しない。

### 任意要件

- **O1:** リモートブランチの判定を `refs/heads/<branch>` との完全一致にする。worktree 作成とコード状態の確認の両方で、`foo` を指定したときに `team/foo` だけが存在しても、`foo` が存在すると判定しないようにする。
- **O2:** 過去の一回限りの移行スクリプト `scripts/utils/migration/restruct_prompts_folder_to_v20260604.sh` を、階層内のブランチに対応させる。

### 対象外

- scaffold のテンプレート取得 URL における、`#` や `&` などのエンコード。
- リリースノートが旧配置のドキュメントを参照している問題。
- 既存のドキュメント用ブランチディレクトリの名前変更。

## 3. 実現方針 (Implementation Approach)

### 保存先

| データ | スラッシュなし（例: `feature-foo`） | スラッシュあり（例: `feature/team/foo`） |
| --- | --- | --- |
| worktree | `work/feature-foo/` | `work/feature/team/foo/` |
| 状態ファイル | `work/feature-foo.state.yaml` | `work/feature/team/foo.state.yaml` |
| ドキュメント | `prompts/phases/<phase>/branches/feature-foo/` | `prompts/phases/<phase>/branches/feature/team/foo/` |
| バックログ | `shared/kdb/backlog/data/<BranchID>/backlog.sqlite` | `shared/kdb/backlog/data/feature/team/foo/backlog.sqlite` |
| メモリ | `prompts/memory/branches/BR-<slug>-<merge-base>/skills/` | `prompts/memory/branches/feature/team/foo/BR-<merge-base>/skills/` |

ディレクトリ作成は、既存の `git worktree add` と `os.MkdirAll` を引き続き使う。`work/.codestatus.lock` の単一階層の `os.Mkdir` は排他制御に必要なため維持する。

### worktree と状態管理

- 共通のブランチパス検証を `pkg/` に置き、`pkg/worktree`、`pkg/action`、Go ライブラリから利用する。バックログ側も同じ安全条件を適用する。
- `Manager.Create` の先頭で、名前、経路、衝突、既存ディレクトリを検証する。検証に失敗した場合は、ファイルシステムと Git の状態を変更しない。
- `ScanStateFiles` と `FindNestedWorktrees` は `filepath.WalkDir` を使う。
- 空ディレクトリの後片付けは共通関数にし、`Delete` の最後で状態ファイルを削除した後に呼ぶ。

### バックログの移行

1. `paths.Paths` に、データルート、旧作業ストアのパス、移行の要否を保持する。パス解決自体ではファイルを移動しない。
2. `openStore` と `openExistingStore` は、DB を開く前に移行処理を実行する。これにより、最初の操作が `pack` でも旧データを引き継ぐ。
3. 移行は `data/` 単位のロックで直列化する。
4. 旧パスだけに DB がある場合、旧 DB の `meta.branch` が対象ブランチと一致することを確認する。一致しない場合はエラーにする。
5. 旧 DB を SQLite のバックアップまたは `VACUUM INTO` で新しい一時ファイルへ複製し、WAL に残っている内容も含める。複製した DB を検証してから、新しい保存先へ確定する。
6. 新しい DB の確定後に旧 DB と付随ファイルを削除し、移行元と移行先を通知する。
7. 移行に失敗した場合は旧 DB を残し、エラーを返す。失敗後に corpus から新しい DB を作って処理を続けない。
8. 新旧の両方に DB がある場合は、どちらかを自動で選ばず、両方のパスを示してエラーにする。
9. 新しい保存先の既存 DB に記録されたブランチ名が、対象ブランチと異なる場合はエラーにする。Windows で大文字小文字だけが異なる名前が同じディレクトリになる場合にも、データを混在させない。
10. 移行先の親ディレクトリに別の `backlog.sqlite` がある場合は、衝突としてエラーにする。
11. `BL_DATA_DIR` または `BL_DB_PATH` で明示された保存先は、従来どおり優先し、自動移行の対象にしない。

### メモリの探索と移行

- `prompts/memory/branches/` の直下にある `BR-*` ディレクトリに `skills/` があれば、旧形式のパッケージとして読む。
- 新しい形式は、`prompts/memory/branches/` から3階層以上下にある `BR-<merge-base>/skills/` として読む。ブランチ名自体に `skills` が含まれていても、この位置で区別できる。
- スキルのディレクトリを読み込んだ後は、その内部を別のブランチパッケージとして探索しない。
- 新しい移行スクリプト `scripts/utils/migration/migrate_memory_branch_packages.sh` を追加する。`--help` に対応し、既定は dry-run、`--apply` で実行する。
- 移行スクリプトは、記録済みイベントの `branch_package` から、旧 ID と元のブランチ名の対応を取得する。イベントに記録がない場合は、`--map <旧ID>=<ブランチ名>` で利用者が対応を指定できる。
- 元のブランチ名が一意に決まり、スラッシュを含む場合だけ移動する。元の名前が不明な場合、複数のブランチ名が同じ旧 ID に対応する場合、移行先がすでに存在する場合は、旧ディレクトリを残して警告する。
- 過去の記録イベントは書き換えない。移行後の体系化では、過去のイベントに旧 ID が残っていても、元のブランチ名から現在の配置先を求めるよう手順書に記載する。
- 移行していない旧パッケージも引き続き配布対象にする。

### 実装順序

```mermaid
flowchart TD
    A[ブランチ名の検証と作成時の保護] --> B[状態ファイルと子 worktree の再帰走査]
    B --> C[削除後の後片付け]
    C --> D[バックログの入力と保存先]
    D --> E[メモリの保存先と探索]
    E --> F[Git 除外設定と手順書]
    F --> G[カタログへの反映とデプロイ]
```

変更範囲が広いため、実装計画は安全性と worktree、バックログ、メモリとドキュメントの3つに分割してよい。

## 4. 検証シナリオ (Verification Scenarios)

1. 一時 Git リポジトリで `tt create feature/team/foo` を実行する。`work/feature/team/foo/` に worktree が作られ、親ディレクトリも同時に作られる。
2. `work/feature/team/foo.state.yaml` を保存し、`tt list` を実行する。`feature/team/foo` の状態が表示される。
3. `tt create feature --dry-run` と `tt create feature` を実行する。どちらもエラーになり、`work/feature/team/foo/` と状態ファイルが残る。
4. `work/feature/team/foo/work/child/nested/` に子 worktree を作る。親の削除確認に `child/nested` が表示され、削除を承認すると子、親の順に削除される。
5. 同じ親を持つ `feature/team/a` と `feature/team/b` を作り、`feature/team/a` だけを削除する。`feature/team/b` と共通の親ディレクトリは残る。続いて `feature/team/b` を削除すると、空になった `work/feature/team/` と `work/feature/` が削除され、`work/` は残る。
6. `prompts/phases/000-foundation/branches/feature/team/foo/_runs/procedures/000-A.md` と、同じブランチの `ideas/000-A.md` を作る。`git check-ignore` は前者だけを除外対象と判定する。
7. バックログに `--branch feature/team/foo` の項目を追加し、同じ論理キーで取得、更新、解決する。`--phase feature/team` は拒否される。
8. `prompts/phases/000-foundation/branches/feature/team/foo/backlogs/000-A.md` を取り込む。項目のブランチは `feature/team/foo` になる。
9. 旧形式のバックログに未 `pack` の項目を用意し、新しい tt で `BL_BRANCH=feature/team/foo` としてアクセスする。新しい階層の DB に同じ項目があり、`pack` で共有 corpus に保存できる。
10. `feature/team/foo` のメモリパッケージにスキルを置き、`tt prompt update --target all` を実行する。4つのエージェントにスキルが配布される。
11. 旧形式のメモリパッケージに対して移行スクリプトを実行する。dry-run では移動せず、`--apply` で階層配置へ移動する。移行後もスキルが配布される。
12. `feature/team/foo` で仕様書と実装計画を作成する。エージェントは元のブランチ名を使い、`mkdir -p` で出力先を作成する。

## 5. テスト項目 (Testing for the Requirements)

実装前に以下のテストを追加し、変更前の状態で失敗することを確認する。

| 要件 | テスト | 確認内容 |
| --- | --- | --- |
| R1、R2 | `pkg/worktree/` の単体テストと、`tests/tt/tt_hierarchical_branch_test.go` の `TestHierarchicalBranchCreateSafety` | 不正な名前、親子の衝突、内容のある `.git` なしディレクトリを拒否する。dry-run でファイルが変わらない。空ディレクトリと既存の有効な worktree は従来どおり扱える |
| R3、R9 | 同ファイルの `TestHierarchicalBranchDelete` | 複数階層の子 worktree を検出し、子から削除する。子の削除に失敗した場合は親を残す。`delete` と `close` の後、空の中間ディレクトリだけが削除される |
| R4 | `pkg/state/` の単体テストと、同ファイルの `TestHierarchicalBranchState` | 1階層と複数階層の状態を読み、worktree 内の同名ファイルを無視する。`tt list` に階層内の状態が表示される |
| R5 | `tests/tt/tt_hierarchical_branch_docs_test.go` の `TestHierarchicalBranchGitignore` | 本体とカタログの除外設定を一時 Git リポジトリに適用し、1階層、2階層、3階層の `_runs/` が除外され、文書が除外されないことを確認する |
| R6 | `tests/tt/tt_hierarchical_branch_backlog_test.go` の `TestHierarchicalBranchBacklogItems` | スラッシュを含む項目の追加、取得、更新、解決。`phase` と不正なブランチ名の拒否。ファイル指定とディレクトリ指定による旧 Markdown の取り込み |
| R7 | 同ファイルの `TestHierarchicalBranchBacklogMigration` | 新しい保存先、未 `pack` データの移行、初回操作が `pack` の場合、新旧の競合、移行失敗、明示的な保存先の指定、旧ファイル警告、`tt kdb-track` との一致 |
| R8 | `features/tt/internal/agent/record/`、`features/tt/internal/prompt/` の単体テストと、`tests/tt/tt_hierarchical_branch_memory_test.go` の `TestHierarchicalBranchMemory` | 新旧のメモリ配置、`skills`、`var`、`schemas` を含むブランチ名、4エージェントへの配布、移行スクリプトの dry-run、適用、曖昧な対応の保護 |
| R10 | `tests/tt/tt_hierarchical_branch_docs_test.go` の `TestHierarchicalBranchDocs` | 本体、カタログ、配布物の手順書に、ブランチ名をそのまま使う指示と `mkdir -p` があること |

### ビルド・全体検証

1. ビルドと単体テスト:
   ```bash
   scripts/process/build.sh
   ```
2. 階層ブランチの新規統合テスト:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestHierarchicalBranch"
   ```
3. 既存の worktree 操作のリグレッション:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestTtCreate|TestTtDelete|TestTtOpen|TestTtClose"
   ```
4. 既存のバックログのリグレッション:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestKdbBacklog|TestKdbRepro|TestKdbTrackSystematizeBacklog|TestKdbPaths"
   ```
5. カタログと調査ワークフローのリグレッション:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestCatalogCodeContentKdbSuite|TestInvestigateWorkflow"
   ```
