# 000-Skill-Scripts-PowerShell

> **Source Specification**: [prompts/phases/000-foundation/branches/feat-adjust-ps1/ideas/000-Skill-Scripts-PowerShell.md](prompts/phases/000-foundation/branches/feat-adjust-ps1/ideas/000-Skill-Scripts-PowerShell.md)

## Goal Description

`project/axsh-go-standard` が配布するスキル利用スクリプト（P0）に契約互換の PowerShell（`.ps1`）版を追加し、既定は従来どおり `.sh`（WSL / Git Bash）のまま維持する。PowerShell 優先は、利用者が明示導入する opt-in Rule（非 `baseline` タグの policy）でのみ有効化する。Linux 上の自動検証は `pwsh` で `.ps1` を実行して行う。

## User Review Required

> **決定済み（2026-12-14）**

1. **opt-in**: タグ選択でよい。`prefer-powershell` を選ばない限り既定は `.sh`（Git Bash / WSL）。
2. **フォールバック**: 同名 `.ps1` が無い場合は `.sh` へフォールバックを許可。
3. **`scripts/process`**: `.ps1` は必要。今後 `*.sh` を更新したら対応する `*.ps1` も更新する運用とする。カタログ側の薄い `build` / `integration_test` と、作業ツリー側の厚い実装は別契約のまま併置する。

### 指摘事項（リスク・運用上の注意）

計画上ブロッカーではないが、実装・運用で意識すること:

1. **`.sh` / `.ps1` の二重保守ドリフト**  
   自動同期ツールはスコープ外のため、更新漏れが起きやすい。最低限、P0 について `--help` / 主要フラグの契約テスト（本計画の `TestPwsh*`）を回帰の防波堤にする。`coding-rules` の注記に「P0 の `.sh` 変更時は同名 `.ps1` も同コミットで更新」を明記する。
2. **カタログと作業ツリーで `process/*` の契約が既に異なる**  
   カタログは薄いテンプレ、本リポジトリは `--categories` / `--backend-only` 等を持つ。片一方だけ直すと「スキャフォールド先」と「tokotachi 本体」で挙動が分岐したままになる。変更時はどちらを直しているかを明示する。
3. **フォールバックの沈黙**  
   Rule 有効時に `.ps1` 欠落 → `.sh` 実行だと、Windows ネイティブでは結局 Git Bash 依存に戻る。Rule 本文に **フォールバック時はエージェントが一言 WARN する**（欠落パスを示す）を必須にする。
4. **タグの「選択し忘れ」とデプロイ残留**  
   `--tags baseline` のみで再デプロイすると `prefer-powershell-scripts` が成果物から外れる想定。逆に `.cursor/rules` に手動残存するとタグ未選択でも優先が続く。有効化・無効化は `tt prompt update` のタグとデプロイ結果の両方で確認する旨を Rule に書く。
5. **`pwsh` 必須の検証環境**  
   Linux CI / 開発機に `pwsh` が無いと本計画の契約テストは Fatal になる（意図どおり）。環境セットアップに `pwsh` を含める必要がある。

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| P0 `.ps1` 追加（契約互換、`_resolve_tool` 含む） | Proposed Changes > Catalog / Workspace scripts |
| 既定は `.sh`、OS 自動分岐しない | Proposed Changes > Policy Rule（opt-in のみ）。既存 procedure 本文は変更しない |
| 明示 Rule で PowerShell 優先 | Proposed Changes > `prefer-powershell-scripts.md` |
| scaffold で `.ps1` 配布 | originals `base/scripts/**/*.ps1` 追加（`scaffold.yaml` の permissions は `.sh` のまま） |
| 後方互換 | 既存 `.sh`・baseline デプロイを変更しない |
| 任意（レガシー prompt / status / get_latest / kotoshiro） | 本計画では実装しない（先送り） |
| Linux 検証は `pwsh` | Verification Plan / `tt_script_powershell_parity_test.go` |

## Proposed Changes

### Tests (tt integration)

#### [NEW] [tests/tt/tt_script_powershell_parity_test.go](file://tests/tt/tt_script_powershell_parity_test.go)

*   **Description**: P0 `.ps1` の存在、opt-in Rule のメタデータ、および **`pwsh -File` による契約検証**（Linux 含む）。
*   **Technical Design**:
    *   `requirePwsh(t)`: `exec.LookPath("pwsh")`。見つからなければ `t.Fatal`（Skip しない。本計画の Linux 検証前提）。
    *   `runPwsh(t, scriptRel string, args ...string) (stdout, stderr string, code int)`:  
        `pwsh -NoProfile -File <abs-script> <args...>` を `projectRoot()` を cwd にして実行。
    *   カタログ originals のベースパス:  
        `catalog/originals/axsh/go-standard-project/base/scripts/`
*   **Logic / テストケース（ボトムアップ順）**:

| # | 関数 | 検証内容 |
|---|---|---|
| C1 | `TestCatalogP0PowerShellScriptsExist` | 下記 P0 相対パスすべての `.ps1` が originals に存在 |
| C2 | `TestPreferPowershellRuleIsOptIn` | policy が存在し、`tags` に `prefer-powershell` を含み `baseline` を含まない。本文に `pwsh -File` と「`.sh` 記載でも `.ps1` 優先」がある |
| C3 | `TestDefaultProceduresKeepShPaths` | `procedures/create-specification.md` 等が `show_current_status.sh` を参照し、OS 自動分岐文言（例: 「Windows では `.ps1`」）を含まない |
| P1 | `TestPwshResolveToolSkipWithoutTt` | 一時 dir で `TT_TOOL` 未設定・PATH から tt を外した状態で `_resolve_tool.ps1` 相当をラップ呼び出し、または `record.ps1` が `[SKIP]` で exit 0（Bash と同じ graceful skip） |
| P2 | `TestPwshShowCurrentStatusJSON` | リポジトリルートで `show_current_status.ps1` を実行。exit 0、stdout が JSON で `phase` / `branch` / `next_idea_id` / `next_plan_id` を持つ |
| P3 | `TestPwshAgentRecordUnknownArg` | `record.ps1 --not-a-real-flag` → 非 0、stderr に `Unknown argument` |
| P4 | `TestPwshAgentRecordDryRunHelpPath` | `TT_TOOL` を一時スタブ（引数を echo して exit 0）に向け、`record.ps1 --dry-run --print-payload --summary x --note y` が stub に同フラグを渡す |
| P5 | `TestPwshIntakeRequiresSubcommand` | 引数なし → 非 0、Usage を含む |
| P6 | `TestPwshPromptCompileUnknownArg` | `compile.ps1 --nope` → 非 0 |
| P7 | `TestPwshCatalogBuildHelp` | originals の `process/build.ps1 --help` → exit 0、Usage を含む |
| P8 | `TestPwshCatalogIntegrationHelp` | originals の `process/integration_test.ps1 --help` → exit 0 |
| P9 | `TestPwshWorkspaceBuildHelp` | 作業ツリー `scripts/process/build.ps1 --help` → exit 0、`--backend-only` を Usage に含む |
| P10 | `TestPwshWorkspaceIntegrationHelp` | 作業ツリー `scripts/process/integration_test.ps1 --help` → exit 0、`--categories` を Usage に含む |

P0 存在チェック対象（C1）:

```
utils/show_current_status.ps1
process/build.ps1
process/integration_test.ps1
code/_resolve_tool.ps1
code/agent/record.ps1
code/agent/intake.ps1
code/agent/knowledge.ps1
code/prompt/compile.ps1
code/prompt/deploy.ps1
code/prompt/update.ps1
```

*   **セルフレビュー（testing-rules §8.4）**:
    1. 網羅性: 存在・Rule opt-in・既定 `.sh` 維持・末端 `_resolve_tool`・status JSON・agent/prompt 契約・catalog/workspace process help まで積み上げている。
    2. 証拠: exit code と stdout/stderr 文字列の両方を見る。
    3. 迂回排除: 実行は必ず `pwsh -File`（Bash 経由にしない）。
    4. 依存: C1→P*、P1→P4。

### Catalog scripts (go-standard-project originals)

共通規約（全 `.ps1`）:

*   先頭: `$ErrorActionPreference = 'Stop'`
*   引数: Bash と同じフラグ名（`--help` 等）。PowerShell では `param()` より **`$args` 手動パース** で Bash の `while` と揃える。
*   終了: `exit $code`
*   パス: `$PSScriptRoot` 基準。プロジェクトルートはスクリプト位置から Bash と同じ段数で解決。

#### [NEW] [catalog/originals/axsh/go-standard-project/base/scripts/code/_resolve_tool.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/code/_resolve_tool.ps1)

*   **Description**: Bash `_resolve_tool.sh` の契約互換。
*   **Logic**:
    1. `$env:TT_TOOL` が非空ならそれを返す。
    2. `Get-Command tt -ErrorAction SilentlyContinue` があれば `tt`。
    3. プロジェクトルート `bin/tt` / `bin/tt.exe` が存在すればその絶対パス。
    4. 見つからなければ stderr に Bash と同じ 2 行の `[SKIP]` メッセージを出し `exit 0`。
    5. ドットソース利用時は `$script:TOOL`（または呼び出し側が関数 `Resolve-TtTool` を使う）を設定する。  
       **採用**: 関数 `Resolve-TtTool` を定義し、各ラッパが `. $PSScriptRoot/../_resolve_tool.ps1; $TOOL = Resolve-TtTool` する。見つからない場合は関数内で `exit 0`（Bash の source 時 exit と同じ）。

#### [NEW] agent / prompt ラッパ `.ps1`（catalog）

対象:

*   [catalog/.../scripts/code/agent/record.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/code/agent/record.ps1)
*   [catalog/.../scripts/code/agent/intake.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/code/agent/intake.ps1)
*   [catalog/.../scripts/code/agent/knowledge.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/code/agent/knowledge.ps1)
*   [catalog/.../scripts/code/prompt/compile.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/code/prompt/compile.ps1)
*   [catalog/.../scripts/code/prompt/deploy.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/code/prompt/deploy.ps1)
*   [catalog/.../scripts/code/prompt/update.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/code/prompt/update.ps1)

*   **Logic**: 対応 `.sh` の `case` 分岐をそのまま移植。未知引数は stderr に `[ERROR] Unknown argument: ...`（intake の list は `Unknown argument for list:` 等、Bash 文言を維持）し `exit 1`。成功時は `& $TOOL agent|prompt ...` で exec 相当（終了コードを伝播）。

#### [NEW] [catalog/.../scripts/utils/show_current_status.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/utils/show_current_status.ps1)

*   **Logic**（Bash と同順）:
    1. `prompts/phases` 直下の `[0-9][0-9][0-9]-*` ディレクトリを名前順で最大のものを phase とする。無ければ stderr `Error: No phase directory found in prompts/phases` で exit 1。
    2. `git rev-parse --abbrev-ref HEAD` で branch。空なら `main`。
    3. `get_next_id`: 対象 dir が無ければ `000`。あれば `NNN-*.md` の最大 NNN+1 を `%03d`。基数は 10 進（`008` 問題回避）。
    4. `next_idea_id` / `next_plan_id` に加え、branch 配下の各サブディレクトリについて `next_<dirname>_id` を動的出力。
    5. stdout のみ JSON（Bash の整形に合わせる）。

#### [NEW] [catalog/.../scripts/process/build.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/process/build.ps1)

*   **Logic**: カタログ `build.sh` と同一契約。
    *   フラグ: `--help` / `-h` のみ（未知は fail + help + exit 1）。
    *   `features/*/` で `go.mod` があるものだけ unit test（`go list` から `/tests/` 除外）→ `go build -o bin/<name>`。
    *   feature が無ければ warn して成功扱い。
    *   失敗があれば exit 1。

#### [NEW] [catalog/.../scripts/process/integration_test.ps1](file://catalog/originals/axsh/go-standard-project/base/scripts/process/integration_test.ps1)

*   **Logic**: カタログ `integration_test.sh` と同一契約。
    *   フラグ: `--specify <Filter>`、`--help` / `-h`。
    *   `tests/` または `tests/go.mod` が無ければ warn して exit 0。
    *   あれば `tests` で `go test -v -count=1`（`--specify` 時は `-run`）。

### Workspace scripts（本リポジトリ）

カタログと内容が異なるため、**作業ツリーの現行 `.sh` を正**として `.ps1` を追加する（検証 P9/P10 および本ブランチでの Rule 利用）。

#### [NEW] 作業ツリー側の同名 `.ps1`

*   [scripts/code/_resolve_tool.ps1](file://scripts/code/_resolve_tool.ps1) — catalog 版と同等で可（同一ロジック）
*   [scripts/code/agent/{record,intake,knowledge}.ps1](file://scripts/code/agent/)
*   [scripts/code/prompt/{compile,deploy,update}.ps1](file://scripts/code/prompt/)
*   [scripts/utils/show_current_status.ps1](file://scripts/utils/show_current_status.ps1)
*   [scripts/process/build.ps1](file://scripts/process/build.ps1) — **workspace `build.sh` 契約**: `--backend-only`、`--help`。ルート `go.mod` ビルド＋ features 等、現行 `.sh` の分岐を移植。
*   [scripts/process/integration_test.ps1](file://scripts/process/integration_test.ps1) — **workspace 契約**: `--categories`、`--specify`、`--resume`、`--help`。現行 `.sh` のカテゴリ発見・`.opt-in-only`・Go/Python 実行を移植。

> 実装時は対応 `.sh` を並読し、フラグ・exit・メッセージを逐語で合わせる。要約移植は禁止。

### Opt-in Rule (policy)

#### [NEW] [catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/policies/prefer-powershell-scripts.md](file://catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/policies/prefer-powershell-scripts.md)

*   **Description**: PowerShell 優先の opt-in Rule 雛形。既定デプロイ（`baseline` のみ）には含まれない。
*   **Frontmatter**（具体値）:

```yaml
---
activation:
  mode: always
apiVersion: agent.meta/v1
id: prefer-powershell-scripts
uid: 6138db19-37f6-48b6-a75e-9869fb5c228e
kind: policy
scope: project
title: Prefer PowerShell Scripts
applies_when: When the user has explicitly enabled PowerShell-first script execution
tags:
  - prefer-powershell
---
```

*   **本文に必ず含める規則**:
    1. スキル・ポリシー・計画に `scripts/**/*.sh` の実行が書かれていても、同じ相対パスで拡張子のみ `.ps1` のファイルがあれば **そちらを優先**する。
    2. 起動コマンド: `pwsh -File <ps1-relative-path> [元の引数...]`（`-NoProfile` 推奨）。
    3. 同名 `.ps1` が無い場合は **`.sh` にフォールバック**する。そのときエージェントは欠落した `.ps1` パスを示して **WARN** する（沈黙フォールバック禁止）。
    4. OS 自動判定で切替えない。本 Rule が有効なときだけ優先する。
    5. 有効化は利用者の明示（例: `tt prompt update --tags baseline,prefer-powershell`）。無効化は `prefer-powershell` を外して再デプロイし、成果物から本 Rule が消えたことを確認する。スキャフォールド既定では自動適用しない。
    6. P0 の `*.sh` を変更するコミットでは、同名 `*.ps1` も同じ契約に更新する。

#### [NEW] [prompts/manifest/code_content/policies/prefer-powershell-scripts.md](file://prompts/manifest/code_content/policies/prefer-powershell-scripts.md)

*   **Description**: 上記カタログと同一内容を作業ツリーへ配置（本リポジトリの prompt 源）。

#### [MODIFY] [catalog/.../policies/coding-rules.md](file://catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/policies/coding-rules.md) および [prompts/manifest/.../coding-rules.md](file://prompts/manifest/code_content/policies/coding-rules.md)

*   **Description**: 既定の `.sh` 例は維持したまま、短い注記のみ追加。
*   **Logic**: 「定型処理のスクリプト化」節に次を追記:
    *   スキル向け P0 スクリプトは Bash（`.sh`）が既定。PowerShell（`.ps1`）版が併置される場合がある。
    *   PowerShell を優先したい場合のみ、opt-in policy `prefer-powershell-scripts` を明示有効化する。
    *   OS を見て自動切替してはならない。
    *   P0 の `*.sh` を更新したら、同名 `*.ps1` も同じコミットで契約を揃えて更新する（`scripts/process` 含む）。

### scaffold.yaml

#### [MODIFY 不要（確認のみ）] [catalog/originals/axsh/go-standard-project/scaffold.yaml](file://catalog/originals/axsh/go-standard-project/scaffold.yaml)

*   `file_permissions` の `scripts/**/*.sh` はそのまま。`.ps1` 用の executable 付与は追加しない。

## Step-by-Step Implementation Guide

1. **[x] レッド: 統合テスト骨組み**:
    *   `tests/tt/tt_script_powershell_parity_test.go` を追加し、C1〜C3・P1〜P10 を書く（実装前なので失敗する状態）。
    *   `requirePwsh` / `runPwsh` ヘルパーを同ファイル（または `helpers_test.go`）に置く。
2. **[x] レッド確認**（実装と同一作業単位でグリーンまで完了）:
    *   欠落 `.ps1` / Rule を原因とする失敗を確認したうえで実装へ進んだ。
3. **[x] `_resolve_tool.ps1`（catalog + workspace）**
4. **[x] `show_current_status.ps1`（catalog + workspace）**
5. **[x] agent / prompt ラッパ `.ps1`（catalog + workspace）**
6. **[x] catalog `process/build.ps1` / `integration_test.ps1`**
7. **[x] workspace `process/build.ps1` / `integration_test.ps1`**
8. **[x] opt-in policy `prefer-powershell-scripts.md`**
9. **[x] `coding-rules.md`（catalog + prompts）注記**
10. **[x] 最終 Verification Plan + 総合判定**

## Verification Plan

### Automated Verification

1. **Build & Unit Tests**:
    ```bash
    ./scripts/process/build.sh
    ```

2. **Integration Tests（PowerShell 契約・catalog）**:
    ```bash
    ./scripts/process/integration_test.sh --categories "tt" --specify "TestCatalogP0PowerShell|TestPreferPowershell|TestDefaultProceduresKeepSh|TestPwsh"
    ```
    *   **Log Verification**: すべての `TestPwsh*` が `pwsh` 経由で実行されていること。`SKIP`（pwsh 未検出）が出たら失敗扱い（本計画では Skip 禁止）。stdout に JSON / Usage / Unknown argument の期待文字列があること。

3. **関連回帰（catalog / scaffold / prompt）**:
    ```bash
    ./scripts/process/integration_test.sh --categories "tt" --specify "CatalogCodeContentKdbSuite|Scaffold|Prompt"
    ```

4. **E2E Tests**:
    *   不要。理由: GUI / agentservice の画面変更がなく、検証対象はカタログファイルと `pwsh` 起動のスクリプト契約である。上記統合テストが E2E 相当の自動検証を担う。

5. **総合判定（testing-rules §9）**:
    *   全テスト成功後、スキップ・WARN・フォールバック偽成功・pwsh 実使用の有無を確認し、判定結果を記録する。

### テスト項目設計セルフレビュー（§8.3 / §8.4）

| # | 観点 | 本計画での扱い |
|---|---|---|
| 1 | 正常系 | status JSON、help、stub 経由 record |
| 2 | 異常系 | 未知引数、subcommand 欠落 |
| 3 | 外部連携 | `pwsh` / `git` / ファイルシステム実実行 |
| 4 | データ一貫性 | catalog と workspace の双方に P0 が存在 |
| 5 | 状態遷移 | 該当薄（スクリプトはステートレス）。Rule のタグ非 baseline を状態として検証 |
| 6 | 設定反映 | `TT_TOOL` stub、opt-in tags |
| 7 | 副作用 | 一時 stub / 作業ディレクトリをテスト後に残さない |

**判定**: この項目群がすべて成功すれば、「P0 `.ps1` が配布され、Linux 上で `pwsh` により契約検証でき、既定は `.sh` のまま、PowerShell 優先は opt-in Rule のみ」と言い切れる。

## Documentation

#### [MODIFY] 仕様書との差分反映は任意

*   本計画の User Review で決まったフォールバック／タグ方式が仕様と異なる場合のみ、[ideas/000-Skill-Scripts-PowerShell.md](file://prompts/phases/000-foundation/branches/feat-adjust-ps1/ideas/000-Skill-Scripts-PowerShell.md) を追記更新する。

`prompts/specifications` 配下に該当ドキュメントは無し（更新対象なし）。

## 総合判定結果

**判定**: ✅ 動作確認完了

#### テスト結果サマリ
- 対象: `build.sh`、PowerShell 契約テスト 12、回帰（Catalog/Scaffold/Prompt）
- 成功: すべて成功
- 失敗: 0
- 事実上スキップ: 0（`pwsh` 未検出 Skip は無し）

#### チェック項目の結果
| # | チェック項目 | 結果 | 備考 |
|---|------------|------|------|
| 1 | スキップされたテスト | ✅ | `requirePwsh` は Fatal。Skip なし |
| 2 | 部分的なエラー | ✅ | ログに ERROR/panic なし |
| 3 | 迂回処理による偽成功 | ✅ | すべて `pwsh -File` 直接実行 |
| 4 | アダプタ・コンフィグの誤適用 | ✅ | catalog / workspace の別契約を別テストで確認 |
| 5 | テスト間の依存・順序問題 | ✅ | フィルタ単独実行で成功 |
| 6 | カバレッジの妥当性 | ✅ | C1–C3 / P1–P10 を実装 |
| 7 | 外部システムの状態 | ✅ | ローカル `pwsh` 7.x / git 利用 |

#### 判定理由
P0 `.ps1` の存在、opt-in Rule（非 baseline）、既定 procedure の `.sh` 維持、および Linux 上の `pwsh` 契約検証がすべて通った。ビルド中に露呈した `shouldSkipMemoryPath` の Windows 区切り未正規化は同ブランチで修正し、単体テストで確認済み。
