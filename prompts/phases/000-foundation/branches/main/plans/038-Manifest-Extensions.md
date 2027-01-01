# 038-Manifest-Extensions

> **Source Specification**: [prompts/phases/000-foundation/branches/main/ideas/037-Manifest-Extensions.md](prompts/phases/000-foundation/branches/main/ideas/037-Manifest-Extensions.md)

## Goal Description

`prompts/manifest/extensions/{app-name}/` に置いたマニフェストを、既存の `project.yaml` sources とは別に発見し、`prompts/manifest/schemas` で検証したうえで、識別子と配布名を `{id}.{app-name}` にして各エージェントへ配布する。`extensions` が無いときのコンパイル、配布、更新の結果は現行のままにする。

## User Review Required

None.

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| R1 拡張ディレクトリの発見 | Proposed Changes > manifest/extensions.go、compiler.go |
| R2 app-name の検証 | Proposed Changes > manifest/extensions.go |
| R3 スキーマと識別子 | Proposed Changes > manifest/extensions.go、compiler.go |
| R4 配布 | Proposed Changes > emitter/template.go、emitter は書き換え後の ID を使う |
| R5 既存動作の維持 | Proposed Changes > compiler.go、digest.go、Verification Plan |
| R6 文書 | Proposed Changes > prompt-manifest-update.md、docs/manual/tt-user-manual.md |
| 任意: `tt prompt tags` | Proposed Changes > cmd/prompt_tags_list.go |

仕様の R3 は、`uses_capabilities` をコンパイル後の識別子で書くとしている。一方、既存の `capability.schema.json` は `uses_capabilities` をケバブケースに限っており、仕様はスキーマの `id` パターンを変えないことも求めている。スキーマを変えずに両立させるため、拡張ファイルの frontmatter では同じアプリの参照をローカルの `id` で書き、コンパイラがスキーマ検証のあとで `{id}.{app-name}` に書き換える。本文の `{{capability:example.billing}}` はスキーマ対象外なので、ドットを含む識別子を解決できるようにする。この扱いは計画の実装判断であり、仕様書は変更しない。

## Proposed Changes

### manifest の拡張発見

#### [NEW] [features/tt/internal/prompt/manifest/extensions.go](features/tt/internal/prompt/manifest/extensions.go)

* **Description**: `extensions` を走査し、拡張エンティティを読む。
* **Technical Design**:

```go
var appNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var extensionKinds = map[string]string{
    "policies": "policy",
    "procedures": "procedure",
    "capabilities": "capability",
    "refs": "skip",
}

// LoadExtensions reads prompts/manifest/extensions.
// A missing directory returns no entities and no errors.
func LoadExtensions(promptsManifestDir string) ([]*Entity, []ValidationError)

// NamespaceExtensions rewrites extension entity IDs after schema validation.
func NamespaceExtensions(entities []*Entity)
```

* **Logic**:
  * `promptsManifestDir` は workspace 上の `prompts/manifest`。`extensions` が無ければ空を返す。
  * 直下のエントリを名前順に見る。ファイル、またはディレクトリでないものはエラー。
  * ディレクトリ名が `appNamePattern` に一致しない、または Windows 予約名（`CON`、`PRN`、`AUX`、`NUL`、`COM1`〜`COM9`、`LPT1`〜`LPT9`。大文字小文字を区別しない）ならエラー。
  * `os.Lstat` でシンボリックリンクまたは Windows のジャンクションならエラー。判定は `pkg/branchpath.IsLink` を使う。
  * アプリディレクトリ直下は `policies`、`procedures`、`capabilities`、`refs` のディレクトリだけを許す。それ以外のファイルやディレクトリはエラー。
  * 各サブディレクトリを `filepath.WalkDir` し、`.md` を `ParseEntity` する。
  * パース後、ファイル名の語幹と `entity.ID` が一致しなければエラー。
  * パースした kind が、置かれたサブディレクトリの期待 kind と違えばエラー。`refs` は `skip`。
  * 各エンティティに、書き換え前のローカル ID と `app-name` を保持する。`Entity` に `ExtensionApp string` と `LocalID string` を足す。`code_content` 由来は空のまま。
  * `NamespaceExtensions` は `ExtensionApp != ""` のエンティティについて、`ID` と `Raw["id"]` を `LocalID + "." + ExtensionApp` にする。
  * 同じアプリの拡張 capability のローカル ID が `uses_capabilities` にあれば、`{id}.{app-name}` に書き換える。`code_content` の ID はそのまま残す。
  * 書き換えはスキーマ検証の後、ID 重複検査と参照検査の前に行う。

#### [MODIFY] [features/tt/internal/prompt/manifest/types.go](features/tt/internal/prompt/manifest/types.go)

* `Entity` に `ExtensionApp` と `LocalID` を追加する。YAML の resolved manifest には出さない（`yaml:"-"`）。

### コンパイルとダイジェスト

#### [MODIFY] [features/tt/internal/prompt/compiler/compiler.go](features/tt/internal/prompt/compiler/compiler.go)

* `ParseAllEntities` の直後に `manifest.LoadExtensions` を呼び、得たエンティティを追加する。
* スキーマ検証の後、ID 重複検査の前に `manifest.NamespaceExtensions` を呼ぶ。
* `extensions` が無い場合、追加処理は何もしない。

#### [MODIFY] [features/tt/internal/prompt/compiler/digest.go](features/tt/internal/prompt/compiler/digest.go)

* `ComputeSourceDigest` は、既存 sources のファイルに加え、`LoadExtensions` が返したファイルの相対パスと内容をハッシュに含める。
* 拡張の読み込みエラーがある場合はダイジェスト計算を失敗させる。配布側が不正な拡張を「変更なし」と扱わないためである。
* `LoadExtensions` はファイルパスを返す必要がある。`LoadExtensions` の結果から `FilePath` を集める。

#### [MODIFY] [features/tt/cmd/prompt_tags_list.go](features/tt/cmd/prompt_tags_list.go)

* `ParseAllEntities` のあと `LoadExtensions` と `NamespaceExtensions` を行い、拡張の taggable エンティティをコンパイル後の識別子で一覧に含める。

### テンプレート参照

#### [MODIFY] [features/tt/internal/prompt/emitter/template.go](features/tt/internal/prompt/emitter/template.go)

* `templateVarRegex` を、ID にドットを含められるようにする。

```go
var templateVarRegex = regexp.MustCompile(`\{\{(\w+):([\w][\w.-]*)\}\}`)
```

* `{{capability:example.billing}}` は既存の `resolveRef` により `.cursor/skills/example.billing/SKILL.md` になる。
* 拡張エンティティの本文に、同じアプリのローカル ID だけの `{{capability:example}}` がある場合は、配布前に `example.billing` へ書き換える。書き換えは `NamespaceExtensions` で本文（`Raw["body"]`）に対して行う。`code_content` の ID と衝突しないよう、同じアプリのローカル ID だけを対象にする。
* `tt prompt instruction` の説明に、拡張の識別子が `{id}.{app-name}` になることを1行足す。

配布側のファイル名は `entity.ID` を使う。ID を書き換えたあとであれば、既存の emitter が `{id}.{app-name}` のパスへ出す。Antigravity の `project-instructions` 改名は ID が完全一致したときだけなので、`project-instructions.billing` には適用されない。

### 文書

#### [MODIFY] [prompts/manifest/code_content/capabilities/prompt-manifest-update.md](prompts/manifest/code_content/capabilities/prompt-manifest-update.md)

* ディレクトリ構成に `extensions/{app-name}/` を足し、配布名が `{id}.{app-name}` であること、`app-name` の規則、既存スキーマを使うことを書く。

#### [MODIFY] [catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/capabilities/prompt-manifest-update.md](catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/capabilities/prompt-manifest-update.md)

* 本体と同じ説明を書く。

#### [MODIFY] [docs/manual/tt-user-manual.md](docs/manual/tt-user-manual.md)

* `prompt` の節に拡張の配置と配布名を書く。このファイルには、以前の文書修正が未コミットで残っている。実装コミットには、拡張の説明だけを足した状態を含める。以前からある無関係な差分は、この機能の説明と分けて扱えない場合は、拡張の説明を足したうえでコミット対象にする。

#### カタログ再生成

* カタログ原本を変えたら、`./scripts/process/build.sh --backend-only` のあと `bin/templatizer` で `catalog/scaffolds/`、`catalog.yaml`、`meta.yaml` を再生成する。コンテンツリリースの push は、この計画では行わない。

### テスト

#### [NEW] [features/tt/internal/prompt/manifest/extensions_test.go](features/tt/internal/prompt/manifest/extensions_test.go)

* `extensions` が無いときは空。
* `billing` と `search` の capability を読み、書き換え後の ID が `example.billing` と `example.search` になる。
* `Billing`、`billing.app`、予約名 `con` を拒否する。
* 未知のサブディレクトリと、アプリディレクトリ直下の `.md` を拒否する。
* `id` とファイル名の不一致を拒否する。
* 同じアプリの `uses_capabilities` が書き換え後に解決できる。存在しない参照は、書き換え後の参照検査で失敗する。

#### [NEW] [features/tt/internal/prompt/compiler/extensions_test.go](features/tt/internal/prompt/compiler/extensions_test.go)

* 拡張ファイルを足すとダイジェストが変わる。
* `extensions` が無い fixture のコンパイルが成功する。

#### [NEW] [features/tt/internal/prompt/emitter/template_extensions_test.go](features/tt/internal/prompt/emitter/template_extensions_test.go)

* `{{capability:example.billing}}` が `.cursor/skills/example.billing/SKILL.md` に解決される。

#### [NEW] [tests/tt/tt_prompt_extensions_test.go](tests/tt/tt_prompt_extensions_test.go)

* `TestPromptExtensions_DeployNames`: 一時ワークスペースに最小の manifest と拡張を置き、ビルド済み `tt` で4ターゲットへ配布する。capability は `{skills}/example.billing/SKILL.md`、Cursor の policy は `.cursor/rules/review.billing.mdc`、Cursor の procedure は `.cursor/skills/sync.billing/SKILL.md`、Antigravity の procedure は `.agent/workflows/sync.billing.md`。スキルの `name` は `example.billing`。
* `TestPromptExtensions_UpdateAndOrphan`: 拡張を変更すると `tt prompt update` が再配布し、ソースを消して再配布すると拡張の配布物だけが消える。
* `TestPromptExtensions_DigestChanges`: 拡張の追加で、変更なしの再配布がスキップされない。
* `TestPromptExtensions_Docs`: 本体とカタログ原本の `prompt-manifest-update.md` に `prompts/manifest/extensions/` と `{id}.{app-name}` がある。

## Step-by-Step Implementation Guide

1. [x] **Red: manifest の単体テスト**
   * `extensions_test.go` を追加し、`./scripts/process/build.sh --backend-only` で失敗を確認する。
2. [x] **manifest の実装**
   * `extensions.go` と `Entity` のフィールドを追加し、単体テストが通るところまで実装する。
   * `git commit -m 'feat(prompt): load extension manifests and namespace their ids'`
3. [x] **Red: コンパイラ、ダイジェスト、テンプレート参照のテスト**
   * compiler と emitter のテストを追加し、失敗を確認する。
4. [x] **コンパイル経路の実装**
   * `compiler.go`、`digest.go`、`template.go`、`prompt_tags_list.go` を更新する。
   * `git commit -m 'feat(prompt): compile and digest extension manifests'`
5. [x] **Red: 統合テスト**
   * `tests/tt/tt_prompt_extensions_test.go` を追加する。実装前は配布先が無いので失敗する。
6. [x] **文書**
   * 本体、カタログ原本、ユーザーマニュアルを更新し、カタログを再生成する。
   * `git commit -m 'docs: describe prompt manifest extensions'`
7. [x] **検証**
   * Verification Plan を実行する。失敗したら直して再実行する。
8. [x] **配布物**
   * 本体の `prompt-manifest-update` を変えたので、`tt prompt update --target all` でエージェント設定へ反映し、生成物をコミットする。

## Verification Plan

### Automated Verification

1. ビルドと単体テスト:
   ```bash
   ./scripts/process/build.sh --backend-only
   ```
2. 拡張マニフェストの統合テスト:
   ```bash
   ./scripts/process/integration_test.sh --categories tt --specify "TestPromptExtensions"
   ```
3. 既存のプロンプト配布:
   ```bash
   ./scripts/process/integration_test.sh --categories tt --specify "TestPromptPaths|TestPromptTemplateRefs|TestPromptTags|TestPromptDeploy"
   ```
4. カタログ文書:
   ```bash
   ./scripts/process/integration_test.sh --categories tt --specify "TestCatalogCodeContentKdbSuite"
   ```

### テスト項目の観点

| 観点 | 項目 |
| --- | --- |
| 正常系 | 複数アプリの発見、ID の書き換え、4ターゲットへの配布 |
| 異常系 | 不正な app-name、id とファイル名の不一致、未知の配置、壊れた参照 |
| 外部連携 | 実ファイルシステム上の配布と orphan 削除 |
| 一貫性 | ダイジェストが拡張の内容を含む |
| 状態遷移 | 追加、変更、削除のあとで配布物が追随する |
| 設定 | `extensions` が無いときは既存 sources だけを使う |
| 副作用 | 拡張を消しても `code_content` の配布物が残る |

セルフレビュー: 上の項目がすべて成功すれば、外部プロセスが置いたマニフェストが発見、検証、名前付け、配布、更新、削除まで一通り動いていると言える。配布先のパスとスキルの `name` を直接見るので、別経路でファイルができただけでは成功しない。

### 総合判定

全テスト成功後、`extensions` が無いコンパイル結果と、拡張を1件置いた配布先を確認し、既存の配布名が変わっていないことを見る。

## Documentation

* `prompts/manifest/code_content/capabilities/prompt-manifest-update.md`
* `catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/capabilities/prompt-manifest-update.md`
* `docs/manual/tt-user-manual.md`
