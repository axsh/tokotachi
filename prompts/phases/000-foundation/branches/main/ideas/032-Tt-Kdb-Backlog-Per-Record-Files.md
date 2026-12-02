---
apiVersion: agent.meta/v1
id: Tt-Kdb-Backlog-Per-Record-Files
kind: idea
title: backlog corpus をレコード単位ファイルにし、uuid を識別子、ファイル名にユニーク制約を持たせる
status: draft
---

# backlog corpus をレコード単位ファイルにし、uuid を識別子、ファイル名にユニーク制約を持たせる

## 背景 (Background)

`tt kdb backlog` の corpus（Git で共有する正本）は、現在、複数レコードを 1 つの JSON 配列にまとめた
チャンクファイル（`shared/kdb/backlog/corpus/items/chunk-NNNN.json`、1 ファイル 100 件）と、
全チャンクの件数・sha256・全体の `content_hash` を列挙する `manifest.json` で構成されている。

この構成は、複数の作業ブランチやクローンが別々に backlog を足したときに、Git のマージで衝突しやすい。

1. 複数レコードが 1 つのファイルにまとまっている。別々のレコードを足しただけでも、同じファイルの
   近い行が両側で変わるため、Git が自動で統合できず、テキスト衝突になる。
2. レコードは `(phase, branch, local_id)` の昇順で並べてチャンクに詰められる。途中に差し込まれた
   レコードがあると、後続のレコードがチャンクをまたいで押し出され、変更が広範囲に及ぶ。
3. `manifest.json` に、全チャンクの sha256、全体の `content_hash`、`generated_at` が入っている。
   どのレコードを足しても必ず書き換わるため、2 人が別々のレコードを足すと `manifest.json` が必ず衝突する。
4. 衝突したチャンクは、人が JSON の配列を手で統合しても sha256 と `content_hash` が合わなくなり、
   解決の手がかりが乏しい。

レコード間には順序の意味が無い。表示の都合で日付順に並べれば足りる。したがって、衝突を避けるための
最も素直な形は、1 レコードを 1 ファイルにし、ファイルの中で uuid によってレコードを特定することである。

### 識別子の整理（本仕様の前提）

backlog には、役割の異なる識別子が 3 種類ある。混同すると衝突の扱いを誤るため、ここで区別する。

| 識別子 | 所在 | 役割 | ファイルに保存するか |
| :--- | :--- | :--- | :--- |
| テーブルの主キー `(phase, branch, local_id)` | SQLite の `items` テーブルの中だけ | DB 内でレコードを一意に指す位置情報。`local_id` は DB 内の連番 | **保存しない**（`local_id` を含む主キーは、dump、merge、corpus、`data/items.json` のいずれにも入れない） |
| `uuid` | DB とファイルの両方 | レコードの識別子。作成時に 1 度だけ発行し、変えない。ファイル、dump、merge で同一性を判断する | 保存する。ファイルの主キー |
| `file_name` | DB とファイルの両方 | 人が読むための名前。corpus 内で大文字小文字を区別せず一意。変更できる | 保存する |

テーブルの主キーは、DB の中だけで重複しないための仕組みである。ファイルには保存しないため、
複数のクローンが同じ `local_id` を別々に作っても、ファイルの衝突にはならない。
取り込み（restore）の際に、テーブルの主キーは DB 側で改めて振り直す。

`phase` と `branch` は、テーブルの主キーの構成要素でもある。取り込み時に振り直す先（どの phase と branch の
連番に入れるか）を決めるために、ファイルの属性として残す。この扱いは確認事項 `Q1` で確定する。

なお、これまで backlog のレコードにはファイル名という概念が無かった。既存のレコードについては、
ファイル名の既定値として uuid を使う（R5）。

関連: [029 実装計画 Tt-Kdb-Backlog](../plans/029-Tt-Kdb-Backlog.md)、
[028-Tt-Kdb-Registry-Shared-Defaults.md](028-Tt-Kdb-Registry-Shared-Defaults.md)

### 仮の決定・確認事項

本仕様で仮に決めた事項、または確認が必要な事項は、次の backlog 項目にしてある。答えによって該当の要件を直す。

| 項目 | 関連する要件 |
| :--- | :--- |
| `backlog:eeb04763-4900-421c-90dd-ef3473fbb243`（file_name の文字種・長さ・大文字小文字の扱い） | R3 |
| `backlog:3824560e-f931-4ef4-b3a2-a8fb1e26ae7a`（add で file_name を必須にするか） | R4 |
| `backlog:5316cfe5-0771-42ab-9cd5-9d15eea432fb`（論理キー衝突時の自動再採番） | 本方針により不要。R9 で置き換えた（backlog 側は未決着のまま残す） |

---

## 要件 (Requirements)

### 必須要件

#### R1: corpus はレコード単位のファイルにし、`local_id` を含めない

- 1 レコードを 1 ファイル `corpus/items/<file_name>.json` に保存する。チャンクファイル
  （`chunk-NNNN.json`）は新しい形式では作らない。
- ファイルの内容は、レコード 1 件を表す JSON オブジェクト 1 つ（配列ではない）とする。
  含める項目は、既存の列から `local_id` を除き、`file_name` を加えたものとする。
  順序は `phase`、`branch`、`file_name`、`slug`、`title`、… の既存の列順とし、
  `uuid` は末尾に置く。
- ファイルに `local_id` を書かない。dump（tmp）と `data/items.json` も同じく `local_id` を含めない。
- 整形（インデント 2、UTF-8、LF 改行、末尾改行）は、現在の `CanonicalArrayBytes` と同じ規則に揃え、
  同じ内容なら同じバイト列になるようにする。
- `items/` は平らなディレクトリとする（phase や branch ごとにサブディレクトリを切らない）。
  ファイル名の一意性は corpus 全体で判定する。
- 内容が変わらないレコードのファイルは書き直さない（更新時刻を動かさず、不要な Git 差分を出さない）。
- `items/` 配下で、どのレコードにも対応しない `*.json` は、`pack` が削除する。

#### R2: DB のスキーマに `file_name` 列とユニーク制約を加える

- SQLite の `items` テーブルは、主キー `(phase, branch, local_id)` をそのまま保つ。
  これは DB 内の位置情報であり、ファイルには出さない（R9）。
- `file_name TEXT NOT NULL` を加え、`CREATE UNIQUE INDEX items_file_name ON items(file_name COLLATE NOCASE)` により、
  大文字小文字を区別しない一意性を DB が強制する。大文字小文字を区別しない理由は、Windows と macOS の既定の
  ファイルシステムでは `A.json` と `a.json` が同じファイルになるためである。
- 既存の `uuid` のユニーク索引は維持する。uuid は DB とファイルの両方で、レコードの同一性を表す。
- 既存の SQLite キャッシュ（`file_name` 列が無い DB）を開いたときは、列を追加し、R5 の規則で
  埋めたうえでユニーク索引を作る。キャッシュは corpus から再構築できる派生物であり、
  この移行で利用者の操作は要らない。

#### R3: `file_name` の規則（仮）

- 使える文字は ASCII の英数字、ドット、アンダースコア、ハイフン（`[A-Za-z0-9._-]`）とする。
- 長さは 1 から 128 文字（`.json` を除く）とする。内容を表す名前を許すため、現在の名前より長いことを
  受け入れる。目安は 80 文字程度までとし、128 文字は超えられない上限とする。
- 先頭を `.` にしない。末尾を `.` にしない。Windows の予約名（`CON`、`PRN`、`AUX`、`NUL`、
  `COM1` から `COM9`、`LPT1` から `LPT9`。大文字小文字無視、拡張子付きも含む）は使えない。
- 一意性の判定は大文字小文字を区別しない（R2）。
- 規則に反する名前は、add や update の時点で使い方の誤り（終了コード 2）として拒否する。
- 詳細は backlog 項目 `backlog:eeb04763-4900-421c-90dd-ef3473fbb243` の答えで確定する。

#### R4: CLI は uuid で対象を指定でき、`file_name` を扱えるようにする

- `add` に `--file-name NAME` を加え、必須とする。省略時に、title や uuid から名前を自動で作らない。
  これは、追加する担当者が内容を見て名前を考えることを促すためである。
  確定は `backlog:3824560e-f931-4ef4-b3a2-a8fb1e26ae7a` の答えによる。
- 指定した `file_name` が既存のレコードと重なる（大文字小文字を無視して一致する）ときは、
  レコードを作らず、終了コード 1 の失敗 JSON を返す。失敗 JSON には、衝突の理由、衝突した既存レコードの
  `file_name`・`uuid`・`title`、およびファイル名を考え直すよう促す文言を含める。
  機械的に連番を付けて回避する挙動は取らない。
- `update` に `--file-name NAME` を加え、既存レコードの名前を変えられるようにする。変更後の名前は
  R3 と一意性の対象とする。名前を変えた次の `pack` で、古いファイルは削除され、新しいファイルが作られる。
- `get` に `--file-name NAME` を加え、名前でレコードを取得できるようにする（名前の重なりの確認用）。
- `update` と `resolve` は、対象を `--uuid UUID` でも指定できるようにする（`get` と同じ）。
  `--id NNN` は DB 内の連番による指定であり、R9 のとおり取り込みのたびに変わりうるため、
  文書やスキルでの参照には使わない。参照は `backlog:<uuid>` とする。
- `list --match` の検索対象に `file_name` を加える（現在は title、problem、slug）。

#### R5: `file_name` を持たない既存レコードの扱い

- `file_name` を持たないレコード（旧形式のチャンクのレコード、旧 Markdown の取り込み、
  `file_name` 列が無い旧 DB）は、`file_name` を `uuid` とする。
  uuid は重複しないため、一意性の規則を自動的に満たす。
  これは、「これまでファイル名が無かったため、ファイル名を主キー（ここでは uuid）にしてよい」という方針による。
- 移行後のレコードは、`update --file-name` で内容に合う名前へ変えてよい。
- 旧 Markdown の取り込み（`import-md`）で作るレコードも、同じ規則で `file_name` を uuid とする。

#### R6: corpus の構造は、別々のレコードを足しても衝突しないようにする

- `manifest.json` は、形式の目印だけの固定内容にする。新形式では
  `{"kdb": "backlog", "format_version": 2}` とし、レコード数、sha256、`content_hash`、
  `generated_at`、`chunk_size`、チャンク一覧を持たない。これにより、レコードの追加や更新で
  `manifest.json` は書き換わらない。
- `content_hash` は、Git に保存せず、必要なときに corpus ディレクトリや DB の内容から計算する。
  定義は「`file_name` を大文字小文字無視で昇順に並べ、各レコードについて
  `<file_name>\n<レコードファイル相当のバイト列の sha256（CRLF を LF に畳む）>\n` を連結した文字列の
  SHA-256」とする。`status` の `corpus_hash` と `db_hash` は、この同じ定義で計算して比較する。
  `local_id` は定義に入らない（R9）。
- 新形式の corpus の読み込み（`unpack`、`status`）は、レコードファイルの個別の整合だけを検証する。
  検証の内容は、JSON として読めること、`file_name` がファイル名と一致すること、R3 の規則に合うこと、
  `file_name` と `uuid` が corpus 内で重ならないことである。
- 旧形式（`format_version: 1`、チャンクと `content_hash` を持つ manifest）の corpus も、
  読み込みだけは引き続きできる。旧形式の `local_id` は読み捨て、R5 の規則で `file_name` を補う。
  次に `pack` したときに新形式で書き出し、`chunk-NNNN.json` をすべて削除し、`manifest.json` を新形式に
  書き換える。この移行は 1 回の `pack` で完結させ、人の手作業を要しない。

#### R7: レコードの並びは日付順にする

- レコード間の順序に意味を持たせない。ファイルの並びは `file_name` の名前順で、保存順に意味は無い。
- 一覧や出力の既定の並びは、`created_at` の昇順とし、同じ日のレコードは `file_name`
  （大文字小文字無視）の昇順で決める。`list` の既定の並び、`dump` の出力、`unpack` が書き出す
  `data/items.json` に適用する。
- `list --sort` に `file_name` を加える。既存の `local_id`、`updated_at`、`created_at`、`state`、
  `title` はそのまま使える。

#### R8: `merge`・`distill` は uuid で同一性を判断し、`file_name` のユニーク制約を検証する

- `merge` は、レコードの同一性を `uuid` で判断する。同じ uuid で内容が同じなら 1 件にまとめ、
  同じ uuid で内容が違えば競合として報告する（既存の `--prefer tmp|data` で解決できる）。
- 異なる uuid のレコードが同じ `file_name`（大文字小文字無視）を持つときは、`file_name` の競合として
  報告し、取り込まない。報告には、双方の `uuid`・`title`・`file_name` を含め、どちらかのレコードの
  `update --file-name` で名前を変えるよう案内する。
- 同じ uuid で `file_name` だけが異なるレコードが 2 ファイル存在する場合（一方が名前を変え、他方が
  古い名前のまま更新された場合など）は、uuid の重複として報告する。どちらを残すかは人が決める。
- `distill` の検証項目に、`file_name` の空・形式違反・重複（大文字小文字無視）を加える。
  既存の uuid の重複検査は維持する。
- `merge` の論理キー `(phase, branch, local_id)` による衝突判定は廃止する。ファイルと dump には
  `local_id` が無いため、判定の材料にならない。

#### R9: テーブルの主キー（`local_id`）は DB 内だけで持ち、取り込み時に振り直す

- `local_id` は、ファイル、dump、`data/items.json`、corpus のいずれにも保存しない。
- `restore`（`merge` の後の取り込みを含む）は、DB の全件を入れ替える際に、テーブルの主キーを
  次の規則で振り直す。
  1. `phase` と `branch` の組ごとに、レコードを `created_at` の昇順、同じ日は `uuid` の昇順で並べる。
  2. その順に `000`、`001`、… と `local_id` を割り当てる。
- 振り直しは決定的である。同じ corpus から取り込めば、同じ `local_id` になる。
- `local_id` は、取り込みのたびに変わりうる DB 内の表示用の番号である。
  文書、スキル、ヘルプでは参照に使わず、`backlog:<uuid>` を使う（R4、R10）。
- 旧方針の「衝突時に `local_id` を自動で振り直す（merge 要約に `renumbered` を出す）」は廃止する。
  `local_id` がファイルに無いため、衝突そのものが起きないからである。
  backlog 項目 `backlog:5316cfe5-0771-42ab-9cd5-9d15eea432fb` は、この方針により不要になった。

#### R10: スキルとヘルプを更新する

- `create-backlog-item` スキルに、次を書く。
  - 新規作成時に、内容に合う `file_name` を考えること（命名の指針は「実現方針」の表を参照）。
  - ユニーク制約があることを前提にし、重なりで失敗したら、機械的に連番を付けず、衝突した既存レコード
    との違いが分かる名前に考え直すこと。
  - `tt kdb backlog get --file-name` や `list --match` で、事前に重なりを確かめられること。
  - 項目の参照は `backlog:<uuid>` で書き、`local_id` は参照に使わないこと。
- スキルは、詳細なフラグ・終了コードを写さず、`tt help kdb backlog add` を読む既存の方針を保つ。
- `tt help kdb backlog` 系のヘルプ（`add`、`update`、`get`、`list`、`status`、`pack`、`unpack`、
  `merge`、`resolve`）の説明を、新形式に合わせて直す。チャンク、`chunk_size`、`content_hash` を含む manifest、
  100 件ごとの分割に言及している箇所と、`local_id` をファイルの内容として説明している箇所が対象である。

#### R11: 既存の corpus を移行し、回帰を防ぐ

- リポジトリの `shared/kdb/backlog/corpus/` を新形式に移行する（既存 5 件に加え、本仕様の検討中に
  足された項目があればそれも含む）。移行は `tt kdb backlog pack` で行い、手編集しない。
- 移行後のファイルには `local_id` が含まれない。取り込み後の DB の `local_id` は、R9 の規則で振り直される。
  この結果、既存の項目の `local_id` 番号は変わりうる。文書の参照は `backlog:<uuid>` なので影響しない。
- 移行後に `tt kdb backlog status` が `dirty: false` を返すこと。
- 旧形式の corpus を読んで新形式へ移すテストを用意する（R6）。

### 任意要件

- `tt kdb backlog rename-suggest` のような、title から名前の候補を出す補助コマンド（本仕様の範囲外）。
- `file_name` の変更履歴の保持。

---

## 実現方針 (Implementation Approach)

### 概要

```mermaid
flowchart LR
  DB[(SQLite cache<br/>PK phase+branch+local_id<br/>UNIQUE uuid, file_name)]
  DATA[data/items.json<br/>uuid 基準・local_id なし<br/>Git 管理外]
  CORPUS[corpus/items/*.json<br/>1 レコード 1 ファイル<br/>uuid・file_name・local_id なし]
  MAN[corpus/manifest.json<br/>固定内容 format_version 2]

  DB -- dump --> TMP[tmp/dump.json<br/>uuid 基準・local_id なし]
  TMP -- merge uuid で識別 --> DATA
  CORPUS -- unpack --> DATA
  DATA -- restore と local_id 振り直し --> DB
  DATA -- pack --> CORPUS
  CORPUS --- MAN
```

操作の流れ（`dump`、`merge`、`restore`、`pack`、`unpack`）と `tt kdb-track systematize` の呼び出し順は
変えない。変わるのは、次の箇所である。

- レコードの形式（`local_id` を除き、`file_name` を加える）と corpus の読み書き（`corpus.go`）
- レコードの同一性の判断（uuid 基準。`collapse.go`、`merge.go`）
- 列の追加と DB の主キーの振り直し（`item.go`、`store.go`、`schema.sql`）
- add、update、get、list の引数（`ops_crud.go`、`listfilter.go`、`kdb_backlog_help.go`）

### コンポーネント

| 場所 | 変更内容 |
| :--- | :--- |
| `features/tt/internal/kdb/backlog/schema.sql` | `file_name` 列と `items_file_name` ユニーク索引（NOCASE）を追加。主キーは変えない。コメントを新方針に更新 |
| `features/tt/internal/kdb/backlog/store.go` | `Open` で旧 DB の列追加・埋め戻し・索引作成。`GetByFileName` を追加。`ReplaceAll` で `local_id` を R9 の規則で振り直す。`ListAll` の並びを R7 に変更 |
| `features/tt/internal/kdb/backlog/item.go` | `Columns` から `local_id` を外し、`file_name` を加える（ファイル形式用）。DB 用の列は別に持つ。`NormItem` が欠落時に R5 の `file_name` を補う。`SortItems` を R7 の順に変更。`CheckFileName` を追加 |
| `features/tt/internal/kdb/backlog/corpus.go` | `Pack` を 1 レコード 1 ファイルの書き出しに変更。`ReadCorpus` を新形式と旧形式の両対応に（旧形式の `local_id` は読み捨て）。`ContentHashOf` を R6 の定義に。manifest を固定内容に |
| `features/tt/internal/kdb/backlog/collapse.go` | 同一性を uuid で判定。`FindProblems` に `file_name` の検査を追加。論理キーによる判定を廃止 |
| `features/tt/internal/kdb/backlog/merge.go` | uuid による統合、`file_name` 競合の報告。`renumbered` は作らない |
| `features/tt/internal/kdb/backlog/ops_crud.go`・`flags.go` | `add`・`update`・`get` の `--file-name`。`update`・`resolve` の `--uuid`。重なり時の失敗 JSON |
| `features/tt/internal/kdb/backlog/listfilter.go` | `--match` の対象に `file_name`。`--sort file_name` |
| `features/tt/internal/kdb/backlog/importmd.go` | 取り込み時に R5 の `file_name`（uuid）を付ける |
| `features/tt/cmd/kdb_backlog_help.go` | R10 のヘルプ更新 |
| `prompts/manifest/code_content/procedures/create-backlog-item.md` | R10 のスキル本文（`prompt-manifest-update` スキルの手順で各エージェント向けに反映する） |
| `catalog/originals/axsh/go-standard-project/base/prompts/manifest/code_content/procedures/create-backlog-item.md` | カタログ側の同じ本文 |

### 設計上の決定

| 項目 | 決定 | 理由 |
| :--- | :--- | :--- |
| ファイルの粒度 | 1 レコード 1 ファイル、平らな `items/` | 別レコードの追加が別ファイルの追加になり、Git が自動で統合できる |
| ファイルの主キー | uuid | 作成時に 1 度だけ発行され、変わらず、重複しない |
| テーブルの主キー | DB の中だけ。ファイルに保存しない | 別々のクローンで `local_id` が衝突しても、ファイルの衝突にならない |
| `local_id` の決め方 | 取り込み時に `(phase, branch)` ごとに `(created_at, uuid)` の順で `000` から振る | 決定的で、ファイルに持たせる必要が無い |
| `phase` と `branch` | ファイルの属性として保存する（確認事項 Q1） | 取り込み時に、どの `phase`・`branch` の連番に入れるかを決めるため |
| ファイル名の一意性 | corpus 全体で、大文字小文字を区別せずユニーク | 大文字小文字を区別しない OS でも衝突しない |
| `manifest.json` | 固定内容（形式の目印のみ） | 全体のハッシュや一覧を持つと、追加のたびに衝突する |
| `content_hash` | Git に保存せず、必要時に計算。`local_id` を含めない | 同上。同じ内容から常に同じ値になる |
| 衝突時の名前の回避 | 連番の自動付与はしない。名前を考え直す | 内容を表す名前という目的を保つ |
| 既存データのファイル名 | uuid | ファイル名が無かったため。uuid は重複しない |
| 旧形式の読み込み | 読み込みは両対応、書き出しは新形式のみ。旧 `local_id` は読み捨て | 移行を 1 回の `pack` で完結させ、旧形式を長く残さない |
| 並び | `created_at` 昇順、同日は `file_name` 昇順（表示）。取り込みの振り直しは `(created_at, uuid)` | 順序に意味が無いので、表示用に日付順で足りる |
| `data/items.json` | 単一の JSON 配列のまま。uuid 基準 | ローカルの中間物で Git 管理外（`shared/kdb/*/data/`）。変更の必要が無い |

### 命名の指針（スキルに書く内容）

| 観点 | 指針 |
| :--- | :--- |
| 何を表すか | その項目が決める対象や問いを表す（例: `acs-implicit-tag-keeps-baseline`、`manifest-stable-id-field-name`） |
| 表記 | 小文字の ASCII、単語はハイフンでつなぐ。日付や連番は、内容を表さないので入れない |
| 長さ | 内容が分かる範囲で、目安は 80 文字まで。上限は 128 文字 |
| 衝突したとき | 連番を付けず、既存の項目との違い（対象、範囲、時期）を名前に足す |
| 事前確認 | `tt kdb backlog list --match` や `get --file-name` で、似た項目が無いかを確かめる |
| 参照 | 文書では `backlog:<uuid>` と書く。ファイル名や `local_id` を参照に使わない |

### 含めないもの（非ゴール）

- `local_id`（テーブルの主キー）をファイル、dump、`data/items.json`、corpus に保存すること。
- `file_name` を日本語などの非 ASCII にすること（確定は backlog 項目の答えによる）。
- 同じ uuid の 2 ファイルを自動で統合すること（人が決める）。
- `tt kdb-track` の KDB 全体の仕組み、registry の変更。
- 知識DBのうち backlog 以外（`designdb` など）の corpus 形式。

---

## 検証シナリオ (Verification Scenarios)

1. 作業ブランチ A と B を同じ基点から切る。A は `tt kdb backlog add` で項目 X
   （`--file-name acs-implicit-tag-keeps-baseline`）を足し、`pack` までして commit する。B は別の項目 Y
   （`--file-name manifest-stable-id-field-name`）を足して同様に commit する。B に A をマージしたとき、
   Git の衝突が起きず、`corpus/items/` に X と Y の 2 ファイルが並び、`manifest.json` は変わっていない。
   ファイルのどこにも `local_id` が無い。
2. 1 のあとに `tt kdb backlog unpack` して `data/items.json` を作り、`restore` で DB を作り直す。
   X と Y の両方が `list` に出る。DB の `local_id` は、`(created_at, uuid)` の順で振り直されている。
3. A が項目 X を、B が同じ項目 X を別のフィールドで更新して、それぞれ commit する。マージすると、
   Git の衝突が起きるとしても X のファイル 1 つに限られる（別々の行を変えた場合は自動で統合される）。
   `manifest.json` や他のレコードのファイルは衝突に巻き込まれない。
4. 2 つのクローンが、同じ phase と branch に同時に `add` して、DB の `local_id` が両方とも `005` になる
   （ローカルでは衝突する）。両方を `pack` して `merge` し、`restore` する。ファイルには `local_id` が無いため、
   ファイル上の衝突は起きず、取り込み後は両方とも uuid で引け、`local_id` は振り直されて重複しない。
5. 既存の項目と大文字小文字だけが違う名前（`Acs-Implicit-Tag-Keeps-Baseline`）で `add` する。
   レコードは作られず、終了コード 1 の失敗 JSON に、衝突した既存レコードの `file_name`・`uuid`・
   `title` と、名前を考え直す旨の文言が含まれる。
6. 規則に反する名前（日本語、スペース、先頭がドット、129 文字、`CON`）で `add` する。
   いずれも終了コード 2 で拒否される。
7. `--file-name` を付けずに `add` する。使い方の誤りとして拒否される。
8. 旧形式（`chunk-0000.json` と `content_hash` 入りの manifest、各レコードに `local_id` あり）の corpus を置き、
   `unpack` する。読み込みでき、旧 `local_id` は読み捨てられ、各レコードの `file_name` が uuid になっている。
   続けて `pack` すると、`items/` に `<file_name>.json` が並び、`chunk-*.json` が無くなり、
   `manifest.json` が `{"kdb":"backlog","format_version":2}` になり、どのファイルにも `local_id` が無い。
9. 8 のあと、もう一度 `pack` する。どのファイルのバイト列も更新時刻も変わらない。
10. 旧 DB（`file_name` 列が無い SQLite）を `Open` する。列が追加され、`file_name` が uuid になり、
    ユニーク索引が作られる。既存の項目はそのまま `list` に出る。
11. `update --file-name` で名前を変えて `pack` する。古いファイルが消え、新しい名前のファイルができている。
    uuid は変わらない。`update --uuid` で同じ項目を指定できる。
12. 異なる uuid で同じ `file_name` のレコードを `merge` に渡す。取り込まれず、双方の `uuid`・`title`・
    `file_name` を含む競合として報告される。
13. `corpus/items/` のファイルを手で編集して、中身の `file_name` とファイル名を食い違わせる。
    `status` または `unpack` が、そのファイルを指して失敗する。
14. ファイルに `local_id` を手で書き足す。`pack` の前に検証で拒否される（ファイルの形式違反）。
    ファイルの識別子は uuid であり、`local_id` はファイルの項目として認めない。
15. このリポジトリの `shared/kdb/backlog/corpus/` を `pack` で新形式へ移行する。
    `tt kdb backlog status` が `dirty: false` を返し、`list --include-closed 1` の件数が移行前と同じである。
16. `list` を何も指定せずに実行すると、`created_at` の昇順（同日は `file_name` 順）で並ぶ。

---

## テスト項目 (Testing for the Requirements)

### 単体・パッケージ試験（Go）

| 要件 | 試験 |
| :--- | :--- |
| R1 | `Pack` が 1 レコード 1 ファイルを書く。ファイルに `local_id` が含まれない。内容が同じなら再 `Pack` でバイト列と更新時刻が変わらない。対応しない `*.json` が削除される |
| R2 | `Open` が `file_name` 列とユニーク索引を作る。旧 DB が移行される。大文字小文字だけが違う名前の `Insert` が UNIQUE で失敗する |
| R3 | `CheckFileName` の表（正常・空・日本語・スペース・先頭ドット・末尾ドット・129 文字・予約名）。ファイル名と中身の不一致の検出 |
| R4 | `Add` が `--file-name` 必須。重なり時の失敗 JSON に既存の `file_name`・`uuid`・`title` が入る。`Update`、`Resolve`、`Get` の `--uuid`。`list --match` が `file_name` に当たる |
| R5 | `NormItem` が欠落時に `file_name` として uuid を補う。`import-md` も uuid を付ける |
| R6 | 新形式の manifest が固定内容。2 つの別レコードの追加で manifest が変わらない。`ContentHashOf` が順序に依存せず、定義どおりの値になる。旧形式の読み込み（`local_id` の読み捨て）と、`Pack` による新形式への移行 |
| R7 | `SortItems` と `list` の既定順が `created_at`、`file_name` の順。`--sort file_name` |
| R8 | `MergeItems` が uuid で統合する。同 uuid・同内容は 1 件、同 uuid・異内容は競合、異 uuid・同 `file_name` は競合、同 uuid・異 `file_name` は uuid 重複。`FindProblems` が `file_name` の空・形式違反・重複を報告する |
| R9 | `ReplaceAll` が `(phase, branch)` ごとに `(created_at, uuid)` の順で `local_id` を `000` から振る。同じ入力で同じ結果になる。ファイルと dump に `local_id` が出ない |
| R10 | `kdb_backlog_help.go` の各ヘルプに、`chunk`、`chunk_size`、`content_hash` を含む manifest への言及が残っていない。`--file-name` と `--uuid` の説明がある |
| R11 | 旧形式の fixture を新形式へ移すテスト |

既存の `features/tt/internal/kdb/backlog/*_test.go`（`pipeline_test.go`、`store_test.go`、`ops_test.go`、
`importmd_test.go`、`item_test.go`）は、チャンク、`content_hash`、論理キーによる判定の前提を、新形式に合わせて直す。

### CLI 試験（`tests/tt/`）

| 要件 | 試験 |
| :--- | :--- |
| R1・R6 | `TestKdbBacklogRoundTrip` を、`items/<file_name>.json` と固定 manifest を期待する形に直す（現在は `chunk_size` と `content_hash` を検証している） |
| R4 | `TestKdbBacklogCRUD` の `add` に `--file-name` を付ける。重なりと規則違反の失敗 JSON を検証する |
| R8 | `TestKdbBacklogMergeConflict` に、`file_name` 競合のケースを足す |
| R9 | 同じ `phase`・`branch` に `created_at` の異なる 2 件を dump に入れ、`restore` 後の `local_id` が `(created_at, uuid)` の順になることを検証する |
| R11 | `TestKdbPathsScriptsLayout` の `chunk-0000.json` の期待を新形式に直す。`TestKdbTrackSystematizeBacklog` が新形式の corpus で通る |

### ビルド・全体検証

1. ビルド＋単体テスト:

   ```bash
   scripts/process/build.sh
   ```

2. KDB の変更範囲の回帰確認（パッケージ試験と CLI 試験）:

   ```bash
   go test ./features/tt/internal/kdb/... ./features/tt/cmd/... -count=1
   go test ./tests/tt/ -run "TestKdbBacklog|TestKdbTrack|TestKdbPaths" -count=1
   ```

3. 統合テスト（`tests/tt/` が対象のカテゴリ `tt` だけを、KDB に関係する試験に絞って実行する）:

   ```bash
   scripts/process/integration_test.sh --categories "tt" --specify "TestKdbBacklog|TestKdbTrack|TestKdbPaths"
   ```

   本変更は GUI、LLM、taskengine、template に触れないため、これらのカテゴリは実行しない。
   オプションなしの全カテゴリ実行は、本変更の検証には使わない。

4. corpus の移行確認（手動ではなく、コマンドの結果で確かめる）:

   ```bash
   tt kdb backlog pack
   tt kdb backlog status
   ```

   `status` の `dirty` が `false`、`list --include-closed 1` の件数が移行前と同じであること。

---

## 確認事項 (Open Questions)

- Q1（決着）: ファイルに `phase` と `branch` を属性として保存する。`local_id` は保存しない。
  取り込み時に `local_id` を振る先（どの phase と branch の連番か）を決めるために必要なため。
