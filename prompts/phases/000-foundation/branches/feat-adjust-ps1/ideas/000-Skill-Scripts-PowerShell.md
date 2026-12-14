# スキル実行スクリプトの PowerShell 対応

## 背景

`tt scaffold`（特に `project/axsh-go-standard`）が展開する運用スクリプトは Bash（`.sh`）のみである。  
一方、エージェント向けスキル・ポリシー・プロシージャは、これらのスクリプトを **パス固定で `.sh` として実行する** 前提で書かれている。

その結果、Windows 上のネイティブ環境（PowerShell / Cursor on Windows）では次が起きる。

- スキルが `./scripts/.../*.sh` を実行しようとして失敗する
- 回避のため WSL または Git Bash を前提にしなければワークフローが回らない
- スキャフォールド自体が「クロスプラットフォームなプロジェクト土台」なのに、エージェント実行面だけ Unix シェル依存になる

本変更の主目的は **スクリプト機能の網羅的移植ではなく、スキルが実際に起動する経路を Windows ネイティブで通すこと** である。  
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

3. **スキル／ポリシー文書の実行指示を OS 非依存にする**
   - `catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/` 内で、上記 P0 を `.sh` 固定で書いている capability / policy / procedure を更新する。
   - エージェントが Windows では `.ps1`、それ以外では `.sh` を選ぶ規則を明示する。
   - 推奨の実行表記を統一する（例）:
     - Unix: `bash scripts/utils/show_current_status.sh`
     - Windows PowerShell: `pwsh -File scripts/utils/show_current_status.ps1`
   - 「拡張子なしパスだけ書いてエージェントに推測させる」方式は禁止する（曖昧さで失敗するため）。

4. **共通の実行規約を 1 か所に定義する**
   - 例: `coding-rules` または専用 capability に「スクリプト起動の OS 分岐」を定義し、各スキルはそれに従う。
   - 現行 coding-rules の「`scripts/` 配下にシェルスクリプトとして実装」表現を、Bash/PowerShell 併記前提に更新する。

5. **scaffold 展開で `.ps1` も配布される**
   - `project/axsh-go-standard` の originals に `.ps1` を含め、`tt scaffold` 後にプロジェクト側 `scripts/` へ展開されること。
   - `scaffold.yaml` の `file_permissions` は `.sh` 向けのまま（または `.sh` のみ）でよい。`.ps1` に Unix 実行ビットは不要。

6. **後方互換**
   - 既存の `.sh` 呼び出しは Unix / WSL / Git Bash で従来どおり動作する。
   - Bash のみの環境で追加作業（PowerShell 必須化）を発生させない。

### 任意要件（本仕様の初回スコープ外）

- `scripts/prompt/*`（レガシーラッパ）の `.ps1` 化
- `scripts/code/agent/status.sh`（スキル実行経路にほぼ現れない）
- `scripts/utils/get_latest.sh`
- `feature/kotoshiro-go-mcp` 配下の Docker 系スクリプト群
- Bash 実装の自動生成からの `.ps1` 同期ツール化

## 実現方針

### 優先順位の考え方

1. **スキルが shell を叩く経路を直す**（文書 + `.ps1`）
2. ラッパの依存（`_resolve_tool`）を先に揃える
3. 重い処理系（`build` / `integration_test`）は契約互換を最優先し、内部実装差は許容する

### 配置規約

- 同一論理スクリプトは **同名ベース + 拡張子** で併置する。  
  例: `scripts/process/build.sh` と `scripts/process/build.ps1`
- PowerShell 版は Windows PowerShell 5.1 互換を最低ラインとし、可能なら `pwsh`（PowerShell 7+）でも動作させる。
- スクリプト先頭で `$ErrorActionPreference = 'Stop'` 等、fail-fast を Bash の `set -euo pipefail` に相当させる。

### エージェント向け実行規則（案）

共通規約テキスト（manifest に置く）の要点:

1. スキル手順に書かれたスクリプトを実行するとき、ホスト OS を判定する。
2. Windows（かつ Bash が必須前提でない場合）は対応する `.ps1` を `pwsh -File <path> [args...]` で実行する。
3. それ以外は既存どおり `.sh` を実行する（必要なら `bash <path>`）。
4. どちらの実装も同じ引数を受け付ける。スキル本文では引数だけを共通に書き、起動コマンド例は OS 別に併記する。

### 実装対象のレイヤ

| レイヤ | 変更内容 |
|---|---|
| originals scripts | P0 の `.ps1` 追加 |
| originals prompts/manifest | `.sh` 固定記述の OS 分岐化、共通規約追加 |
| scaffold.yaml | 必要なら説明・マッピング更新（権限は `.sh` のまま可） |
| 本リポジトリ作業ツリー | カタログと同期する範囲で `scripts/*.ps1` と manifest を追従 |

### 非目標

- Bash を廃止すること
- 全 `.sh` の完全な 1:1 機械移植を初回で完了すること
- WSL/Git Bash 利用者のワークフローを変えること

## 検証シナリオ

1. Windows（ネイティブ PowerShell）でスキャフォールド済みプロジェクトを開き、`create-specification` 相当の手順で `show_current_status` を実行する。`.ps1` が選ばれ、JSON（`phase` / `branch` / `next_idea_id` 等）が取得できる。
2. 同じ環境で `build` と、カテゴリを絞った `integration_test` を `.ps1` 経由で実行できる（少なくとも `--help` と、軽い成功パス）。
3. `record-far-knowledge` 相当で `scripts/code/agent/record.ps1 --dry-run ...` が動き、Bash 版と同じ引数体系で拒否/受理される。
4. Linux（または macOS）では従来の `.sh` 経路だけでもスキル手順が完走する（回帰なし）。
5. スキル文書を読んだエージェントが、Windows で `.sh` を強制実行しない（文書上に分岐規則がある）。

## テスト項目 (Testing for the Requirements)

| 要件 | 検証方法 |
|---|---|
| P0 `.ps1` が originals に存在する | カタログ検証テスト（ファイル存在アサーション） |
| `.sh` / `.ps1` の CLI 契約互換（help・主要フラグ） | スクリプト契約テスト、または Go テストから両実装を起動して exit code / 用法を比較 |
| manifest が `.sh` 固定のみになっていない | `tt` / カタログ suite で、スキル実行パス記述に OS 分岐または `.ps1` 言及があることを検証 |
| Unix 回帰 | 既存 `.sh` 経路の統合テスト |

### ビルド・全体検証

1. ビルド＋単体テスト:
   `scripts/process/build.sh`

2. scaffold / catalog 系の回帰:
   `scripts/process/integration_test.sh --categories "tt" --specify "Scaffold|Catalog|Prompt"`

3. スクリプト契約に専用テストを追加した場合:
   `scripts/process/integration_test.sh --categories "tt" --specify "ScriptParity|PowerShell|ShowCurrentStatus"`
   （実際のテスト名は実装時に確定し、計画書で具体化する）

> 注: CI ホストに `pwsh` が無い場合でも、**(a) ファイル存在・manifest 記述** は常に検証し、**(b) `.ps1` 実行** は `pwsh` 利用可能時のみ実行する条件付きテストとする。
