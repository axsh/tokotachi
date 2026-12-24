---
activation:
    mode: trigger
apiVersion: agent.meta/v1
id: coding-rules
uid: c3a955ae-de76-4f63-b7af-ddb3184ef6ce
kind: policy
scope: project
title: Coding Rules
applies_when: Applies when writing or reviewing Go/TypeScript code
tags:
  - baseline

---
# コーディング規範 (Coding Rules)

本規範は、コードの記述スタイル、技術スタック、および実装上の制約を定め、コードの品質と保守性を確保することを目的とします。

## 1. 使用する技術

### 1.1 Backend (Go)
- **言語**: Go (v1.27+)
- **ライブラリ** (推奨):
  - Web API: `huma` (OpenAPI v3.1対応)
  - Database: PostgreSQL 17（ドライバ: `pgx v5`）
  - Testing: 標準 `testing` パッケージ + `testify`

### 1.2 Frontend (Web 画面 / TypeScript)
- **言語**: TypeScript (v5.x+)
- **フレームワーク**: React（SPA）
- **見た目の値**: 色・余白・角・書体・文字の大きさは、デザイントークン（CSS 変数）に置く。部品はこれらの変数を使う。**16 進数の色は、トークンを定義するファイルの中だけに書く**（ほかの CSS や TSX に直書きしない）。
- **インラインのスタイル禁止**: 部品の見た目は CSS のクラスで付ける。`style` 属性（インラインのスタイル）は使わない。CSP の `style-src 'self'` に引っかかるためである。
- **Testing**:
  - Unit: Jest / Vitest（画面のコンポーネント）
  - E2E: Playwright など（Web 画面。構成は `{{policy:testing-rules}}` §10）

## 2. ワークフローと開発プロセス

本プロジェクトは **Vibe Coding** スタイルを採用し、AIエージェントとの協働を前提とします。

1. **定型処理のスクリプト化**:
   ビルド、テスト、デプロイなどの操作は `scripts/` ディレクトリ配下にシェルスクリプトとして実装すること（例: `scripts/process/build.sh`, `scripts/process/integration_test.sh`）。これらは `--help` を実装し、AIが自律的に実行可能でなければならない。
   > [!IMPORTANT]
   > `npm run build`, `go build`, `go test` などの直接実行は、環境間の差異や成果物の配置不整合を招くため **禁止** します。必ず対応する `scripts/process/` 配下のスクリプトを使用してください。
   >
   > スキル向け P0 スクリプトは Bash（`.sh`）が既定である。PowerShell（`.ps1`）版が併置される場合がある。PowerShell を優先したい場合のみ、opt-in policy `prefer-powershell-scripts` を明示有効化する。OS を見て自動切替してはならない。P0 の `*.sh` を更新したら、同名 `*.ps1` も同じコミットで契約を揃えて更新する（`scripts/process` 含む）。

2. **ワークフローによるオーケストレーション**:
   一連の作業手順（例: 修正→テスト→再テスト）は procedure（ワークフロー）として定義し、定型化する。

3. **TDD (テスト駆動開発) の徹底**:
   開発は必ず以下のサイクルで進めること。
   1. **レッド**: 実装の前に、その機能の要件を満たすテストコードを先に書く。この時点でテストは失敗する。
      - **画面（GUI）を作る・変えるとき**: まず E2E テストを書き、失敗することを確かめてから、画面と、画面が使う API の実装に入る。API やロジックは、それぞれ単体テストを先に書く（外側の E2E と、内側の単体テストの二重のループで進める）。
      - **画面を含まない変更**: 単体テスト（必要に応じて統合テスト）を先に書く。
      - 失敗の理由が「機能がまだ無い」ことであり、環境の不調やテストコードの誤りではないことを確かめる。
   2. **グリーン**: テストを通過させるための最小限の実装を行う。
   3. **リファクタリング**: テスト通過後、コードの品質を高めるためにリファクタリングを行う。
   *テストのない実装は原則として認めない。* 先に書いたテストは、失敗したままコミットせず、グリーンにしてから実装と一緒にコミットする（§4.2）。

## 3. 実装上の共通ルール

### 3.1 コードの品質と保守性

*   **ファイル・関数の分割**: 単一のファイルまたは関数の行数が **800行** を超える場合、コードの可読性と保守性を確保するために、ファイルの分割や関数の抽出を積極的に検討すること。
*   **DRY 原則 (Don't Repeat Yourself)**: 重複したロジックは共通関数やパッケージ (`pkg/`) へ抽出し、再利用性を高めること。同じロジックを複数箇所に書くことは保守コストを増加させるため禁止する。
*   **KISS 原則 (Keep It Simple, Stupid)**: 実装は常にシンプルに保つこと。複雑な抽象化や過剰な設計は可読性を損なう。問題を解決する最もシンプルな方法を選択し、不必要な複雑さを持ち込まないこと。
*   **YAGNI 原則 (You Aren't Gonna Need It)**: 現時点で必要のない機能を先読みして実装しないこと。「将来必要になるかもしれない」という理由だけで機能を追加することは禁止する。実際に要件として確定した時点で実装する。
*   **利用していないコードの削除**: どこからも参照されず、利用されない変数、関数、コードは可能な限り削除してください。

### 3.2 コメントと言語設定

*   **コメントの言語**: ソースコード内のコメント（ドキュメントコメント、インラインコメント含む）はすべて **英語** で記述すること。日本語の使用は **禁止** とする。
    *   **理由**: プロジェクトの国際的な可読性を確保し、AIモデルが意図を正確に解釈できるようにするため。

## 4. テスト実装規約

### 4.1 テストの構成

#### Backend (Go)
*   **単体テスト (Unit Test)**:
    *   対象: `cmd/`, `internal/`, `pkg/` 内の各パッケージ。
    *   実行: `go test ./...` または `scripts/process/build.sh --skip-frontend`。
    *   制約: **Fail Fast**。外部通信を行わず、モックを使用すること。**DB に触れない**（DB の試験は `db` カテゴリで行う）。
*   **DB テスト (Database Integration Test)**:
    *   対象: `internal/` 配下の `*_db_test.go`（`//go:build db` タグ付き）。
    *   実行: `scripts/process/integration_test.sh --categories db`。
    *   制約: 1 回の実行に 1 つの一時的な PostgreSQL 17 コンテナを使う。`env.sh up` の環境は不要。
*   **統合テスト (Integration Test)**:
    *   対象: `tests/` ディレクトリ配下。
    *   実行: `scripts/process/integration_test.sh`（カテゴリ指定なし、または `--categories repo` / `db` / `env` 等）。
    *   制約: 実際のコンテナやAPIと通信を行う。

#### Frontend (Web 画面 / TypeScript)
*   **単体テスト (Unit Test)**:
    *   対象: 画面（React）のコンポーネント等。
    *   実行: `npm test`（画面のディレクトリ内）は開発時のみ許容。CI/Verificationでは `scripts/process/build.sh` を使用すること。
*   **E2Eテスト (Integration Test)**:
    *   対象: Web 画面の挙動検証。
    *   構成と実行: `{{policy:testing-rules}}` §10 に従う。実行は `./scripts/process/integration_test.sh --categories e2e`。

### 4.2 テスト自動化

*   PR作成前やコミット前には必ず `{{procedure:build-pipeline}}` に相当するフロー（Unit Test -> Build -> Integration Test）を実行し、品質を担保すること。

### 4.3 E2Eテストの堅牢性 (E2E Test Robustness)

*   **Action-Verification パターン**:
    *   アクション（クリック、入力など）を行う際は、必ずその直後に期待する結果（要素の表示、状態変化など）を検証すること。
    *   非推奨: `await click(...)` -> `await timeout(...)`
    *   必須: `await click(...)` -> `await expect(...).toBeVisible()`（画面オブジェクトの操作の中で行う。`{{policy:testing-rules}}` §10.1）
*   **Fail Fast**:
    *   アクション実行中にブラウザコンソールのエラーや例外が発生した場合は、即座にテストを失敗させること。

## 5. ロギングと通信処理

*   **統一ログシステムの使用**: 全てのログ出力は、プロジェクト共通の `internal/logger` パッケージを通じて行うこと。標準の `log` パッケージや `fmt.Print`、`slog` の直接使用は禁止とする。
*   **ログレベルの使い分け**: `Debug`, `Info`, `Warn`, `Error` を適切に使い分けること。

### 5.2 Web Frontend API Request

*   **API 呼び出しの共通化**: 画面（SPA）からの API リクエストは、プロジェクトで 1 か所に定めた共通の部品を通す。リトライとエラー処理をそろえた API 呼び出しの部品と、接続先を決める部品の 2 つである。部品の置き場所は、画面の土台を作るときに決めて、この項に書き足す。
*   **禁止事項**:
    *   `fetch` の直接使用 (リトライやエラーハンドリングが統一されないため)
    *   `http://localhost` やポート番号のハードコード (環境依存を避けるため)

## 6. ファイル操作とパス

*   **設定ファイルの分離**: 機密情報や環境依存の設定は `settings/` 配下のYAMLファイルで管理し、コード内にハードコードしないこと。
*   **パス指定の標準**: 内部的なファイルパス操作には `path/filepath` を適切に使用し、OS間の差異（セパレータ等）を吸収すること。

## 7. Go言語のモダンな記述 (Modern Go Language Practices)

§1.1 で定めた Go のバージョンで使える機能を活用し、以下の指針に従うこと。

1.  **Generics (Go 1.18+)**:
    *   汎用的なデータ構造やアルゴリズムに限定して使用する。
    *   `interface{}` の代わりに `any` を使用する。
    *   可能な限り具体的な型制約（`comparable` 等）を設ける。

2.  **Loop Variables (Go 1.22+)**:
    *   整数範囲ループには `for i := range N` を使用する。
    *   ループ変数は各イテレーションで再作成されるため、クロージャ内での明示的なコピーは不要。

3.  **Iterators (Go 1.23+)**:
    *   カスタムイテレータの実装には `iter` パッケージを使用する。
    *   スライス操作には `slices` パッケージの `Values`, `Backward` 等を積極的に活用する。

4.  **Interfaces**:
    *   **Consumer Driven**: インターフェースは「定義する側」ではなく「利用する側」のパッケージで宣言する。
    *   **Small Interfaces**: 単一責任の原則に従い、メソッド数は最小限（1-3個）に留める。
    *   **Accept Interfaces, Return Structs**: 引数はインターフェースで受け、戻り値は具象型を返す。
