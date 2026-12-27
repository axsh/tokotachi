# 036-Restore-Investigation-Report-Location

> **Source Specification**: `prompts/phases/000-foundation/branches/main/ideas/035-Restore-Investigation-Report-Location.md`

## Goal Description

`/investigate` の最終レポートを、現在のフェーズとブランチの `investigations/` に保存し、そのレポートだけをローカルコミットする手順に戻す。Tokotachi 本体と配布用カタログの `show_current_status.sh` が、常に `next_investigations_id` を出力するようにする。変更を4つのエージェントに配布し、自動テストで保存先の消失を防ぐ。最後にコンテンツリリースを行う。

## User Review Required

None.

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| R1: `prompts/phases/[Phase]/branches/[Branch]/investigations/[NextID]-[名前].md` への保存、スラッシュを含むブランチ名、`mkdir -p`、3桁の連番、英語名 | `investigate.md` §1、両 `show_current_status.sh` |
| R2: 調査前の出力先決定、`tmp/` の限定、追加調査 | `investigate.md` §1、§2、§3、§5 |
| R3: 本体とカタログの `show_current_status.sh` が `next_investigations_id` を出力し、既存フィールドを維持 | 両 `show_current_status.sh`、`TestInvestigateWorkflowStatusNumbering` |
| R4: レポート作成・更新の許可、レポートのみのローカルコミット、既存の禁止事項 | `investigate.md` 制約事項、§5 |
| R5: ワークスペース相対の Markdown リンク | `investigate.md` §3、§5 |
| R6: 本体とカタログの一致、4エージェントへのデプロイ、共通指示書、`uid` と `tags` | カタログへのコピー、`project-instructions.md`、デプロイ |
| R7: 自動テストによる再発防止 | `tests/tt/tt_investigate_workflow_test.go` |
| O1: `tmp/` の既存レポートの移動 | 任意要件のため実施しない。ユーザーの指示があった場合に移動する |
| 対象外: tt 本体のスラッシュ対応、既存レポートの自動移動 | 変更しない |

## Proposed Changes

### テスト

#### [NEW] `tests/tt/tt_investigate_workflow_test.go`

* **Description**: `package integration_test` に、仕様の4つのテスト関数を追加する。既存の `projectRoot()`、`mustReadNorm()`、`resolveBash()` を利用する。Windows では WSL の bash を避けるため、`C:\Program Files\Git\bin\bash.exe` が存在すればそれを優先する。
* **Technical Design**:
  ```go
  type investigateStatusCase struct {
      name          string
      branch        string
      investigations *bool // nil: missing, otherwise create the directory
      files         map[string][]string
      want          map[string]string
  }
  ```
* **Logic**: Verification Plan の各テストケースを実装する。

### 採番スクリプト

#### [MODIFY] `scripts/utils/show_current_status.sh`

* **Description**: ユーザーの追加指示に従い、本体の `show_current_status.sh` も修正する。
* **Logic**: `NEXT_PLAN_ID` の直後に次を追加する。

  ```bash
  # 5. Get Next Investigation ID
  INVESTIGATIONS_DIR="prompts/phases/${PHASE_NAME}/branches/${BRANCH_NAME}/investigations"
  NEXT_INVESTIGATIONS_ID=$(get_next_id "$INVESTIGATIONS_DIR")
  ```

  JSON の末尾を次のように変更する。

  ```bash
    "next_plan_id": "${NEXT_PLAN_ID}",
    "next_investigations_id": "${NEXT_INVESTIGATIONS_ID}"
  ```

  既存の `get_next_id` を使う。ディレクトリがない、または `[0-9][0-9][0-9]-*.md` がない場合は `000`、それ以外は直下の該当ファイルの最大番号を10進数として解釈し、1を加えて `%03d` で出力する。`phase`、`branch`、`next_idea_id`、`next_plan_id` の算出方法は変更しない。

#### [MODIFY] `catalog/originals/axsh/go-standard-project/base/scripts/utils/show_current_status.sh`

* **Description**: 固定フィールドを追加し、既存の動的フィールドを維持する。
* **Logic**: `NEXT_PLAN_ID` の直後に `NEXT_INVESTIGATIONS_ID=$(get_next_id "${BRANCH_DIR}/investigations")` を追加する。動的ループの `name=$(basename "$dir")` の直後に次を追加する。

  ```bash
  # investigations is always emitted as a fixed field.
  [ "$name" = "investigations" ] && continue
  ```

  JSON の末尾は次のとおり。

  ```bash
    "next_plan_id": "${NEXT_PLAN_ID}",
    "next_investigations_id": "${NEXT_INVESTIGATIONS_ID}"${DYNAMIC_FIELDS}
  ```

  `_runs` を含むその他のディレクトリと、既存の `next_ideas_id`、`next_plans_id` は従来どおり動的に出力する。

### プロンプト

#### [MODIFY] `prompts/manifest/code_content/procedures/investigate.md`

* **Description**: 現在のファイルを基に、`419cd5a^` のカタログ版から保存とコミットの手順を復元する。現在の `uid: 9fab8525-37f3-4b6c-8226-58d46040c116`、`tags: [baseline]`、Go ツールの例を維持する。
* **Logic**: 次の内容に更新する。

``markdown
---
apiVersion: agent.meta/v1
id: investigate
uid: 9fab8525-37f3-4b6c-8226-58d46040c116
kind: procedure
title: Investigate
trigger:
    command: investigate
description: Investigate a codebase, bug, or technical question and produce a structured investigation report under investigations/.
tags:
  - baseline

---

# 調査ワークフロー (Investigation)

このワークフローは、コードベースの調査・分析を行い、その結果をレポートとしてまとめます。
**コードの修正や変更は一切行いません。**

調査レポートの正本出力先は、仕様書の `ideas/` と同様に
`prompts/phases/.../branches/.../investigations/` とする

## 目的

- バグの原因特定、設計の理解、依存関係の把握などの調査を体系的に実施する
- 調査結果を構造化されたレポートとしてまとめ、ユーザーに報告する
- コードベースに影響を与えず、読み取り専用で作業する（レポート文書の配置・コミットは例外）

## 制約事項

> [!CAUTION]
> - ソースコードの変更（追加・編集・削除）は**絶対に行わない**こと
> - `git push` などのリモート変更操作は**禁止**（調査レポートのローカル `git commit` は §5 で実施）
> - ビルドスクリプトや生成系コマンドの実行は**禁止**（ただし調査目的の読み取り系コマンドは可）

### 許可される操作

- ファイルの閲覧・検索（grep, find, cat, head, tail 等）
- `git log`, `git blame`, `git diff`, `git show` 等の読み取り系Gitコマンド
- 既存のバイナリやコマンドの実行（現状把握のため。例: `--version`, `--help`, ステータス確認系）
- ログファイルの閲覧・分析
- `go doc`, `go vet`, `go list` 等の読み取り系Goツール
- 中間ファイルの出力（`tmp/` ディレクトリ以下のみ）
- **調査レポート**の作成・更新・保存（`prompts/phases/.../branches/.../investigations/` 以下のみ）と、そのファイルのローカル `git commit`

### 禁止される操作

- ソースコード（`.go`, `.ts`, `.tsx`, `.css`, `.html` 等）の作成・編集・削除
- 設定ファイル（`.json`, `.yaml`, `.toml` 等）の作成・編集・削除
- 仕様書・実装計画書の作成・編集（`prompts/` 配下）
- `go build`, `go install`, `npm run build` 等のビルドコマンド
- テストの実行（`go test`, `scripts/process/build.sh`, `scripts/process/integration_test.sh` 等）

## 1. 調査の開始

1. **ステータスの取得**:
    * `scripts/utils/show_current_status.sh` を実行する。
    * JSON出力から `phase`, `branch`, `next_investigations_id` を取得する。
    * 以下、それぞれを `[Phase]`, `[Branch]`, `[NextID]` とする。

2. **出力先の決定**:
    * 調査を実施する前に、保存先を `prompts/phases/[Phase]/branches/[Branch]/investigations/[NextID]-[名前].md` に決める。
    * `[Branch]` には、現在のブランチ名をそのまま使う。スラッシュを含むブランチ名（例: `feature/team/foo`）も置換せず、深いディレクトリ階層として扱う。
    * 例: `prompts/phases/000-foundation/branches/main/investigations/000-Branch-Slash-Support.md`
    * ディレクトリが存在しない場合は、`mkdir -p "prompts/phases/[Phase]/branches/[Branch]/investigations"` で親ディレクトリを含めて作成する。
    * `[NextID]` は3桁のゼロ埋め連番とする。最初のレポートは `000` とし、以降は既存レポートの最大番号に1を加える（例: `000`, `001`）。
    * `[名前]` は、調査内容を表す簡潔な英語名とする（例: `AgentVm-Launch-Latency`）。

3. **調査対象の確認**:
    * ユーザーの依頼内容を正確に把握する。
    * 調査の目的（バグの原因特定、設計理解、パフォーマンス分析など）を明確にする。
    * 不明点がある場合は、調査前にユーザーに確認する。

4. **調査スコープの決定**:
    * 調査対象のファイル、モジュール、機能を特定する。
    * 必要に応じて、関連する仕様書（`prompts/phases/` 配下）や設計ドキュメントを参照する。

## 2. 調査の実施

以下の手法を適宜組み合わせて調査を進める:

1. **コード解析**:
    * ソースコードの閲覧と理解
    * 関数・構造体の依存関係のトレース
    * grep/ripgrep によるパターン検索
    * `git blame` / `git log` による変更履歴の追跡

2. **ログ・出力の分析**:
    * アプリケーションログの確認
    * エラーメッセージやスタックトレースの分析
    * 設定値の確認

3. **動的な現状把握**（必要に応じて）:
    * 既存のコマンドやバイナリの実行によるバージョン・ステータス確認
    * 環境変数や設定の確認
    * プロセスやサービスの状態確認

4. **ドキュメント・仕様の参照**:
    * 既存の仕様書（`prompts/phases/` 配下）の確認
    * コード内のコメントや GoDoc の確認
    * README や設計ドキュメントの確認

`tmp/` は、作業中の下書きや抽出ログなどの中間ファイルにのみ使用する。**最終レポートは必ず §1 で決めた `investigations/` に保存し、`tmp/` にだけ保存して終えないこと。**

## 3. レポートの作成

調査結果を §1 で決めた `prompts/phases/[Phase]/branches/[Branch]/investigations/[NextID]-[名前].md` にマークダウンで保存する。

### レポートの構成

レポートには以下の項目を含める:

1. **調査概要 (Investigation Summary)**:
    * 調査の目的と背景
    * 調査対象のスコープ

2. **調査手法 (Methodology)**:
    * 実施した調査の手法を簡潔に記載
    * 使用したコマンドや検索パターンなど

3. **調査結果 (Findings)**:
    * 発見した事実を構造化して記載
    * コードスニペット、ログ抜粋、図表などを活用して分かりやすくまとめる
    * ファイルパスへのリンクを含める

4. **分析・考察 (Analysis)**:
    * 調査結果に基づく分析と考察
    * 原因の推定や問題の構造の説明
    * 関連する既知の問題や注意点

5. **推奨事項 (Recommendations)**（該当する場合）:
    * 調査結果を踏まえた対応の提案
    * 優先度の提示
    * **注意**: ここでは方向性や方針の提案のみを行う。実際のコード変更は行わない。

### レポートのフォーマット

- マークダウン形式で記述する
- コードスニペットはコードブロックで記載する
- レポート内のファイル参照には、ワークスペースルートからの相対パスの Markdown リンクを用いる（例: `[path/to/file.md](path/to/file.md)`）。詳細は `{{capability:portable-file-references}}` を参照する
- 必要に応じて Mermaid 図やテーブルを使用する

## 4. レポートの確認

1. 作成したレポートが、概要・手法・結果・分析をカバーしているか確認する。
2. レポートが §1 で決めた `investigations/` に保存されているか確認する。

## 5. コミットと報告

1. **ドキュメントの Git コミット**:
    * 作成・更新した調査レポートのみをローカルでコミットする。
    * 他にステージ済みの変更があっても含まれないよう、コミット対象のパスを指定する。
    ```bash
    git add "prompts/phases/[Phase]/branches/[Branch]/investigations/[ファイル名]"
    git commit -m 'docs: add investigation XXX-Name' -- "prompts/phases/[Phase]/branches/[Branch]/investigations/[ファイル名]"
    ```
    * 修正が複数回あった場合は、最終版をまとめてコミットしても構わない。
    * `git push` はユーザーが明示したときのみ行う。

2. **レポートの提示**:
    * 作成したレポートを、ワークスペースルートからの相対パスの Markdown リンクでユーザーに提示する（例: `[XXX-Name.md](prompts/phases/.../investigations/XXX-Name.md)`）。チャット内の他のファイル参照も同じ形式にする。
    * 重要な発見事項がある場合は、レポートとは別にチャットでもハイライトする。

3. **フォローアップ**:
    * ユーザーからの追加質問に対応する。
    * 必要に応じて追加調査を実施し、同じレポートを更新するか、`scripts/utils/show_current_status.sh` を再実行して新しい `next_investigations_id` で続報レポートを作成する（内容の連続性で判断する）。
    * 更新または新規作成したレポートも、§5 の手順でそのレポートのみをローカルコミットし、相対パスの Markdown リンクで報告する。
    * 調査結果を受けて修正が必要な場合は、ユーザーに別ワークフロー（`/create-specification` → `/create-implementation-plan` → `/execute-implementation-plan`）の利用を提案する。勝手に仕様書・実装計画を作らない。

## 禁止事項（再掲）

- **ソースコードへの一切の変更**
- **仕様書・実装計画書の作成・変更**
- **ビルド・テストの実行**
- 調査の範囲を超えた作業の実施
- 調査レポート以外の `prompts/` 改変
``

#### [MODIFY] `prompts/manifest/code_content/policies/project-instructions.md`

* **Logic**:
  * `3. **AI**: 調査結果をArtifactレポートとしてまとめて報告` を、`3. **AI**: 調査結果を `prompts/phases/[Phase]/branches/[Branch]/investigations/[NextID]-[名前].md` に保存し、そのレポートのみをローカルコミットして、ワークスペース相対の Markdown リンクで報告` に変更する。
  * 調査フローは読み取り専用だが、調査レポートの作成・更新とローカルコミットは例外であることを追記する。
  * フロー図の `[AI: レポート作成] → Artifact として報告` を、`[AI: レポート作成] → prompts/phases/[Phase]/branches/[Branch]/investigations/ に保存し、ローカルコミットして報告` に変更する。

#### [MODIFY] `catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/`

* **Logic**: 本体の `procedures/investigate.md` と `policies/project-instructions.md` を、同じ相対パスへコピーする。現在の2ファイルは本体とカタログで一致している。製品固有の記述は追加しない。

#### [MODIFY] 各エージェントへの配布物

* **Logic**: `tt prompt update --target all` で生成する。対象は `.cursor/skills/investigate/SKILL.md`、`.agent/workflows/investigate.md`、`.codex/skills/investigate/SKILL.md`、`.claude/skills/investigate/SKILL.md` と、各ターゲットの `project-instructions`。直接編集しない。

## Step-by-Step Implementation Guide

1. - [x] **テストの先行作成とレッド確認**:
   * `tests/tt/tt_investigate_workflow_test.go` を作成する。
   * `./scripts/process/build.sh` の後、`./scripts/process/integration_test.sh --categories tt --specify "TestInvestigateWorkflow"` を実行する。
   * 保存先や `next_investigations_id` がまだないために4テストが失敗することを確認する。失敗中のテストはコミットしない。
2. - [x] **採番スクリプトの修正**:
   * 本体とカタログの `scripts/utils/show_current_status.sh` に固定の `next_investigations_id` を追加する。
   * カタログ側の動的ループでは `investigations` を除外する。
3. - [x] **調査ワークフローと共通指示書の修正**:
   * 本体の `investigate.md` を上記の内容に更新し、`project-instructions.md` の説明とフロー図を変更する。
   * 2つのプロンプトをカタログへコピーする。
4. - [x] **デプロイ**:
   * 既存の未コミット変更を保持するため、クリーンな別 worktree でデプロイ内容を生成するか、`--dry-run` で確認してから実行する。
   * デプロイ前に各ターゲットの `.meta/last_update.yaml` と成果物のチェックサムを記録し、`tt prompt update --target all --dry-run` を実行する。
   * `tt prompt update --target all` を実行し、本文の一致を確認する。
   * 無関係な変更をコミットに含めない。別 worktree を使った場合は、関連する生成物だけを本体へ反映する。
5. - [x] **グリーン確認とコミット**:
   * ビルドと統合テストを実行し、成功したらスクリプト、プロンプト、カタログ、配布物、テストを意味のある単位でコミットする。
6. - [x] **Verification Plan の実行**:
   * 以下の検証と総合判定を実施し、結果を本計画書に記録する。
   * 遠方知識を判定・記録し、`git push` する。
7. - [ ] **再現レポートとコンテンツリリース**:
   * ユーザーの指示により、コンテンツリリースまでを実施する。再現レポートと `/scaffold-manifest-update` は実施しない。
   * 最後に `./scripts/dist/content/release.sh` でコンテンツリリースを行う。カタログに無関係な未コミット変更がある場合は、その変更を一時的に退避し、コミット済みの内容だけでリリースしてから元に戻す。

## Verification Plan

### テスト項目

末端の採番スクリプトから、プロンプト、カタログ、配布物の順に確認する。

| 順序 | テスト | 観点と期待結果 |
| :--- | :--- | :--- |
| 1 | `TestInvestigateWorkflowStatusNumbering` | 本体とカタログの実際のスクリプトを、一時 Git リポジトリで実行する。フェーズ `000-foundation` と、より大きい `001-current` を作り、`001-current` が選ばれることを確認する。`ideas/` に `002-Idea.md`、`plans/` に `003-Plan.md` を置く |
| 1a | 同上: ディレクトリなし | `next_investigations_id` が `000`。実行後も `investigations/` が作成されない |
| 1b | 同上: 空ディレクトリ | `000` |
| 1c | 同上: 番号のないファイルのみ | `README.md` と `notes.txt` は無視され `000` |
| 1d | 同上: `000-A.md`、`001-B.md` | `002` |
| 1e | 同上: `000-A.md`、`008-B.md` | 10進数として `009` |
| 1f | 同上: `feature/team/foo` ブランチ | スラッシュを保持したパスのレポートから採番し、`main` のレポートを数えない |
| 1g | 同上: 状態遷移 | 同じリポジトリにレポートを追加すると次の番号が増える |
| 1h | 同上: 全ケース共通 | `phase`、`branch`、`next_idea_id`（`003`）、`next_plan_id`（`004`）が文字列で維持される。JSON トークンを走査してキーの重複がない。カタログでは `_runs`、`ideas`、`plans` の動的フィールドも出力される |
| 1i | 同上: フェーズなし | 終了コードが非ゼロで、エラーが標準エラーに出る |
| 2 | `TestInvestigateWorkflowReportLocation` | 本体とカタログの `investigate.md` を改行正規化して読み、一致を確認する。frontmatter に `uid: 9fab8525-37f3-4b6c-8226-58d46040c116` と `baseline` がある。保存パス、`show_current_status.sh`、`next_investigations_id`、`mkdir -p`、スラッシュ、3桁、英語名、`tmp/` の限定、レポートの作成・更新の許可、レポートのみのコミット、push の制限、既存の禁止事項、相対リンク、追加調査の記述がある。`file://` と `Artifact` がない。保存先の決定が調査の実施より前にある |
| 3 | `TestInvestigateWorkflowProjectInstructions` | 本体とカタログの `project-instructions.md` が一致し、調査ワークフローの説明とフロー図の両方に `investigations/` への保存がある。`Artifact` がない |
| 4 | `TestInvestigateWorkflowDeployed` | `.cursor/skills/investigate/SKILL.md`、`.agent/workflows/investigate.md`、`.codex/skills/investigate/SKILL.md`、`.claude/skills/investigate/SKILL.md` に、保存パス、採番、コミット、相対リンクがある。各ターゲットの `project-instructions` にも保存先がある |
| 5 | `TestCatalogCodeContentKdbSuite` | カタログに製品固有の記述がない |

### テスト項目のセルフレビュー

* **網羅性**: R1 から R7 のすべてを、上記のテストで確認する。採番の境界値、スラッシュを含むブランチ、既存フィールド、重複キーを含む。
* **証拠の十分性**: スクリプトは終了コードだけでなく JSON の全フィールドの値を比較する。プロンプトは保存先だけでなく、コミット範囲と禁止事項も確認する。
* **迂回排除**: 一時リポジトリに実際のスクリプトをコピーして実行する。本体とカタログを別々のサブテストにし、JSON の重複キーはマップへの変換前に検出する。
* **依存関係**: 採番スクリプト、プロンプト原本、配布物の順に記述する。各テストは独立しており、単独でも実行できる。
* **単体テスト**: 今回は Go の実装を変更しない。採番処理はシェルスクリプトと実際の Git、ファイルシステムに依存するため、統合テストで検証する。既存の単体テストは `build.sh` で実行する。

### Automated Verification

1. **Build & Unit Tests**:
   ```bash
   ./scripts/process/build.sh
   ```

2. **Integration Tests**:
   ```bash
   ./scripts/process/integration_test.sh --categories tt --specify "TestInvestigateWorkflow"
   ./scripts/process/integration_test.sh --categories tt --specify "TestCatalogCodeContentKdbSuite"
   ```
   * **Log Verification**: 4つの `TestInvestigateWorkflow*` と `TestCatalogCodeContentKdbSuite` が実行され、成功したことを確認する。0件の実行、`SKIP`、`ERROR`、`panic` がないことを確認する。

3. **E2E Tests (新規/追加)**:
   Web 画面の変更はない。利用者から見える動作は、実際のシェルスクリプトと配布されたワークフローであるため、`tests/tt/` のプロセス実行テストで E2E 相当の確認を行う。

   #### [NEW] `tests/tt/tt_investigate_workflow_test.go`
   * **テストケース**: `TestInvestigateWorkflowStatusNumbering`、`TestInvestigateWorkflowReportLocation`、`TestInvestigateWorkflowProjectInstructions`、`TestInvestigateWorkflowDeployed`
   * **検証ポイント**: 一時 Git リポジトリから正しい採番が返り、本体、カタログ、4エージェントの配布物が同じ保存先を指示する。

### 総合判定

全テスト完了後、`.cursor/rules/testing-rules.mdc` §9 に従い、スキップ、部分的なエラー、迂回処理、設定の誤適用、テスト間の依存、カバレッジ、外部システムの状態を確認し、本計画書に総合判定結果を記録する。

### 総合判定結果

**判定**: ✅ 動作確認完了

実装前のレッド確認では、新規4テストがすべて、保存先または `next_investigations_id` が未実装であるために失敗した。

#### テスト結果サマリ
- 全テスト数: 関連統合テスト 5 件（別 worktree）
- 成功: 5 件
- 失敗: 0 件
- 事実上スキップ: 0 件

`./scripts/process/build.sh` は、本体の作業ツリーと、無関係な未コミット変更を含まない別 worktree の両方で成功した。本体の作業ツリーでは新規4テストが成功した。既存の `TestCatalogCodeContentKdbSuite` は、作業開始前から存在したカタログの `capabilities/knowledge-database.md` の未コミット変更により、本体との不一致で失敗した。この変更を含まない別 worktree では、5テストすべてが成功した。

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | 関連テストにスキップはない。ビルド時のフロントエンド省略は、フロントエンドプロジェクトが存在しないためである |
| 2 | 部分的なエラー | ✅ | 別 worktree の統合テストログに警告やエラーはない。ビルドログの警告は、既存の単体テストが意図的に出すもの、および既存のプロンプトサイズやテンプレートに関するものである |
| 3 | 迂回処理による偽成功 | ✅ | 一時 Git リポジトリで本体とカタログの実際のスクリプトを実行した |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | 4エージェントの配布物と原本の本文が一致している |
| 5 | テスト間の依存・順序問題 | ✅ | 各テストは独立したデータを使う。新規テストのみの実行と、既存テストを含む実行の両方で成功した |
| 6 | カバレッジの妥当性 | ✅ | 採番、原本、カタログ、4エージェントへの配布物を検証した |
| 7 | 外部システムの状態 | ✅ | ローカルの一時 Git リポジトリを使用し、外部サービスは不要である |

#### 判定理由
復元した保存先、採番、コミット手順、配布内容を、本体とカタログの両方で確認できた。採番テストは実際のプロセスを多数起動するため全体で約15秒かかるが、各サブテストは3秒以内に終了した。

#### デプロイ記録
別 worktree で `tt prompt update --target all --dry-run` を実行した後、`tt prompt update --target all` が4ターゲットすべてで成功した。`source_digest` は `f0405c37e55a820f339d63214a46cd31d4562183c5f88bcdb3cb5fa6d231e85e` から `8b00a4d37c9047f72a3e76ba93f6f4b99bdd8b4652eb826074ca526213ed866c` に変わった。関連する8つの配布ファイルだけを本体へ反映した。デプロイメタデータは、作業開始前からの無関係な変更と重なるため、コミットに含めていない。

## Documentation

`prompts/specifications` は存在しない。調査ワークフローを説明する `prompts/manifest/code_content/policies/project-instructions.md` とカタログの同名ファイルを、上記のとおり更新する。
