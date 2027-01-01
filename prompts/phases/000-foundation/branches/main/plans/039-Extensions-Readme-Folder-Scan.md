# 039-Extensions-Readme-Folder-Scan

> **Source Specification**: [prompts/phases/000-foundation/branches/main/ideas/038-Extensions-Readme-Folder-Scan.md](prompts/phases/000-foundation/branches/main/ideas/038-Extensions-Readme-Folder-Scan.md)

## Goal Description

`prompts/manifest/extensions/` の直下ではフォルダだけを拡張アプリとして読む。`README.md` などの直下ファイルは読み飛ばし、配布しない。アプリフォルダの検証と配布名 `{id}.{app-name}` は 037 のままにする。カタログ原本と本リポジトリに README を置き、文書にも直下ファイルを読み飛ばすことを書く。

## User Review Required

None.

## Requirement Traceability

| Requirement (from Spec) | Implementation Point (Section/File) |
| :--- | :--- |
| R1 直下はフォルダだけを読む | Proposed Changes > manifest/extensions.go、compiler と digest は LoadExtensions の結果を使う |
| R2 フォルダの検証は維持する | Proposed Changes > manifest/extensions.go のディレクトリ検証、既存単体テスト |
| R3 README の配置 | Proposed Changes > extensions/README.md、digest は読み込んだマニフェストだけを含める |
| R4 文書 | Proposed Changes > prompt-manifest-update.md、docs/manual/tt-user-manual.md、カタログ再生成 |

## Proposed Changes

### テスト

#### [MODIFY] [features/tt/internal/prompt/manifest/extensions_test.go](features/tt/internal/prompt/manifest/extensions_test.go)

* `TestLoadExtensions_IgnoresRootFiles`: `extensions/README.md` だけがあるとき、エンティティは空でエラーも無い。
* `TestLoadExtensions_RootFilesDoNotHideApps`: `README.md` と `billing/capabilities/example.md` があるとき、書き換え後の ID は `example.billing` になる。
* 既存の `billing/notes.md`、不正な `app-name`、id 不一致の拒否は残す。README がある状態でも `notes.md` を拒否することを追加で確かめる。

#### [MODIFY] [features/tt/internal/prompt/compiler/extensions_test.go](features/tt/internal/prompt/compiler/extensions_test.go)

* `TestCompile_ReadmeOnlySucceeds`: testdata をコピーし、`extensions/README.md` を置いてコンパイルが成功する。
* `TestComputeSourceDigest_ReadmeDoesNotChangeDigest`: README を足してもダイジェストが変わらない。

#### [MODIFY] [tests/tt/tt_prompt_extensions_test.go](tests/tt/tt_prompt_extensions_test.go)

* `TestPromptExtensions_ReadmeIgnored`: README だけのワークスペースで `tt prompt deploy --target cursor` が成功し、README 由来の skills や rules は増えない。README と `billing` の capability があるときは `.cursor/skills/example.billing/SKILL.md` ができる。
* `TestPromptExtensions_Docs`: 本体、カタログ原本、マニュアルに、直下の README を置けることとフォルダだけを読むことが書かれている。カタログ原本の `extensions/README.md` が存在し、フォルダだけを読むことが書かれている。

### manifest の直下走査

#### [MODIFY] [features/tt/internal/prompt/manifest/extensions.go](features/tt/internal/prompt/manifest/extensions.go)

* **Description**: `LoadExtensions` が `extensions` 直下のファイルを読み飛ばす。
* **Logic**:
  * `os.Lstat` のあと、ディレクトリでなく、かつリンクでもない項目は `continue` する。エラーにしない。
  * リンクまたはジャンクションは、従来どおりエラーにする。ディレクトリである `app-name` の文字種、予約名、内部配置の検証は変えない。
  * `loadExtensionApp` は変えない。`billing/notes.md` は引き続きエラーである。

```go
if branchpath.IsLink(appInfo) {
    errors = append(errors, ValidationError{File: appPath, Message: "extension app entry must be a real directory"})
    continue
}
if !appInfo.IsDir() {
    continue
}
```

`compiler.go`、`digest.go`、`cmd/prompt_tags_list.go` は `LoadExtensions` の結果だけを使う。README はエンティティに入らないので、ダイジェストにも配布物にも入らない。これらのファイルは、直下ファイル無視が効いていることをテストで確認できれば、追加変更はしない。

### README と文書

#### [NEW] [catalog/originals/axsh/go-standard-project/base/prompts/manifest/extensions/README.md](catalog/originals/axsh/go-standard-project/base/prompts/manifest/extensions/README.md)

* 配置、`app-name` の規則、配布名 `{id}.{app-name}`、直下のファイルは読み飛ばすことを日本語で書く。マニフェスト本体は置かない。

#### [NEW] [prompts/manifest/extensions/README.md](prompts/manifest/extensions/README.md)

* カタログ原本と同じ説明を書く。

#### [MODIFY] [prompts/manifest/code_content/capabilities/prompt-manifest-update.md](prompts/manifest/code_content/capabilities/prompt-manifest-update.md)

* `extensions` 直下に README を置けること、読み込み対象はフォルダだけであることを足す。

#### [MODIFY] [catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/capabilities/prompt-manifest-update.md](catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/capabilities/prompt-manifest-update.md)

* 本体と同じ説明を書く。

#### [MODIFY] [docs/manual/tt-user-manual.md](docs/manual/tt-user-manual.md)

* `prompt` の節に、直下の README を置けることと、読み込み対象はフォルダだけであることを書く。

#### カタログ再生成

* カタログ原本を変えたら、`./scripts/process/build.sh --backend-only` のあと `bin/templatizer` で `catalog/scaffolds/`、`catalog.yaml`、`meta.yaml` を再生成する。無関係な原本の未コミット差分は再生成に含めない。

## Step-by-Step Implementation Guide

1. [ ] **Red: 直下ファイル無視の単体テスト**
   * `extensions_test.go` と compiler のテストを追加し、`./scripts/process/build.sh --backend-only` で失敗を確認する。
2. [ ] **直下走査の実装**
   * `extensions.go` を直し、単体テストが通るところまで実装する。
   * `git commit -m 'fix(prompt): ignore files directly under manifest extensions'`
3. [ ] **Red: 統合テストと README**
   * 統合テストを追加する。README 配置と文書更新の前は、文書確認が失敗する。
4. [ ] **README と文書**
   * README、本体、カタログ原本、マニュアルを更新し、カタログを再生成する。
   * `git commit -m 'docs: allow README under prompt manifest extensions'`
5. [ ] **検証**
   * Verification Plan を実行する。失敗したら直して再実行する。
6. [ ] **配布物**
   * 本体の `prompt-manifest-update` を変えたので、`tt prompt update --target all` でエージェント設定へ反映し、生成物をコミットする。

## Verification Plan

### Automated Verification

1. ビルドと単体テスト:
   ```bash
   ./scripts/process/build.sh
   ```
2. 拡張マニフェストの統合テスト:
   ```bash
   ./scripts/process/integration_test.sh --categories tt --specify "TestPromptExtensions"
   ```
3. 既存のプロンプト配布:
   ```bash
   ./scripts/process/integration_test.sh --categories tt --specify "TestPromptTemplateRefs|TestPromptTags|TestPromptDeploy"
   ```
4. カタログ文書:
   ```bash
   ./scripts/process/integration_test.sh --categories tt --specify "TestCatalogCodeContentKdbSuite"
   ```

GUI は無いので、画面の E2E は行わない。配布結果は `tests/tt` の統合テストで確認する。

### テスト項目の観点

| 観点 | 項目 |
| --- | --- |
| 正常系 | README だけ、README とアプリフォルダ、notes.txt を置いてもコンパイルと配布が成功する |
| 異常系 | `billing/notes.md`、不正な `app-name` は README があっても失敗する |
| 外部連携 | 実ファイルシステム上の deploy で README 由来の配布物が無い |
| 一貫性 | README の追加でダイジェストが変わらない |
| 状態遷移 | README を置いたあとでも拡張 capability の配布名は `example.billing` のまま |
| 設定 | `extensions` が無い既存コンパイルは変わらない |
| 副作用 | README は skills や rules に出ない |

セルフレビュー: 上の項目がすべて成功すれば、README を置いても拡張の発見と配布が続き、アプリ配下の誤りは見逃さないと言える。配布先パスと、README 名のスキルが無いことを直接見るので、読み飛ばし以外の経路では成功しない。

### 総合判定

全テスト成功後、README がある fixture のコンパイル結果と、カタログ原本の README を確認し、既存の配布名が変わっていないことを見る。

## Documentation

* `prompts/manifest/extensions/README.md`
* `catalog/originals/axsh/go-standard-project/base/prompts/manifest/extensions/README.md`
* `prompts/manifest/code_content/capabilities/prompt-manifest-update.md`
* `catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/capabilities/prompt-manifest-update.md`
* `docs/manual/tt-user-manual.md`
