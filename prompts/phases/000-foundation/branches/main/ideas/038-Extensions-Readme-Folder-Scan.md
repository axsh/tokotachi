---
apiVersion: agent.meta/v1
id: Extensions-Readme-Folder-Scan
kind: idea
title: extensions 直下に README を置き、フォルダだけを読む
status: draft
---

# extensions 直下に README を置き、フォルダだけを読む

## 1. 背景 (Background)

[037-Manifest-Extensions.md](prompts/phases/000-foundation/branches/main/ideas/037-Manifest-Extensions.md) により、`prompts/manifest/extensions/{app-name}/` のマニフェストを配布できるようになった。現行の読み込みは、`extensions` 直下の項目をすべて見る。ディレクトリでない項目はコンパイルエラーにする。

このため、カタログ原本や利用プロジェクトが `prompts/manifest/extensions/README.md` を置くと、`tt prompt compile`、`deploy`、`update` とダイジェスト計算が失敗する。README は配布対象のマニフェストではない。置き場所の説明を残したいだけである。

本仕様は、`extensions` 直下ではフォルダだけを拡張アプリとして読む。直下のファイルは読み飛ばす。これにより `README.md` を置いても、拡張が無い場合やアプリフォルダがある場合のコンパイルと配布は成功する。

仮に決めた事項は次のとおりである。

- `extensions` 直下はフォルダだけを読み、`README.md` を含むファイルは無視する。`backlog:73aba5f1-d1c4-449b-9062-94f0c58808d0`
- 無視するのは `extensions` 直下だけとし、`app-name` 直下の余分なファイルは従来どおりエラーにする。`backlog:ac263fa8-9f6c-401d-93f8-6e0522a706f9`

## 2. 要件 (Requirements)

### 必須要件

#### R1: 直下はフォルダだけを読む

- コンパイラ、ダイジェスト、`tt prompt tags` は、`prompts/manifest/extensions/` の直下にあるディレクトリだけを拡張アプリとして読む。
- 直下のファイルは読み飛ばす。`README.md`、`.gitkeep`、その他のファイル名でも同じである。読み飛ばしたファイルは配布しない。
- 直下のファイルがあることだけを理由に、コンパイル、配布、更新、ダイジェスト計算を失敗させない。
- `extensions` が無い場合の動作は、037 の R5 と同じく従来どおりとする。

#### R2: フォルダの検証は維持する

- 直下のディレクトリに対する 037 の検証は変えない。対象は `app-name` の文字種、Windows 予約名、シンボリックリンクとジャンクション、アプリディレクトリ内の配置である。
- 各 `{app-name}` ディレクトリ直下は、従来どおり `policies`、`procedures`、`capabilities`、`refs` のディレクトリだけを許す。`extensions/billing/notes.md` のような余分なファイルはコンパイルエラーにする。
- ディレクトリである `app-name` の検証を、直下ファイルの無視によって緩めない。

#### R3: README の配置

- カタログ原本 `catalog/originals/axsh/go-standard-project/base/prompts/manifest/extensions/README.md` を置く。
- README には、`extensions/{app-name}/` の配置、`app-name` の規則、配布名 `{id}.{app-name}`、直下のファイルは読み飛ばすことを書く。
- 本リポジトリの `prompts/manifest/extensions/` にも同じ README を置いてよい。マニフェスト本体は置かない。
- README の追加や変更は、配布結果を変えない。ダイジェストは読み込んだ拡張マニフェストだけを対象とし、読み飛ばした README は含めない。

#### R4: 文書

- 本体とカタログ原本の `prompt-manifest-update`、および利用者向けマニュアルに、`extensions` 直下へ README を置けること、読み込み対象はフォルダだけであることを書く。
- カタログ原本を変えた場合は、配布用カタログの再生成を実装計画に含める。

### 任意要件

- なし。

## 3. 実現方針 (Implementation Approach)

- 変更の中心は `features/tt/internal/prompt/manifest/extensions.go` の `LoadExtensions` である。`extensions` 直下の走査で、ディレクトリでない項目はエラーにせず次へ進む。
- ディレクトリである項目だけを、現行どおり `app-name` として検証し、中のマニフェストを読む。
- `compiler.go`、`digest.go`、`prompt_tags_list.go` は `LoadExtensions` の結果を使うので、直下ファイルを無視できれば、README がある状態でも失敗しない。
- 037 の識別子、配布名、スキーマ検証、orphan 削除は変えない。

```
prompts/manifest/extensions/
├── README.md                 # 読み飛ばす。配布しない
└── billing/                  # フォルダだけをアプリとして読む
    └── capabilities/example.md
```

## 4. 検証シナリオ (Verification Scenarios)

1. `prompts/manifest/extensions/README.md` だけを置き、アプリフォルダが無い状態で `tt prompt compile --target cursor` を実行すると成功する。
2. 同じ状態で `tt prompt deploy --target cursor` を実行すると成功し、README 由来の rules や skills は増えない。
3. `extensions/README.md` と `extensions/billing/capabilities/example.md` を置き、`tt prompt deploy --target cursor` を実行すると、`.cursor/skills/example.billing/SKILL.md` ができる。
4. `extensions/notes.txt` を置いても、コンパイルは成功する。
5. `extensions/billing/notes.md` を置くと、コンパイルは失敗する。
6. カタログ原本の `prompts/manifest/extensions/README.md` が存在し、本文にフォルダだけを読むことが書かれている。

## 5. テスト項目 (Testing for the Requirements)

実装前に以下のテストを追加し、変更前の状態で失敗することを確認する。

| 要件 | テスト | 確認内容 |
| --- | --- | --- |
| R1 | `features/tt/internal/prompt/manifest` の単体テスト | `extensions/README.md` だけがあるとき、エンティティは空でエラーも無い |
| R1 | `features/tt/internal/prompt/compiler` の単体テスト | README がある fixture でコンパイルが成功する。README を足してもダイジェストは変わらない |
| R1、R3 | `tests/tt/tt_prompt_extensions_test.go` | README がある状態で deploy が成功し、README 由来の配布物は無い。アプリフォルダがあるときは従来どおり `{id}.{app-name}` に出る |
| R2 | 既存の拡張単体テスト | 不正な `app-name`、`billing/notes.md`、id とファイル名の不一致は、README があっても拒否する |
| R4 | `tests/tt/tt_prompt_extensions_test.go` の文書確認 | 本体、カタログ原本、マニュアルに、直下の README を置けることとフォルダだけを読むことが書かれている |

### ビルド・全体検証

1. ビルドと単体テスト:
   ```bash
   scripts/process/build.sh --backend-only
   ```
2. 拡張マニフェストの統合テスト:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestPromptExtensions"
   ```
3. 既存のプロンプト配布のリグレッション:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestPromptTemplateRefs|TestPromptTags|TestPromptDeploy"
   ```
4. カタログ文書のリグレッション:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestCatalogCodeContentKdbSuite"
   ```
