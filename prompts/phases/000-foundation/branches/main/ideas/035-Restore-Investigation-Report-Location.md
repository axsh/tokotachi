---
apiVersion: agent.meta/v1
id: Restore-Investigation-Report-Location
kind: idea
title: 調査レポートの保存先をブランチ配下の investigations に戻す
status: draft
---

# 調査レポートの保存先をブランチ配下の investigations に戻す

## 1. 背景 (Background)

配布用カタログの調査ワークフロー `/investigate` は、2026年9月27日のコミット `5cd61c8` 以降、最終レポートを `prompts/phases/[Phase]/branches/[Branch]/investigations/` に保存するよう定めていた。

2026年11月22日のコミット `419cd5a` で、カタログの `investigate.md` が Tokotachi 本体の同名ファイルと同じ内容に置き換わった。本体側は以前から保存先を定めておらず、レポートを「Artifact として」まとめるとだけ書いていた。この置き換えにより、保存先の決定、連番の付け方、調査レポートのコミット許可が削除された。

現在の調査ワークフローで書き込み先として明記されているのは、中間ファイル用の `tmp/` だけである。そのため、スラッシュを含むブランチ名の調査では、最終レポートが `tmp/` に保存された。`tmp/` は Git の管理対象外であり、後続の `/verify-and-specify-next` が参照する `investigations/` には残らない。

また、Tokotachi 本体の `scripts/utils/show_current_status.sh` は `next_idea_id` と `next_plan_id` だけを出力する。カタログ側の同名スクリプトは、ブランチ配下に `investigations/` が存在する場合に `next_investigations_id` を出力する。

## 2. 要件 (Requirements)

### 必須要件

1. **R1: 保存先の復元**
   - `/investigate` の最終レポートを、`prompts/phases/[Phase]/branches/[Branch]/investigations/[NextID]-[名前].md` に保存する。
   - `[Phase]` と `[Branch]` は `scripts/utils/show_current_status.sh` から取得する。
   - ブランチ名にスラッシュが含まれる場合も、現在のブランチ名をそのままパスに使う。ディレクトリは `mkdir -p` で親を含めて作成する。
   - `[NextID]` は3桁のゼロ埋め連番とする。最初のレポートは `000` とし、以降は既存の最大番号に1を加える。
   - `[名前]` は調査内容を表す簡潔な英語名とする。
2. **R2: 保存手順の復元**
   - 調査開始時にステータスを取得し、調査の実施前に出力先を決める。
   - `tmp/` は下書きや抽出ログなどの中間ファイルに限定し、最終レポートを `tmp/` だけに保存して終えないよう明記する。
   - 追加調査では、同じレポートを更新するか、新しい連番で続報を作成する。
3. **R3: 採番の対応**
   - Tokotachi 本体とカタログの両方の `scripts/utils/show_current_status.sh` が `next_investigations_id` を出力できるようにする。
   - 既存の `phase`、`branch`、`next_idea_id`、`next_plan_id` の値と形式を維持する。
4. **R4: 制約とコミットの復元**
   - 調査レポートの作成・更新を、読み取り専用の調査における例外として許可する。
   - 以前の手順と同様に、作成・更新した調査レポートだけをローカルでコミットする。`git push` はユーザーが明示した場合に限る。
   - ソースコードの変更、仕様書・実装計画書の作成、ビルド、テストは引き続き禁止する。
5. **R5: リンク形式**
   - レポート内とチャットでのファイル参照は、ワークスペースルートからの相対パスの Markdown リンクとする。現在の調査ワークフローにある `file://` 形式の指定を削除する。
6. **R6: 配布と整合性**
   - Tokotachi 本体の `prompts/manifest/` と、配布用カタログ `catalog/originals/axsh/go-standard-project/base/` の両方を更新し、内容を一致させる。
   - Cursor、Antigravity、Codex、Claude Code にデプロイする。
   - 共通のプロジェクト指示書にある調査フローの説明も、復元後の保存先に合わせる。
   - 現在の `uid` と `tags` を維持する。カタログは製品固有の記述を含めない。
7. **R7: 再発防止**
   - 本体、カタログ、各エージェントへの配布物について、調査レポートの保存先が失われていないことを自動テストで検証する。

### 任意要件・対象外

- **O1（任意）:** 今回 `tmp/` に保存したブランチ名の調査レポートを `investigations/` に移す。移す場合はユーザーの指示を受けてから行う。
- スラッシュを含むブランチ名への tt 本体の対応は、本仕様の対象外とする。
- 既存の調査レポートや、過去に `tmp/` に保存されたその他のレポートは自動では移動しない。

## 3. 実現方針 (Implementation Approach)

### 復元元

コミット `419cd5a` の親にあるカタログ版を復元元とする。

```bash
git show 419cd5a^:catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/procedures/investigate.md
```

復元元のファイル全体をそのまま戻すと、現在の `uid` と `tags` が失われる。また、復元元には Java/Maven 向けの記述が含まれる。そのため、現在のファイルを基に、復元元から保存先とコミットに関する手順を取り込む。調査に使うツールの例は、現在の Go 向けの記述（`go doc`、`go vet`、`go list`）を維持する。

### 変更対象

| 対象 | 変更内容 |
| --- | --- |
| `prompts/manifest/code_content/procedures/investigate.md` | 保存先、採番、コミット、報告、フォローアップの手順を復元する。 |
| `prompts/manifest/code_content/policies/project-instructions.md` | 調査ワークフローの説明とフロー図に、`investigations/` へ保存して報告することを記載する。 |
| `scripts/utils/show_current_status.sh` | `next_investigations_id` を常に出力する。`investigations/` がない場合や空の場合は `000` を出力する。 |
| `catalog/originals/axsh/go-standard-project/base/` | 本体の2つのプロンプトをコピーする。状態取得スクリプトは既存の動的な出力を維持しつつ、`next_investigations_id` を常に出力するよう調整する。 |
| `.cursor/`、`.agent/`、`.codex/`、`.claude/` | `tt prompt update --target all` で再生成する。直接編集しない。 |

### ワークフローの流れ

```mermaid
flowchart TD
    A[ステータス取得] --> B[investigations/ と連番を決定]
    B --> C[読み取り専用で調査]
    C --> D[investigations/ に最終レポートを保存]
    D --> E[レポートのみをローカルコミット]
    E --> F[相対リンクでユーザーに報告]
```

### 採番スクリプト

本体のスクリプトには、`ideas/` と `plans/` と同様に `investigations/` 用の固定フィールドを追加する。これにより、ディレクトリ作成前でも `000` を取得できる。

カタログのスクリプトは、ブランチ配下の各サブディレクトリに対して動的に `next_<dirname>_id` を出力する。`investigations/` を固定フィールドとして常に出力し、動的な出力では重複させない。`_runs/` 配下を含むその他の動的フィールドは維持する。

### デプロイ時の注意

作業ツリーには、本変更とは別の未コミットのプロンプト変更がある。デプロイ前に `--dry-run` で差分を確認し、既存の変更を保持する。コミットには本仕様に関係する変更だけを含める。

## 4. 検証シナリオ (Verification Scenarios)

1. エージェントが `/investigate` を開始し、`scripts/utils/show_current_status.sh` を実行する。`phase`、`branch`、`next_investigations_id` を取得する。
2. `investigations/` が存在しない場合、エージェントは `mkdir -p` で作成する。最初のレポート名は `000-[名前].md` になる。
3. `investigations/` に `000-A.md` と `001-B.md` がある場合、次のレポート名は `002-[名前].md` になる。
4. エージェントは調査中の下書きを `tmp/` に置き、最終レポートを決定した `investigations/` に保存する。
5. エージェントは調査レポートだけをコミットし、ワークスペース相対の Markdown リンクでユーザーに報告する。
6. ユーザーが追加調査を依頼した場合、エージェントは同じレポートを更新するか、新しい連番で続報を保存する。
7. ユーザーが `/verify-and-specify-next` を実行し、保存された調査レポートを入力として指定する。
8. カタログから新しいプロジェクトを作成した場合も、同じ保存先と採番が使われる。

## 5. テスト項目 (Testing for the Requirements)

実装前に以下のテストを追加し、変更前の状態で失敗することを確認する。

| 要件 | テスト | 確認内容 |
| --- | --- | --- |
| R1、R2、R4、R5、R6 | `tests/tt/tt_investigate_workflow_test.go` の `TestInvestigateWorkflowReportLocation` | 本体とカタログの `investigate.md` に、保存パス、`next_investigations_id`、レポート作成の許可、レポートのみのコミット、相対リンクの指示があること。両ファイルが一致し、`uid` と `baseline` タグが維持されていること。`file://` 形式を指示する記述がないこと。 |
| R3 | 同ファイルの `TestInvestigateWorkflowStatusNumbering` | 一時 Git リポジトリで本体とカタログの状態取得スクリプトを実行する。`investigations/` がない場合、空の場合、`000` と `008` がある場合、スラッシュを含むブランチの場合を検証する。既存の `next_idea_id`、`next_plan_id` と、カタログの動的フィールドが変わらず、JSON のキーが重複しないこと。 |
| R6、R7 | 同ファイルの `TestInvestigateWorkflowDeployed` | `.cursor/skills/investigate/SKILL.md`、`.agent/workflows/investigate.md`、`.codex/skills/investigate/SKILL.md`、`.claude/skills/investigate/SKILL.md` に復元後の保存先があること。 |
| R6 | 同ファイルの `TestInvestigateWorkflowProjectInstructions` | 本体とカタログの `project-instructions.md` の調査フローに、`investigations/` への保存が記載されていること。 |
| R6 | `tests/tt/tt_catalog_code_content_kdb_suite_test.go` の既存テスト | カタログが製品固有の記述を含まないこと。 |

### ビルド・全体検証

1. ビルドと単体テスト:
   ```bash
   scripts/process/build.sh
   ```
2. 調査ワークフローの統合テスト:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestInvestigateWorkflow"
   ```
3. カタログ配布の既存統合テスト:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestCatalogCodeContentKdbSuite"
   ```
