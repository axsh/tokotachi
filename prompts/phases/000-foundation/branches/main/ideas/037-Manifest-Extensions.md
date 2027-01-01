---
apiVersion: agent.meta/v1
id: Manifest-Extensions
kind: idea
title: 外部プロセスのマニフェストを extensions から配布する
status: draft
---

# 外部プロセスのマニフェストを extensions から配布する

## 1. 背景 (Background)

`tt prompt compile`、`tt prompt deploy`、`tt prompt update` は、`prompts/manifest/project.yaml` に書かれた固定の glob だけを読む。対象は `code_content` の policies、procedures、capabilities、refs、`safety`、`targets` である。スキーマは `prompts/manifest/schemas` にあり、この配置は今後も使う。

このため、Tokotachi ではない外部プロセスが自分の capability を置き、エージェントへ配布させたい場合でも、`code_content` を直接編集しない限り配布対象に入らない。`project.yaml` の sources をプロセスごとに書き足す運用は、外部プロセスが自分のフォルダだけを管理する使い方と合わない。

本仕様は、`prompts/manifest/extensions/{app-name}/` に置いたマニフェストを、`code_content` と同じ種類のファイルとして読み、既存のスキーマで検証し、エージェント設定へ配布できるようにする。既存の `code_content`、`safety`、`schemas`、`targets` の配置と配布結果は変えない。

仮に決めた事項は次のとおりである。

- 置き場所のディレクトリ名は `extensions` とする。`backlog:aeb352d2-998d-451b-910a-2ca65fc54bc4`
- 配布名は `{id}.{app-name}` とし、スキルは既存と同じ `{名前}/SKILL.md` に置く。`backlog:2719358d-0e2a-4327-a1ff-a248e0fe93d9`
- `app-name` の文字種を制限する。`backlog:fb042b44-c123-4f1f-8dc3-d5d4def8a2dd`
- ソースの frontmatter `id` はケバブケースのままにし、`app-name` はコンパイル後の識別子に付ける。`backlog:1e09ce6f-0c2b-40f8-b081-c8054a60898f`

## 2. 要件 (Requirements)

### 必須要件

#### R1: 拡張ディレクトリの発見

- コンパイラは `prompts/manifest/extensions/` の直下にあるディレクトリをすべて調べる。`project.yaml` への追記は不要である。
- `extensions` が無い場合は、拡張が1件も無いものとして従来どおり処理する。
- 各 `{app-name}` ディレクトリは、`code_content` と同じサブディレクトリだけを持つ。対象は `policies`、`procedures`、`capabilities`、`refs` である。無いサブディレクトリは空として扱う。
- 各サブディレクトリ以下の `**/*.md` を、対応する kind のソースとして読む。`refs` のファイルは `kind: skip` であり、配布しない。
- `extensions` 直下のファイル、`app-name` ディレクトリ直下のマニフェストではない項目、および上記以外のサブディレクトリはコンパイルエラーにする。
- `safety`、`schemas`、`targets` は拡張側に置けない。これらは従来どおり `prompts/manifest` 直下だけを使う。

#### R2: app-name の検証

- `app-name` は `^[a-z0-9]+(-[a-z0-9]+)*$` に一致するディレクトリ名だけを受け入れる。
- 一致しない名前、および Windows の予約名はコンパイルエラーにする。予約名の判定は大文字小文字を区別しない。
- シンボリックリンクまたはジャンクションである `app-name` ディレクトリはコンパイルエラーにする。

#### R3: スキーマと識別子

- 拡張ファイルは、`prompts/manifest/schemas` の既存スキーマで検証する。拡張専用のスキーマは追加しない。
- 拡張ファイルの frontmatter `id` は、そのファイル名から拡張子 `.md` を除いた語幹と一致しなければならない。一致しない場合はコンパイルエラーにする。
- ソースの `id` は既存スキーマどおりケバブケースのままとする。スキーマの `id` パターンは変えない。
- コンパイル後の識別子は `{id}.{app-name}` とする。例: `extensions/billing/capabilities/example.md` の `id: example` は、識別子 `example.billing` になる。
- 同じコンパイル結果の中で、拡張後の識別子が重複した場合はコンパイルエラーにする。`code_content` の識別子にドットは含まれないため、既存の識別子とは衝突しない。
- 拡張ファイル内の `uses_capabilities`、および本文の `{{capability:...}}`、`{{policy:...}}`、`{{procedure:...}}` は、参照先が同じ `app-name` の拡張である場合、コンパイル後の識別子 `{id}.{app-name}` で書く。`code_content` の識別子への参照はそのまま書く。
- `code_content` のファイルが拡張の識別子を参照することは許可する。参照先が存在しない場合は、既存と同じくコンパイルエラーにする。

#### R4: 配布

- 拡張の capability は、各ターゲットの skills ディレクトリへ、`{id}.{app-name}/SKILL.md` として配布する。スキル frontmatter の `name` も `{id}.{app-name}` とする。
- procedure をスキルとして出すターゲット（Cursor、Codex、Claude Code）では、拡張の procedure も `{id}.{app-name}/SKILL.md` として配布する。
- Antigravity では、拡張の procedure を `{workflows}/{id}.{app-name}.md` として配布する。
- 拡張の policy は、各ターゲットの rules ディレクトリへ `{id}.{app-name}` にターゲットの拡張子を付けて配布する。Cursor は `.mdc`、それ以外は `.md` である。Antigravity の `project-instructions` を `instructions.md` に改名する既存規則は、`code_content` のその policy にだけ適用し、拡張の policy には適用しない。
- テンプレート参照 `{{capability:example.billing}}` は、そのターゲットでの配布先パスに解決する。
- capability の `bundle` は、配布先スキルディレクトリ `{id}.{app-name}/` を基準に、既存と同じ規則でコピーする。
- タグ選択、`--tags`、`--tag-refs`、ダイジェスト、orphan 削除は、拡張ファイルにも適用する。拡張ファイルの内容またはパスが変わるとダイジェストが変わる。
- `tt prompt update` は、`prompts/manifest` 以下の変更として拡張の追加、変更、削除を検知する。
- 拡張のソースを削除して再配布すると、対応する配布物は orphan として削除される。`code_content` 由来の配布物は残る。

#### R5: 既存動作の維持

- `extensions` が無いリポジトリでは、コンパイル、配布、更新の結果が現行と同じである。
- `code_content`、`safety`、`targets` の読み込み順、検証、配布パスは変えない。
- `project.yaml` の sources に拡張用の glob を書かなくても、拡張は読み込まれる。

#### R6: 文書

- `tt prompt` の利用者向け説明に、`prompts/manifest/extensions/{app-name}/` の配置、`app-name` の規則、配布名を書く。
- 本体と、カタログ原本 `catalog/originals/axsh/go-standard-project/base` の `prompt-manifest-update` に同じ配置を書く。カタログ側の文書を変えた場合は、配布用カタログの再生成が必要であることを実装計画に含める。
- 本リポジトリの `prompts/manifest/extensions/` には、外部プロセスが置くまでマニフェストを追加しない。ディレクトリを追跡する必要がある場合だけ `.gitkeep` を置く。

### 任意要件

- `tt prompt tags` の一覧に、拡張由来のエンティティをコンパイル後の識別子で含める。

## 3. 実現方針 (Implementation Approach)

- 発見と名前の付け替えは、`features/tt/internal/prompt/compiler` と `features/tt/internal/prompt/manifest` で行う。`project.yaml` の固定 sources を読んだあと、`extensions` を走査してエンティティを追加する。
- 走査で得たファイルは、既存の `ParseEntity` とスキーマ検証を通す。検証の前に、ファイルパスから `app-name` と語幹を取り、frontmatter `id` との一致を確認する。
- 検証後、拡張エンティティの `ID`、`Raw["id"]`、および同じアプリ内参照を `{id}.{app-name}` に書き換える。識別子の重複検査と参照検査は、書き換え後の識別子で行う。
- ダイジェスト計算は、`project.yaml` の sources に加えて、発見した拡張ファイルの相対パスと内容をハッシュに含める。
- 配布側は、書き換え後の識別子を既存のファイル名規則に渡すだけで、拡張用の別パス規則は作らない。
- 単体テストは `features/tt/internal/prompt/` に置き、配布結果は `tests/tt/` の統合テストで確認する。

```
prompts/manifest/
├── code_content/          # 既存。配布名は id のまま
├── safety/
├── schemas/               # 拡張ファイルもここで検証する
├── targets/
└── extensions/
    └── billing/
        ├── capabilities/example.md   # id: example → 配布名 example.billing
        ├── policies/
        ├── procedures/
        └── refs/
```

## 4. 検証シナリオ (Verification Scenarios)

1. `extensions` が無い状態で `tt prompt compile --target cursor` を実行し、現行と同じく成功する。
2. `prompts/manifest/extensions/billing/capabilities/example.md` を置き、frontmatter を `kind: capability`、`id: example` にする。`tt prompt deploy --target cursor` を実行すると、`.cursor/skills/example.billing/SKILL.md` ができ、その `name` は `example.billing` である。`.cursor/skills/example/SKILL.md` は増えない。
3. 同じファイルを Antigravity、Codex、Claude Code へ配布すると、それぞれの skills ディレクトリに `example.billing/SKILL.md` ができる。
4. `extensions/billing/policies/review.md` と `extensions/billing/procedures/sync.md` を置く。Cursor では `.cursor/rules/review.billing.mdc` と `.cursor/skills/sync.billing/SKILL.md` ができる。Antigravity では procedure が `.agent/workflows/sync.billing.md` になる。
5. `extensions/billing/capabilities/example.md` の `id` を `other` にすると、コンパイルが失敗する。
6. `app-name` を `Billing` または `billing.app` にすると、コンパイルが失敗する。
7. `extensions/billing/notes.md` を置くと、コンパイルが失敗する。
8. 拡張の capability を削除して再配布すると、`example.billing` のスキルディレクトリが消え、既存の `code_content` のスキルは残る。
9. 拡張ファイルを変更したあと `tt prompt update --target cursor` を実行すると、変更が配布される。
10. 拡張の capability が `uses_capabilities: [portable-file-references]` を持ち、本文に `{{capability:portable-file-references}}` を含む場合、既存 capability への参照として解決される。

## 5. テスト項目 (Testing for the Requirements)

実装前に以下のテストを追加し、変更前の状態で失敗することを確認する。

| 要件 | テスト | 確認内容 |
| --- | --- | --- |
| R1、R2、R5 | `features/tt/internal/prompt/compiler` の単体テスト | `extensions` が無い場合は現行と同じ。複数の `app-name` を読む。不正な `app-name`、未知のサブディレクトリ、直下の余分なファイルを拒否する |
| R3 | `features/tt/internal/prompt/manifest` の単体テスト | 既存スキーマで検証する。`id` とファイル名の不一致、書き換え後の識別子重複、存在しない参照を拒否する。同じアプリ内の参照と `code_content` への参照は通る |
| R4 | `tests/tt/tt_prompt_extensions_test.go` の `TestPromptExtensions_DeployNames` | Cursor、Antigravity、Codex、Claude Code で、capability、procedure、policy が `{id}.{app-name}` の配布先に出る。テンプレート参照が配布先パスに解決される |
| R4 | 同ファイルの `TestPromptExtensions_UpdateAndOrphan` | 拡張の変更が `tt prompt update` で配布され、ソース削除後の再配布で拡張の配布物だけが消える |
| R4 | 同ファイルの `TestPromptExtensions_DigestChanges` | 拡張ファイルの追加または内容変更でダイジェストが変わる |
| R5 | `tests/tt` の既存テスト `TestPromptPaths_BackwardCompatible`、`TestPromptTemplateRefs_CursorDeployResolves`、`TestPromptTags_DefaultBaselineSelectsUntagged` | `extensions` が無い既存のコンパイル、配布、タグ選択が変わらない |
| R6 | `tests/tt/tt_prompt_extensions_test.go` の `TestPromptExtensions_Docs` | 本体とカタログ原本の手順書に `prompts/manifest/extensions/` と配布名 `{id}.{app-name}` が書かれている |

### ビルド・全体検証

1. ビルドと単体テスト:
   ```bash
   scripts/process/build.sh --backend-only
   ```
2. 拡張マニフェストの新規統合テスト:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestPromptExtensions"
   ```
3. 既存のプロンプト配布のリグレッション:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestPromptPaths|TestPromptTemplateRefs|TestPromptTags|TestPromptDeploy"
   ```
4. カタログ文書のリグレッション:
   ```bash
   scripts/process/integration_test.sh --categories tt --specify "TestCatalogCodeContentKdbSuite"
   ```
