# スキル実行スクリプトの PowerShell 対応

## 背景

`tt scaffold`（特に `project/axsh-go-standard`）が展開する運用スクリプトは Bash（`.sh`）のみである。  
エージェント向けスキル・ポリシー・プロシージャは、これらのスクリプトを **`.sh` として実行する** 前提で書かれており、既定の実行環境は **WSL または Git Bash** である。

この既定はそのまま維持する。一方で、Windows ネイティブ（PowerShell）だけで回したい利用者もいる。  
その場合に、OS 自動判定で分岐するのではなく、**明示的な指示に基づく Rule** によって PowerShell（`.ps1`）を優先できるようにする。

本変更の主目的は次の二点である。

1. スキルが実際に起動する P0 スクリプトに、契約互換の `.ps1` を用意する
2. 既定の `.sh` 経路は変えず、opt-in の Rule で PowerShell 優先へ切り替え可能にする

feature 向け（`kotoshiro-go-mcp` 等）や、スキルから参照されないユーティリティは後続とする。

## 要件

### 必須要件

1. **スキル利用スクリプトの PowerShell 版を提供する**
   - `catalog/originals/axsh/go-standard-project/base/scripts/` に、下記 P0 対象の `.ps1` を追加する（既存 `.sh` は残す）。
   - `.ps1` は対応する `.sh` と **同じ入出力契約**（CLI フラグ、stdout/stderr の意味、終了コード）を持つ。
   - 共有ロジック（`_resolve_tool`）も `.ps1` 側で提供する。

2. **P0 対象（スキルが実行・指示するスクリプト）**

   | スクリプト | 主な参照元 |
   |---|---|
   | `scripts/utils/show_current_status.(sh\|ps1)` | create-specification / create-implementation-plan / create-backlog-item / create-reproducible-report / test-generator / verify-and-specify-next |
   | `scripts/process/build.(sh\|ps1)` | build-pipeline / planning-rules / testing-rules / coding-rules / execute-implementation-plan / run-all-tests 他 |
   | `scripts/process/integration_test.(sh\|ps1)` | 同上 |
   | `scripts/code/_resolve_tool.(sh\|ps1)` | code/agent・code/prompt ラッパの依存 |
   | `scripts/code/agent/record.(sh\|ps1)` | record-far-knowledge / far-knowledge-memory / pre-push-knowledge-check |
   | `scripts/code/agent/intake.(sh\|ps1)` | systematize-far-knowledge / pre-sync-knowledge-compile |
   | `scripts/code/agent/knowledge.(sh\|ps1)` | systematize-far-knowledge |
   | `scripts/code/prompt/compile.(sh\|ps1)` | record-far-knowledge（禁止例示）/ prompt 系手順 |
   | `scripts/code/prompt/deploy.(sh\|ps1)` | 同上 |
   | `scripts/code/prompt/update.(sh\|ps1)` | systematize-far-knowledge / record-far-knowledge |

3. **既定の実行経路は `.sh`（WSL / Git Bash）のまま**
   - 既存スキル・ポリシー・プロシージャ本文の実行例は、原則として現行どおり `.sh` のままとする。
   - OS を見て自動的に `.ps1` へ切り替える記述は入れない。
   - エージェントの既定動作は「スキルに書かれた `.sh` を WSL または Git Bash で実行する」こと。

4. **明示指示時のみ、Rule で PowerShell を優先できる**
   - 利用者が明示的に有効化／記述した **Rule**（policy / always-applied rule）がある場合に限り、エージェントは対応する `.ps1` を優先して実行する。
   - Rule の要件:
     - 「スキルや手順に `.sh` と書いてあっても、同名の `.ps1` があれば `pwsh -File <path> [args...]` で実行する」旨を明確に書く
     - 引数はそのまま透過する
     - 対応 `.ps1` が無い場合は `.sh` へフォールバックする（フォールバック時は欠落パスを WARN）
   - Rule が無い／無効な場合は、常に既定の `.sh` 経路に従う（タグ未選択時は Git Bash / WSL）。
   - カタログ側には、この opt-in Rule の **テンプレート（雛形）** を用意する（`tags: [prefer-powershell]`、既定の `baseline` デプロイには含まれない）。
   - P0 の `*.sh` を更新したら同名 `*.ps1` も同じ契約で更新する（`scripts/process` を含む。自動同期ツールは初回スコープ外）。

5. **scaffold 展開で `.ps1` も配布される**
   - `project/axsh-go-standard` の originals に `.ps1` を含め、`tt scaffold` 後にプロジェクト側 `scripts/` へ展開されること。
   - `scaffold.yaml` の `file_permissions` は `.sh` 向けのまま（または `.sh` のみ）でよい。`.ps1` に Unix 実行ビットは不要。

6. **後方互換**
   - 既存の `.sh` 呼び出しは Unix / WSL / Git Bash で従来どおり動作する。
   - PowerShell 優先 Rule を導入しない限り、エージェント挙動は現状と同じである。
   - Bash のみの環境で PowerShell 必須化を発生させない。

### 任意要件（本仕様の初回スコープ外）

- `scripts/prompt/*`（レガシーラッパ）の `.ps1` 化
- `scripts/code/agent/status.sh`（スキル実行経路にほぼ現れない）
- `scripts/utils/get_latest.sh`
- `feature/kotoshiro-go-mcp` 配下の Docker 系スクリプト群
- Bash 実装の自動生成からの `.ps1` 同期ツール化
- OS 自動判定による実行シェル切替

## 実現方針

### 優先順位の考え方

1. P0 の `.ps1` を契約互換で追加する
2. PowerShell 優先の **opt-in Rule 雛形** を用意する（既定スキル本文は `.sh` のまま）
3. ラッパ依存（`_resolve_tool`）を先に揃え、重い処理系（`build` / `integration_test`）は契約互換を最優先する

### 配置規約

- 同一論理スクリプトは **同名ベース + 拡張子** で併置する。  
  例: `scripts/process/build.sh` と `scripts/process/build.ps1`
- PowerShell 版は **PowerShell 7+（`pwsh`）必須**とする。Windows PowerShell 5.1（`powershell.exe`）は対象外。
- スクリプト先頭で `$ErrorActionPreference = 'Stop'` 等、fail-fast を Bash の `set -euo pipefail` に相当させる。

### エージェント向け実行規則

| 状態 | エージェントの動作 |
|---|---|
| PowerShell 優先 Rule なし（既定） | スキル記載どおり `.sh` を WSL / Git Bash で実行 |
| PowerShell 優先 Rule あり（明示） | 同名 `.ps1` を `pwsh -File` で優先実行。引数は共通 |

- スキル本文に OS 分岐表を散在させない。切替は Rule に集約する。
- 「拡張子なしパスだけ書いてエージェントに推測させる」方式は禁止する。

### PowerShell 優先 Rule（雛形の要点）

利用者がプロジェクトに導入する Rule の例示内容:

1. スキル・ポリシー・計画書などに `scripts/**/*.sh` の実行が書かれていても、同じ相対パスで拡張子だけ `.ps1` のファイルが存在するなら、そちらを優先する。
2. 起動は `pwsh -File <ps1-path> [元の引数...]` とする。
3. 対応 `.ps1` が無い場合は `.sh` にフォールバックする（またはエラーにする。雛形ではフォールバックを推奨し、方針を一文で固定する）。
4. 本 Rule は利用者の明示導入によってのみ有効。スキャフォールド既定では自動適用しない。

### 実装対象のレイヤ

| レイヤ | 変更内容 |
|---|---|
| originals scripts | P0 の `.ps1` 追加 |
| originals prompts/manifest | PowerShell 優先 Rule の雛形（opt-in）を追加。既存スキル本文の `.sh` 既定は維持 |
| scaffold.yaml | 必要なら説明・マッピング更新（権限は `.sh` のまま可） |
| 本リポジトリ作業ツリー | カタログと同期する範囲で `scripts/*.ps1` と Rule 雛形を追従 |

### 非目標

- Bash / WSL / Git Bash の既定ワークフローを変えること
- OS 自動判定による `.sh` / `.ps1` 切替
- Bash を廃止すること
- 全 `.sh` の完全な 1:1 機械移植を初回で完了すること

## 検証シナリオ

1. **既定（Rule なし）**: スキル手順どおり `.sh` を実行する。Windows でも WSL / Git Bash 前提のままであり、エージェントが勝手に `.ps1` へ切り替えない。
2. **明示 Rule あり**: PowerShell 優先 Rule を有効化したプロジェクトで、`create-specification` 相当の `show_current_status` 実行が `.ps1` 経由になり、JSON（`phase` / `branch` / `next_idea_id` 等）が取得できる。
3. 同じ Rule 有効下で、`build` とカテゴリを絞った `integration_test` を `.ps1` 経由で実行できる（少なくとも `--help` と軽い成功パス）。
4. `record-far-knowledge` 相当で `scripts/code/agent/record.ps1 --dry-run ...` が動き、Bash 版と同じ引数体系で拒否/受理される。
5. Linux / macOS で Rule なしの場合、従来の `.sh` 経路だけでスキル手順が完走する（回帰なし）。

## テスト項目 (Testing for the Requirements)

| 要件 | 検証方法 |
|---|---|
| P0 `.ps1` が originals に存在する | カタログ検証テスト（ファイル存在アサーション） |
| `.sh` / `.ps1` の CLI 契約互換（help・主要フラグ） | スクリプト契約テスト、または Go テストから両実装を起動して exit code / 用法を比較 |
| 既定スキル本文が OS 自動分岐していない | manifest 検証: P0 参照が既定では `.sh` のままであること |
| PowerShell 優先 Rule 雛形が存在する | カタログに Rule テンプレートが存在し、opt-in であることが文書上明確 |
| Unix 回帰 | 既存 `.sh` 経路の統合テスト |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. scaffold / catalog 系の回帰:
   `scripts/process/integration_test.sh --categories "tt" --specify "Scaffold|Catalog|Prompt"`

3. スクリプト契約に専用テストを追加した場合:
   `scripts/process/integration_test.sh --categories "tt" --specify "ScriptParity|PowerShell|ShowCurrentStatus"`
   （実際のテスト名は実装時に確定し、計画書で具体化する）

> 注: CI ホストに `pwsh` が無い場合でも、**(a) ファイル存在・Rule 雛形・既定が `.sh` のまま** は常に検証し、**(b) `.ps1` 実行** は `pwsh` 利用可能時のみ実行する条件付きテストとする。
