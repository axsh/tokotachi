# tt ツール ユーザマニュアル

`tt`（旧称 `devctl`）は、異なるOS、エディタ、およびコンテナの組み合わせにまたがる、フィーチャー単位の開発環境を標準化・管理するためのマトリクス駆動型CLIツールです。

---

## 概要

`tt` は開発コンテナの起動、停止、接続、および後処理のワークフローを共通のインターフェースで提供します。
開発者は、ローカルの Git ワークツリー自動生成と DevContainer 等のコンテナ技術を組み合わせた一貫した環境で作業を行うことができます。
また、AI コーディングエージェント向けのプロンプトの配布、知識データベース、エージェントの長期メモリも管理します。

---

## 基本的な操作フロー

開発を開始し、コードを変更して、環境をクリーンアップするまでの基本的な流れは以下の通りです。

1. **環境の起動**: `tt open <branch> <feature>` コマンドで Git ワークツリーを作成し、対象フィーチャーの開発コンテナを起動してエディタを開きます。
2. **コード編集**: エディタでコーディングを行います。既存のワークツリーを再度開く場合は `tt editor <branch> [feature]` を使用します。
3. **環境の破棄**: コンテナのみを停止する場合は `tt down <branch> <feature>` を使用します。ワークツリーとローカルブランチも削除する場合は `tt close <branch>` を使用します。

```bash
tt open feature/team/foo tt --editor cursor
tt close feature/team/foo
```

個別の操作を順に実行することもできます。

```bash
tt create feature/team/foo
tt up feature/team/foo tt
tt editor feature/team/foo tt --attach
tt down feature/team/foo tt
tt delete feature/team/foo
```

---

## ブランチ名と保存先

スラッシュを含むブランチ名は、そのままディレクトリ階層として使用されます。例えば、`feature/team/foo` の保存先は以下の通りです。必要な親ディレクトリは `tt` が作成します。

| データ | 保存先 |
|---|---|
| ワークツリー | `work/feature/team/foo/` |
| ワークツリーの状態 | `work/feature/team/foo.state.yaml` |
| 仕様書、計画書、調査レポート | `prompts/phases/<phase>/branches/feature/team/foo/` |
| バックログの作業用データベース | `shared/kdb/backlog/data/feature/team/foo/backlog.sqlite` |
| エージェントメモリのスキル | `prompts/memory/branches/feature/team/foo/BR-<merge-base>/skills/` |

以前の形式で保存されたバックログの作業用データベースは、そのブランチのバックログを次に開いたときに自動的に移行されます。既存のエージェントメモリは、`./scripts/utils/migration/migrate_memory_branch_packages.sh` で移行内容を確認し、`--apply` を付けて実行すると移行できます。

---

## コマンドリファレンス

`<branch>` は Git ブランチ名、`<feature>` は `features/` 配下のフィーチャー名です。開発環境を操作するコマンドでは、最初にブランチ名を指定します。

各コマンドの詳しいヘルプは `tt help <command>` で表示できます。

### 1. `create` — ワークツリーの作成
指定したブランチの Git ワークツリーを `work/<branch>/` に作成します。既存のローカルブランチまたはリモートブランチがあればそれを使用し、なければ新しいブランチを作成します。ワークツリーがすでに存在する場合は、そのまま使用します。

```bash
tt create <branch>
```

### 2. `open` — 開発環境の一括起動
`create → up → editor` を順に実行します。ワークツリーが存在しない場合は作成し、コンテナが起動していない場合は起動してから、エディタを開きます。`<feature>` を省略した場合は、コンテナを起動せずにワークツリーをエディタで開きます。

```bash
tt open <branch> [feature] [flags]
```

- **主なフラグ**:
  - `--editor <name>`: 使用するエディタ（または AI エージェント）を指定します。
    - 組み込みの値: `cursor`, `code` (VSCode), `ag` (Antigravity IDE), `claude` (Claude Code)

### 3. `up` — 開発コンテナの起動
既存の Git ワークツリーに対して、対象フィーチャーの開発コンテナを起動します。ワークツリーがない場合は、先に `tt create <branch>` を実行してください。

```bash
tt up <branch> <feature> [flags]
```

- **主なフラグ**:
  - `--ssh`: SSH モードを有効にします。
  - `--rebuild`: コンテナイメージを強制的に再ビルドします。
  - `--no-build`: コンテナイメージのビルドをスキップします。

### 4. `editor` — エディタの起動
既存のワークツリーをエディタで開きます。

```bash
tt editor <branch> [feature] [flags]
```

- **主なフラグ**:
  - `--editor <name>`: 使用するエディタを指定します。
  - `--attach`: 起動中のコンテナに対して DevContainer 経由でのアタッチを試みます。フィーチャーの指定が必要で、起動タイプが `vscode` のエディタ（組み込みでは VSCode、Cursor、Antigravity IDE）で有効です。

エディタは、`--editor`、環境変数 `TT_EDITOR`、フィーチャー単位の設定、グローバル設定の順に決定され、いずれも未設定の場合は `cursor` を使用します。
起動コマンドや引数は `~/.kotoshiro/tokotachi/editor.yaml` の `user.editors` でカスタマイズできます。

### 5. `down` — コンテナの停止
対象フィーチャーの開発コンテナを停止し、削除します（Git ワークツリーは削除されません）。

```bash
tt down <branch> <feature>
```

### 6. `close` — 環境のクローズとクリーンアップ
開発コンテナを停止して削除し、対応する Git ワークツリーとローカルブランチも削除します。未コミットの変更がある場合は、削除前に確認を求めます。
`<feature>` を指定した場合は、そのフィーチャーのコンテナを停止します。他のフィーチャーが残っていない場合は、ワークツリーも削除します。

```bash
tt close <branch> [feature] [flags]
```

- **主なフラグ**:
  - `--force`: ブランチがマージされていない場合でも強制的に削除します。
  - `--depth <n>`: ネストしたワークツリーを再帰的に削除する最大深度です（デフォルト: `10`）。
  - `--yes`: `[y/N]` の確認をスキップします。
  - `--verbose`: 未コミットの変更を省略せずにすべて表示します。

### 7. `delete` — ワークツリーの削除
Git ワークツリーとローカルブランチを削除します。開発コンテナが起動している場合は失敗するため、先に `tt down` で停止してください。

```bash
tt delete <branch> [flags]
```

- **主なフラグ**:
  - `--force`: ブランチがマージされていない場合でも強制的に削除します。
  - `--depth <n>`: ネストしたワークツリーを再帰的に削除する最大深度です（デフォルト: `10`）。
  - `--yes`: `[y/N]` の確認をスキップします。

### 8. `status` — ステータスの表示
ワークツリーと、指定したフィーチャーの開発コンテナのステータスを表示します。`<feature>` を省略した場合は、ワークツリーの状態のみを表示します。

```bash
tt status <branch> [feature]
```

### 9. `shell` — コンテナ内シェルの起動
起動中の開発コンテナの内部で、インタラクティブシェル（bash 等）を起動します。

```bash
tt shell <branch> <feature>
```

### 10. `exec` — コンテナ内でのコマンド実行
起動中の開発コンテナの内部で、指定したコマンドを実行します。

```bash
tt exec <branch> <feature> -- <command> [args...]
```

### 11. `merge` — ローカルでのブランチマージ
指定したブランチを、`tt open` の実行時に記録したベースブランチへローカルでマージします。デフォルトでは fast-forward マージ（`--ff-only`）のみを行います。

```bash
tt merge <branch> [flags]
```

- **主なフラグ**:
  - `--no-ff`: 常にマージコミットを作成します。
  - `--ff`: Git のデフォルトのマージ方式を使用します（可能な場合は fast-forward）。

### 12. `pr` — Pull / Merge Request の作成
リモートの forge 種別に応じて Pull Request（GitHub）または Merge Request（GitLab）を作成します。

- GitHub: `gh pr create`
- GitLab: `glab mr create`

ホスト解決の優先順位（高い順）:

1. CLI フラグ `--forge <github|gitlab>`（そのプロセスのみ。永続設定は書き換えない）
2. 環境変数 `TT_FORGE`
3. `git remote get-url origin` の hostname による自動検出

hostname に `gitlab` が無いセルフホストでも `--forge gitlab` または `TT_FORGE=gitlab` で GitLab 経路にできます。不正な `--forge` 値はコマンド失敗になります。

```bash
tt pr <branch> [feature]
tt pr --forge gitlab <branch> [feature]
TT_FORGE=gitlab tt pr <branch> [feature]
```

### 13. `list` — ブランチ一覧の表示
引数なしの場合はすべてのワークツリーのブランチを、ブランチを指定した場合はそのブランチのフィーチャーを一覧表示します。

```bash
tt list [branch] [flags]
```

- **主なフラグ**:
  - `--json`: JSON 形式で出力します。
  - `--path`: ワークツリーのパスのカラムを表示します。
  - `--full`: 文字数制限によるカラムの省略（切り詰め）を行わず、すべての情報を表示します。
  - `--update`: CodeStatus をフォアグラウンドで即時更新します（forge ホスト解決を使用）。
  - `--forge <github|gitlab>`: forge ホストの明示指定（`TT_FORGE` より優先。主に `--update` と併用）。

### 14. `doctor` — リポジトリ健全性チェック

リポジトリ構造・設定・外部ツール（`gh` / `glab`）を診断します。ホスト解決の優先順位は `pr` / `list` と同じです（`--forge` > `TT_FORGE` > origin URL）。

```bash
tt doctor
tt doctor --forge gitlab
TT_FORGE=gitlab tt doctor --json
```

- **主なフラグ**:
  - `--feature <name>`: 指定したフィーチャーのみを診断します。
  - `--json`: JSON 形式で結果を出力します。
  - `--fix`: 自動修正可能な項目を修復します。
  - `--forge <github|gitlab>`: forge ホストの明示指定（`TT_FORGE` より優先）。不正値はコマンド失敗になります。

### 15. `scaffold` — テンプレートの適用
テンプレートリポジトリ（デフォルト: `https://github.com/axsh/tokotachi` の `main`）から定義ファイルをダウンロードし、プロジェクト構造やファイルを生成します。

```bash
tt scaffold [category] [name] [flags]
```

- **引数**:
  - `[category]`: テンプレートのカテゴリ（`root`, `project`, `feature`）。
  - `[name]`: テンプレートの名称（例: `axsh-go-standard`）。
  - 引数をすべて省略した場合は、`root/default` を使用します。カテゴリのみを指定して名前を省略した場合はエラーになります。
- **主なフラグ**:
  - `--yes`: `[y/N]` による実行前の最終確認プロンプトをスキップし、即座に適用します。
  - `--rollback`: 適用先に残っているチェックポイント `.tt-scaffold-checkpoint` に基づき、生成されたファイルを削除し、退避していた変更（stash）を復元します。適用に成功するとチェックポイントは削除されるため、成功した操作はロールバックできません。
  - `--list`: 利用可能なテンプレート一覧を表示します。引数が1つ与えられた場合は、そのカテゴリでフィルタリングします。
  - `-v key=value`: テンプレートに渡すカスタムパラメータ（変数）の値を直接指定します。複数指定可能です。
  - `--default`: 必須ではない（任意）のパラメータ入力を促すプロンプトを表示せず、デフォルト値を自動適用します。
  - `--skip-deps`: 依存関係にある親テンプレートの自動解決と適用をスキップし、指定されたテンプレートのみを適用します。
  - `--force`: 過去の適用履歴を無視し、テンプレートを再適用します。`--update` とは併用できません。
  - `--update[=<workdir>]`: 上流カタログから `prompts/manifest` の更新を取り込みます。マージが必要な場合は、作業ディレクトリ（デフォルト: `tmp/scaffold-update/` 配下）を作成します。
  - `--repo <url>`: デフォルトのテンプレートリポジトリ URL を上書きします。
  - `--branch <name>`: テンプレート取得元の Git ブランチを上書きします。
  - `--lang <lang>`: テンプレートのローカライズ用ロケール（例: `ja`）を明示的に指定します。
  - `--root <path>`: 適用先のルートディレクトリを指定します（デフォルト: カレントディレクトリ）。

適用時には、未コミットの変更が `git stash` に退避されます。退避した変更は適用成功時に自動では復元されないため、実行前に変更をコミットしてください。詳細は [テンプレートカタログ 内部仕様資料](../specification/catalog-spec.md) を参照してください。

### 16. `prompt` --- プロンプトマニフェストの管理
プロンプトマニフェストのコンパイル、デプロイ、更新を行うサブコマンドグループです。
エージェント向けのルール、スキル、ワークフローは `prompts/manifest/code_content/` を編集し、各エージェントの設定ディレクトリに配布します。外部プロセスのマニフェストは `prompts/manifest/extensions/{app-name}/` に置きます。`app-name` は `^[a-z0-9]+(-[a-z0-9]+)*$` に一致する名前だけを受け付け、配布名は `{id}.{app-name}` になります。`extensions` 直下には README を置けます。読み込み対象はフォルダだけであり、直下のファイルは読み飛ばします。拡張ファイルも `prompts/manifest/schemas` の既存スキーマで検証します。

#### `prompt compile` --- マニフェストのコンパイル
プロンプトマニフェストとメモリドキュメントをコンパイルします。

```bash
tt prompt compile [flags]
```

- **主なフラグ**:
  - `--workspace <path>`: パス解決のワークスペースルート（デフォルト: `--project` から推論）。
  - `--prompts-dir <path>`: プロンプトソースルート（デフォルト: `prompts`）。
  - `--project <path>`: `project.yaml` のパス（デフォルト: `{workspace} + {prompts-dir} + manifest/project.yaml`）。
  - `--build-dir <path>`: ビルド出力ディレクトリ（デフォルト: `project.yaml` の `defaults.build_dir` または `tmp/dist/`）。
  - `--resolved-manifest <path>`: resolved manifest の出力先（デフォルト: `project.yaml` の `outputs.resolved_manifest` または `{build-dir}/manifest.resolved.yaml`）。
  - `--deploy-root <path>`: deploy 先ルート（apply 時。デフォルト: workspace）。
  - `--target <name>`: コンパイル対象のターゲットを指定します（デフォルト: `TT_TARGET` 環境変数 または `all`）。
  - `--dry-run`: ファイルを書き出さず、結果を stdout に出力します。
  - `--apply`: 生成されたファイルをターゲットディレクトリに配置します。

パス設定の優先順位: **CLI フラグ > 環境変数 > project.yaml > 組み込みデフォルト**

#### `prompt deploy` --- コンパイルとデプロイ
コンパイルしたプロンプトファイルをターゲットディレクトリにデプロイします。ダイジェストベースの変更検知により、変更がない場合はスキップされます。

```bash
tt prompt deploy [flags]
```

- **主なフラグ**:
  - `--workspace`, `--prompts-dir`, `--project`, `--build-dir`, `--resolved-manifest`, `--deploy-root`: compile と同様のパス指定。
  - `--target <name>`: デプロイ対象のターゲットを指定します。
  - `--force`: 変更がない場合でも強制的にデプロイを実行します。
  - `--dry-run`: ファイルを書き出さず、実行内容を表示します。
  - `--mode <mode>`: `overwrite`（デフォルト） / `skip` / `immune`

#### `prompt update` --- 変更検知と自動更新
前回の更新がない場合、前回の更新以降に `manifest` または `memory` を変更するコミットがあった場合、あるいはデプロイ済みファイルに差異がある場合に、コンパイルとデプロイを実行します。

```bash
tt prompt update --target all
tt prompt update [flags]
```

- **主なフラグ**:
  - `--workspace`, `--prompts-dir`, `--project`, `--build-dir`, `--resolved-manifest`, `--deploy-root`: compile と同様のパス指定。
  - `--target <name>`: 更新対象のターゲットを指定します。
  - `--force`: 変更検知をバイパスし、強制的に更新を実行します。
  - `--dry-run`: ファイルを書き出さず、実行内容を表示します。

#### 選択タグとテンプレート参照
`compile`、`deploy`、`update` は、以下のフラグで配布するプロンプトを選択できます。

- `--tags <tags>`: カンマ区切りのタグを指定し、いずれかのタグを持つプロンプトを選択します（デフォルト: `TT_TAGS` または `baseline`）。`tags` を省略したプロンプトは `baseline` として扱われます。
- `--tag-refs <include|strict>`: 選択したプロンプトが、タグの一致しない capability を参照している場合の動作を指定します。`include` はその capability も選択し、`strict` はエラーにします（デフォルト: `TT_TAG_REFS` または `include`）。

```bash
tt prompt tags          # 利用可能なタグと、各タグに属するプロンプトを表示
tt prompt instruction   # {{kind:id}} 形式のテンプレート参照の説明を表示
```

プロンプト本文の `{{kind:id}}` は、出力時にターゲットごとのパスに変換されます。

#### ターゲット名称解決
`--target` オプションでは、以下の名前解決が行われます:

- **正式名**: `antigravity`, `cursor`, `claude-code`, `codex`
- **エイリアス**: `ag` / `agy` -> `antigravity`, `claude` -> `claude-code`
- **前方部分一致**: `anti` -> `antigravity`, `cur` -> `cursor`
- **特殊値**: `all` -- 全ターゲットに対して実行
- 候補が2つ以上にマッチする場合はエラーになります（例: `c` は `cursor`、`claude-code`、`codex` に一致）

### 17. `kdb` --- 知識データベースの操作
登録された知識データベースを1つずつ操作します。追加の知識データベースは `shared/kdb/registry.yaml` に登録します。

```bash
tt kdb <id> <operation>
```

登録した知識データベースで使用できる操作は `status`、`distill`、`dump`、`merge`、`pack` です。

#### `kdb backlog` --- 組み込みバックログ
仮の決定、確認事項、先送りにした事項を管理します。バックログはレジストリがなくても利用できます。
各ブランチは、Git で共有する `shared/kdb/backlog/corpus/` から取り込んだデータを、ブランチごとの SQLite データベースで編集します。

```bash
# 一覧表示（--include-closed 1 で決着・取り下げ済みの項目も含める）
tt kdb backlog list [--phase <phase>] [--branch <branch>] [--match <regex>]

# 追加
tt kdb backlog add --phase 000-foundation --branch main --title 'Check deployment' --kind '確認事項' --file-name check-deployment

# 取得、更新、完了
tt kdb backlog get --uuid <uuid>
tt kdb backlog update --uuid <uuid> --title 'Check deployment again'
tt kdb backlog resolve --uuid <uuid> --state '決着' --decision 'Use the existing pipeline'

# 共有データとの同期
tt kdb backlog status
tt kdb backlog pack
```

- `--kind`: `仮の決定`、`確認事項`、`先送り` のいずれかを指定します。
- `--file-name`: 項目を識別する一意の名前を指定します。
- 各項目は UUID で識別され、ドキュメントからは `backlog:<uuid>` として参照できます。
- `status`: 必要に応じて共有データを作業用データベースに取り込み、差分を表示します。
- `pack`: 変更した項目を共有データに書き戻します。共有する変更は、その後 Git でコミットします。

### 18. `kdb-track` --- 知識データベースの一括管理
登録されたすべての知識データベースと組み込みバックログを横断して管理します。

```bash
tt kdb-track list              # 登録済みの知識データベースを表示
tt kdb-track unregistered      # 未登録の共有データディレクトリを表示
tt kdb-track status-cmds       # 各知識データベースの状態確認コマンドを表示
tt kdb-track status-all        # すべての知識データベースの状態を確認
tt kdb-track systematize       # 変更のある知識データベースを同期
tt kdb-track systematize --id backlog
tt kdb-track skeleton          # registry.yaml の雛形を表示（--write でファイルに書き込み）
```

`systematize` は、Git に追加すべき共有データのパスを表示します。`git add` やコミットは実行しません。

### 19. `agent` --- エージェントメモリの管理
エージェントの長期的な知識を記録し、管理します。

```bash
tt agent status --format table
tt agent record --file <payload.json> --dry-run
tt agent intake list --status pending
tt agent intake show <event-id>
tt agent intake processed <event-id>
tt agent knowledge list
```

- `record`: 長期的な知識の候補を記録します。`--file` または `--stdin` で JSON を渡すこともできます。`--dry-run` は保存せずに入力を検証します。
- `intake`: 記録されたイベントの一覧表示、詳細表示、処理済みへの変更を行います。
- `knowledge`: `prompts/memory/knowledge/` の知識を管理します。`add`、`append`、`list`、`split`、`merge`、`rename`、`move` を使用できます。

### 20. `version` --- バージョンの表示
`tt` に埋め込まれたバージョンを表示します。

```bash
tt version
tt --version
tt -V
```

---

## グローバルフラグ

ルートコマンドに定義された共通のフラグです。

- `--verbose`: デバッグレベルの詳細なログを出力します。
- `--dry-run`: 実際のファイル操作やコンテナ操作を実行せず、実行が予定されている処理内容のみをログに出力します。
- `--report <file>`: コマンド実行のサマリーを指定したマークダウンファイルに書き出します。
- `--env`: 実行レポートに環境変数の情報を含めます。

---

## 環境変数

`tt` ツールは、動作の調整や外部コマンドの呼び出しパスをオーバーライドするための環境変数を提供します。

### エディタとターゲットの解決

| 環境変数 | 説明 | デフォルト値 |
|---|---|---|
| `TT_EDITOR` | 使用するデフォルトエディタの上書き（`code`, `cursor` 等） | `cursor`（設定もない場合） |
| `TT_TARGET` | `tt prompt` コマンドのデフォルトターゲット | `all` |
| `TT_TAGS` | `tt prompt` のデフォルトの選択タグ | `baseline` |
| `TT_TAG_REFS` | `tt prompt` のデフォルトの参照モード（`include` / `strict`） | `include` |
| `TT_WORKSPACE` | `tt prompt` および知識データベースのワークスペースルート | `tt prompt` では `--project` から推論 |
| `TT_PROMPTS_DIR` | プロンプトソースルート | `prompts` |
| `TT_BUILD_DIR` | ビルド出力ディレクトリ | `project.yaml` の `defaults.build_dir` または `tmp/dist/` |
| `TT_RESOLVED_MANIFEST` | resolved manifest 出力先 | `project.yaml` の `outputs.resolved_manifest` または `{build-dir}/manifest.resolved.yaml` |
| `TT_DEPLOY_ROOT` | deploy 先ルート | workspace と同一 |

### テンプレートの取得元

| 環境変数 | 説明 | デフォルト値 |
|---|---|---|
| `TT_CONTENT_REPO` | `tt scaffold` のテンプレートリポジトリ URL | `https://github.com/axsh/tokotachi` |
| `TT_CONTENT_BRANCH` | `tt scaffold` のテンプレート取得元ブランチ | `main` |
| `LC_ALL`, `LANG` | テンプレートのロケール（`--lang`、`LC_ALL`、`LANG` の順に優先） | （空） |

### 外部コマンドパスのオーバーライド

インストールパスが標準と異なる場合や、コマンド名を変更したい場合に設定します。

| 環境変数 | 説明 | デフォルト値 |
|---|---|---|
| `TT_CMD_CODE` | VSCode CLI のパス | `code` |
| `TT_CMD_CURSOR` | Cursor CLI のパス | `cursor` |
| `TT_CMD_AG` | Antigravity CLI のパス | `antigravity` |
| `TT_CMD_CLAUDE` | Claude Code CLI のパス | `claude` |
| `TT_CMD_GIT` | Git CLI のパス | `git` |
| `TT_CMD_GH` | GitHub CLI のパス | `gh` |
| `TT_CMD_GLAB` | GitLab CLI (`glab`) のパス | `glab` |
| `TT_FORGE` | forge 明示指定（`github` / `gitlab`）。`--forge` 未指定時に使用。空なら origin URL から自動検出 | （空） |
