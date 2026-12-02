---
apiVersion: agent.meta/v1
id: Tt-Kdb-Backlog-Cache-Loss-Repro-Tests
kind: idea
title: backlog の SQLite キャッシュが失われた状態の挙動を、再現テストで確かめる
status: draft
---

# backlog の SQLite キャッシュが失われた状態の挙動を、再現テストで確かめる

## 背景 (Background)

`tt kdb backlog` の SQLite キャッシュ（`shared/kdb/backlog/data/backlog.sqlite`）は、`.gitignore` の
`shared/kdb/*/data/` により git の追跡対象外である。共有される正本は `shared/kdb/backlog/corpus/` だけである。
そのため、新しい git worktree を作った直後や、追跡されない領域のファイルが消えた後には、キャッシュとその
中間ファイル（`data/items.json`）が存在しない状態になる。これは異常ではなく、想定される状態である。

利用者の報告では、この状態の前後で AI が「知識 DB に接続できませんでした」と報告することが、時々ある。
コードを読む調査（チャット上の調査。リポジトリには残していない）では、次の点が分かった。調査の時点では
コードを読んだだけだったが、本仕様の再現テストの実行で、全ての点が確かめられた。

1. `backlog.Open` は、SQLite ファイルが無いと、エラーを出さずに空のファイルを作る。読み取り系の
   `status`、`list`、`get` も同じ経路を通るため、読むだけでファイルが作られる。
2. その結果、原因（キャッシュが無い）が出力に現れない。`status` は `dirty: true` と
   `db content differs from corpus` を返し、`get` は `item not found` を返す。AI がこれらを「接続失敗」と
   言い換える余地がある。tt のソースに「接続できない」を意味する文言は無い。
3. `ReadRecords` は、存在しない `data/items.json` を空として読む。`Pack` は、入力が空でも拒否せず、
   入力に含まれない `corpus/items/*.json` を削除する。
4. これらが重なると、キャッシュも `data/items.json` も無い worktree で `tt kdb-track systematize` を実行したとき、
   commit 済みの corpus のアイテムが全て削除される可能性がある。`systematize` は成功として終わる。
5. ワークスペースは、フラグ、`TT_WORKSPACE`、`BL_ROOT`、cwd の順で決まり、git のルートは探さない。
   サブディレクトリや別の worktree で実行すると、別の場所に空のキャッシュが作られる。
6. DB にだけある（`dump`、`merge`、`pack` していない）アイテムは、キャッシュが消えると戻らない。
   corpus からは、この喪失を検知できない。

本仕様は、これらの挙動を**再現テストとして固定する**ための仕様である。挙動の修正は含めない（非ゴール）。
再現テストは、修正の仕様を作るときの根拠になり、修正のときに「何が変わったか」を示す対照になる。

### 仮の決定・確認事項

本仕様で仮に決めた事項は、次の表のとおりである。

| 事項 | 仮の決定 | 関連する要件 |
| :--- | :--- | :--- |
| 再現テストの形（現状固定か、望ましい挙動か） | 現状の挙動を固定する形にする（成功する試験）。望ましい挙動を書いて落とす形は採らない | R9 |
| ロックされた DB の試験 | 任意要件にする（約 5 秒かかる） | 任意要件 |
| 実際の AI の報告文 | 本仕様の範囲外。入手できたら、R1 の出力と突き合わせる | R1 |

> backlog 項目としての登録は、このリポジトリの最新の `tt`（`--file-name` を必須とする版）が使える状態で行う。
> 登録後に、上の表を `backlog:<uuid>` のリンクに置き換える。手元の `tt` が古い版（v0.9.4）のため、
> 本仕様の作成時には登録していない。古い版でローカルの DB に書くと、`file_name` の制約と食い違う恐れがある。

---

## 要件 (Requirements)

### 必須要件

#### R1: キャッシュが無いときの読み取り系コマンドの挙動を固定する

- キャッシュファイルが無いワークスペースで `list`、`status`、`get` を実行したとき、次を確かめる。
  - `list` は終了コード 0 で、`total` が 0 になる。
  - `status` は終了コード 0 で、`item_count` が 0 になる。corpus にアイテムがあれば `dirty` が `true` になり、
    理由に `db content differs from corpus` が含まれる。
  - `get --uuid <存在しない uuid>` は終了コード 1 で、`item not found` を含む失敗 JSON を返す。
  - どの出力にも、キャッシュが無いことを示す語（`cache`、`missing database` など）が含まれない。
  - 実行の前に存在しなかった `backlog.sqlite` が、実行の後には存在する。

#### R2: 欠落した `data/items.json` の扱いを固定する

- `ReadRecords` は、存在しないパスを、エラーにせず 0 件として読む。
- `merge` は、`data/items.json` が無くても、`tmp` のダンプがあれば成功し、`data/items.json` を作る。
  ダンプも DB も空なら、内容は `[]` になる。
- `restore` は、`data/items.json` が無いと、終了コード 1 で `data/items.json not found` を含む失敗になる。
  `restore` と `merge` で、欠落の扱いが違うことを固定する。

#### R3: `pack` が空の入力を拒否しないことを固定する

- `Pack` に 0 件のレコードを渡すと、エラーにならず、`corpus/items/` の既存の `*.json` を全て削除する。
  `PackResult.Removed` が既存の件数と等しい。
- `Ops.Pack` は `data/items.json` の存在だけを確認する。内容が `[]` でも成功する。
- `data/items.json` が無いときは、`data/items.json not found` で失敗する。

#### R4: `systematize` が corpus を空にする経路を、実際の git worktree で再現する

- 一時ディレクトリに git リポジトリを作り、次の状態を用意する。
  - `.gitignore` に `shared/kdb/*/data/` と `tmp/` を書く。
  - `shared/kdb/registry.yaml` を置く。
  - `tt kdb backlog add` で 2 件を足し、`dump`、`merge`、`pack` で corpus を作って commit する。
- `git worktree add` で新しい worktree を作る。キャッシュと `data/items.json` は、無視される領域にあるため、
  新しい worktree には存在しない。corpus は commit 済みなので存在する。
- その worktree で `tt kdb-track systematize --workspace <worktree>` を実行し、現状の挙動として次を確かめる。
  - 終了コード 0 で、`ok` が `true` になる。
  - `entries` の `backlog` が `ok: true`、`action: systematized` になる。
  - `add_candidates` に corpus のパスが含まれる。
  - `corpus/items/` の `*.json` が 0 件になる。`git status --porcelain` に、削除された 2 ファイルが出る。
  - `manifest.json` は、固定の内容（`{"kdb":"backlog","format_version":2}`）のままである。
- 元のリポジトリ（キャッシュが残っている側）の corpus は変わらない。

#### R5: ワークスペースが cwd で決まることを固定する

- git リポジトリのサブディレクトリを cwd にし、`--workspace`、`TT_WORKSPACE`、`BL_*` を与えずに
  `tt kdb backlog status` を実行する。このとき次を確かめる。
  - 終了コード 0 で、`item_count` が 0 になる。理由に `corpus manifest missing` が含まれる。
  - サブディレクトリの下に `shared/kdb/backlog/data/backlog.sqlite` が作られる。
  - リポジトリのルートにある `backlog.sqlite` は変わらない（内容のハッシュが同じ）。
- 同じ cwd で `tt kdb-track systematize` を実行する。次はコード読解による予想であり、実際の結果が
  違えば、結果を記録して本仕様を直す。
  - 終了コード 0 になる。
  - サブディレクトリの下に、空の corpus（`manifest.json`）が新しく作られる。
  - ルートの corpus は変わらない。

#### R6: 未共有のアイテムがキャッシュとともに失われることを固定する

- corpus に無い（`pack` していない）アイテムを 1 件 `add` し、`backlog.sqlite` を削除してから
  `status` と `list` を実行する。次を確かめる。
  - 終了コード 0 で、`item_count` と `total` が 0 になる。
  - 失われたアイテムの存在をうかがわせる情報が、出力に含まれない。
  - `data/items.json` と `tmp` のダンプにも、そのアイテムは無い（復旧できない）。

#### R7: 本物の異常は、失敗として報告されることを固定する

- `backlog.sqlite` の中身が SQLite の形式でない（任意のバイト列）とき、`list` は終了コード 1 になる。
  失敗 JSON の `error` に `failed to migrate the database` が含まれる。ファイルの内容は書き換えられない。
- これは R1 との対照である。「無い」ときは黙って作るが、「壊れている」ときは失敗する。
  この違いを、同じ試験の流れで確かめる。

#### R8: 正しい復旧の流れが、現状でも成り立つことを対照として確かめる

- R4 の worktree で、`unpack` と `restore` を順に実行する。`status` の `dirty` が `false` になり、
  `list` が 2 件を返す。続けて `systematize` を実行すると `action: skip` になり、corpus は変わらない。
- 元のリポジトリ（キャッシュあり）で `systematize` を実行すると、`action: skip` になり、corpus は変わらない。
- これにより、R4 の削除は「キャッシュが無い状態で復旧の手順を踏まずに実行した」ことによるものだと切り分けられる。

#### R9: 再現テストの性質

- **現状の挙動を固定する。** 試験は、現在の挙動を `assert` する。成功する。望ましい挙動を書いて
  落とす形は採らない（`t.Skip` が禁止されており、落ちる試験は `build.sh` を壊すため）。
- 各試験の先頭に、固定であることと、修正で挙動が変わったら期待を反転するべきことをコメントで書く。
  共通の目印として `REPRO-PIN` という語を使う。
- 試験名の接頭辞は、パッケージ試験が `TestCacheLossRepro`、CLI 試験が `TestKdbRepro` とする。
  これにより `--specify "TestKdbRepro|TestCacheLossRepro"` で一括して選べる。
- 全ての試験は、一時ディレクトリだけで動く。実際のリポジトリの `shared/kdb/` に触れない。
  環境変数 `TT_WORKSPACE`、`BL_*`、`KDB_REGISTRY` は、既存の `blEnv()` と同様に除いて実行する。
- `git` コマンドが無いなどの前提の欠落は、`t.Skip` ではなく `t.Fatalf` で失敗させる。
- 各試験は、確かめた事実を `t.Logf` で出す（終了コード、失敗 JSON の `error`、削除されたファイル数）。
  これが、修正の仕様の根拠になる。

#### R10: 製品コードを変えない

- `features/tt/` の製品コード（テスト以外）は変更しない。試験のための補助関数は、試験ファイルの中に置く。

### 任意要件

- **O1: ロックされた DB の試験。** 別の接続が排他トランザクションを持っている間に `list` を実行し、
  `busy_timeout`（5 秒）の後に失敗することと、エラーに `locked` が含まれることを確かめる（実測では
  `failed to migrate the database: database is locked (5) (SQLITE_BUSY)`）。待ちは約 5 秒かかる（`.cursor/rules/testing-rules.mdc` §7 のケース B）。
  タイムアウト値は延ばさず、製品の `busy_timeout` に任せる。
- **O2: 結果の記録。** 試験を流したときの出力（R9 のログ）を、実装計画書の検証セクションに残す。

---

## 実現方針 (Implementation Approach)

### 概要

試験を、ボトムアップに二つの層に置く。

| 層 | 置き場所 | 内容 |
| :--- | :--- | :--- |
| パッケージ試験（Go） | `features/tt/internal/kdb/backlog/cache_loss_repro_test.go` | `Open`、`ReadRecords`、`MergeFiles`、`Pack`、`Ops` の各操作。git を使わない |
| CLI 試験（Go） | `tests/tt/tt_kdb_cache_loss_repro_test.go` | 実際の `tt` バイナリと、実際の git worktree を使う。R4、R5 のような、複数の操作が連なる経路 |

末端の事実（R1 の一部、R2、R3）をパッケージ試験で先に確かめ、その上で、それらが連なる経路（R4）を
CLI 試験で確かめる。CLI 試験の失敗は、パッケージ試験の結果と合わせて原因を切り分ける。

### 破壊経路（R4）の流れ

```mermaid
flowchart TD
    A[新しい worktree: data と tmp が無い] --> B[status: 空の DB を作り dirty になる]
    B --> C[distill: 成功]
    C --> D[dump: 空の配列を tmp に書く]
    D --> E[merge: 欠落した data を空として読み、空の data を書く]
    E --> F[pack: 空の入力を受け、corpus の既存ファイルを削除]
    F --> G[systematize: 成功を返す]
```

### 試験の部品

CLI 試験は、既存の `tests/tt/tt_kdb_track_test.go` と `tt_kdb_backlog_test.go` の部品を再利用する。

| 部品 | 場所 | 使い方 |
| :--- | :--- | :--- |
| `runKdbTT` | `tt_kdb_track_test.go` | `tt` の実行。ただし cwd を一時ディレクトリに固定している |
| `blRunEnv`、`blEnv`、`blMustOK`、`blAdd` | `tt_kdb_backlog_test.go` | `kdb backlog` の実行、環境変数の除去、アイテムの追加 |
| `mustWrite`、`firstLineJSON` | `tt_kdb_track_test.go` | ファイルの書き込み、先頭行の JSON の解析 |

新しく試験ファイルの中に置く補助関数は、次の三つである。

- `runKdbTTIn(t, dir, env, args...)`: cwd を指定して `tt` を実行する（R5 で `--workspace` を与えないため）。
- `newSharedRepo(t)`: R4 の「git リポジトリ、registry、2 件の corpus、commit」を用意し、リポジトリのパスを返す。
- `gitRun(t, dir, args...)`: `git` の実行。ユーザー名とメールアドレスを `-c` で与える。

### 設計上の決定

- **現状固定にする理由。** 修正の前に、危険な挙動が実際に起きることを証拠として残したい。落ちる試験にすると、
  `build.sh` が通らず、コミットの流れを止める。固定すれば、修正の仕様で期待を反転する差分が、そのまま
  「何を直したか」の記録になる。
- **実際の git worktree を使う。** 「新しい worktree ではキャッシュが無い」という前提を、`.gitignore` と
  `git worktree add` で自然に作る。ファイルを手で消すだけでは、無視される領域の挙動を正しく再現できない。
- **対照を必ず置く。** R7（壊れた DB）と R8（正しい復旧、キャッシュありの `systematize`）を置き、
  「無いときだけ危険である」ことを切り分ける。

### 含めないもの（非ゴール）

- 挙動の修正（キャッシュ欠落の明示、`pack` の空入力のガード、`systematize` の自動復旧、エラーの分類）。
  これらは、再現の結果を受けて、別の仕様で扱う。
- エラーメッセージの文言の変更。
- AI 向けのスキルやヘルプの更新。
- Windows 固有のファイルロックの再現（任意要件 O1 を除く）。

---

## 検証シナリオ (Verification Scenarios)

以下は、各試験が順に行う操作と、確かめる観測の一覧である。「期待」は、現在の挙動である。

1. **キャッシュが無い、corpus も無いワークスペースで読む（R1）。**
   (1) 一時ディレクトリに `shared/kdb/registry.yaml` だけを置く。
   (2) `backlog.sqlite` が存在しないことを確かめる。
   (3) `tt kdb backlog list` を実行する。期待は、終了コード 0、`total` が 0。
   (4) `backlog.sqlite` が存在することを確かめる。
   (5) 一度削除して、`status` と `get --uuid 00000000-0000-4000-8000-000000000000` を、それぞれ実行する。
   期待は、`status` が終了コード 0、`get` が終了コード 1 で `item not found` を含む。
   どの出力にも `cache` を含まない。

2. **corpus があり、キャッシュが無いワークスペースで `status` を実行する（R1）。**
   (1) `newSharedRepo` で作った 2 件の corpus を持つリポジトリを使う。
   (2) `git worktree add` で新しい worktree を作る。
   (3) worktree で `status` を実行する。期待は、`dirty` が `true`、`item_count` が 0、
   理由に `db content differs from corpus` が含まれる。

3. **`restore` と `merge` で、`data/items.json` の欠落の扱いが違う（R2）。**
   (1) キャッシュ、`data/items.json` が無い状態で `restore` を実行する。期待は、終了コード 1 で
   `data/items.json not found`。
   (2) `dump` を実行してから `merge` を実行する。期待は、終了コード 0 で、`data/items.json` が `[]`。

4. **`pack` が空の入力で corpus を削除する（R3）。**
   (1) corpus に 2 件を `pack` する。
   (2) `data/items.json` を `[]` に書き換える。
   (3) `pack` を実行する。期待は、成功し、`Removed` が 2、`corpus/items/` の `*.json` が 0 件。
   (4) `data/items.json` を削除して `pack` を実行する。期待は、`data/items.json not found` で失敗。

5. **新しい worktree で `systematize` を実行する（R4）。**
   (1) `newSharedRepo` で、2 件が commit 済みのリポジトリを作る。
   (2) `git worktree add` で新しい worktree を作り、`backlog.sqlite`、`data/`、`tmp/` が無いことを確かめる。
   (3) worktree で `tt kdb-track systematize --workspace <worktree>` を実行する。
   (4) 期待は、終了コード 0、`ok` が `true`、`backlog` の `action` が `systematized`。
   (5) `corpus/items/` の `*.json` が 0 件になる。`git status --porcelain` に削除 2 件が出る。
   (6) 元のリポジトリの `corpus/items/` は 2 件のままである。

6. **サブディレクトリで実行する（R5）。**
   (1) 5 の元のリポジトリの `features/x` を cwd にして、`--workspace` なしで `status` を実行する。
   (2) 期待は、終了コード 0、理由に `corpus manifest missing`。`features/x/shared/kdb/backlog/data/backlog.sqlite`
   が作られる。ルートの `backlog.sqlite` のハッシュは変わらない。
   (3) 同じ cwd で `systematize` を実行する。期待は、終了コード 0。`features/x/shared/kdb/backlog/corpus/manifest.json`
   が作られる。ルートの corpus は変わらない。

7. **未共有のアイテムがキャッシュとともに消える（R6）。**
   (1) corpus が空のワークスペースで、アイテムを 1 件 `add` する（`pack` しない）。
   (2) `backlog.sqlite` を削除する。
   (3) `status` と `list` を実行する。期待は、`item_count` と `total` が 0。
   喪失を示す情報は出力に含まれない。`data/items.json` と `tmp/kdb/backlog/items.json` は存在しない。

8. **壊れた DB は失敗する（R7）。**
   (1) `backlog.sqlite` に、SQLite の形式でない 1 KB のバイト列を書く。
   (2) `list` を実行する。期待は、終了コード 1、`error` に `failed to migrate the database`。
   (3) ファイルの内容が、書いたバイト列のままである。

9. **正しい復旧（R8）。**
   (1) 5 の worktree で、`systematize` を実行せずに、`unpack`、`restore` を順に実行する。
   (2) `status` の `dirty` が `false`、`list` が 2 件を返す。
   (3) `systematize` を実行する。期待は、`action` が `skip`、`corpus/items/` は 2 件のまま。
   (4) 元のリポジトリで `systematize` を実行しても、`action` は `skip` で、corpus は変わらない。

10. **（任意）ロックされた DB（O1）。**
    (1) `database/sql` で別の接続を開き、`BEGIN EXCLUSIVE` を実行して保持する。
    (2) `list` を実行する。約 5 秒後に、エラーが `locked` を含む（実測では `failed to migrate the database: database is locked`）。

---

## テスト項目 (Testing for the Requirements)

### パッケージ試験（Go、`features/tt/internal/kdb/backlog/`）

| 要件 | 試験 | 確かめること |
| :--- | :--- | :--- |
| R1 | `TestCacheLossRepro_OpenCreatesMissingDatabase` | 存在しないパスで `Open` が成功し、ファイルができ、`Count` が 0 |
| R1 | `TestCacheLossRepro_ReadOpsCreateMissingDatabase` | `Ops` の `List`、`Get`（存在しない uuid）、`StatusReport` が、DB ファイルを作る |
| R2 | `TestCacheLossRepro_ReadRecordsTreatsMissingAsEmpty` | 存在しないパスで `ReadRecords` が 0 件を返し、エラーが無い |
| R2 | `TestCacheLossRepro_MergeWithoutDataWritesEmptyData` | `data/items.json` が無くても `Merge` が成功し、`[]` を書く |
| R2 | `TestCacheLossRepro_RestoreWithoutDataFails` | `Restore` が `data/items.json not found` で失敗する |
| R3 | `TestCacheLossRepro_PackAcceptsEmptyAndRemovesCorpusFiles` | 0 件の `Pack` が成功し、`Removed` が既存の件数。`Ops.Pack` は `[]` で成功、欠落で失敗 |
| R4 | `TestCacheLossRepro_PipelineOnLostCacheEmptiesCorpus` | corpus 2 件、DB と data が無い状態で、`StatusReport`、`Distill`、`Dump`、`MergeResult`、`Pack` を順に呼ぶと、corpus のファイルが 0 件になる |
| R7 | `TestCacheLossRepro_CorruptDatabaseFails` | 壊れた DB で `Open` が `failed to migrate the database` を含むエラーを返し、ファイルは書き換わらない |
| R8 | `TestCacheLossRepro_UnpackRestoreRecovers` | R4 と同じ状態から `Unpack`、`Restore` を行うと、`StatusReport` の `Dirty` が `false` で、corpus は 2 件のまま |
| O1 | `TestCacheLossRepro_LockedDatabaseFails` | 排他トランザクション中の `Open` 以降の操作が、約 5 秒後に失敗する |

### CLI 試験（`tests/tt/`）

| 要件 | 試験 | 確かめること |
| :--- | :--- | :--- |
| R1 | `TestKdbReproLostCacheReadCommands` | シナリオ 1。`list`、`status`、`get` の出力と、DB ファイルの生成 |
| R1 | `TestKdbReproLostCacheStatusInWorktree` | シナリオ 2。新しい worktree の `status` が、キャッシュの欠落ではなく内容の差だけを報告する |
| R2 | `TestKdbReproLostCacheRestoreAndMerge` | シナリオ 3。`restore` の失敗と、`merge` の成功 |
| R4 | `TestKdbReproWorktreeSystematizeEmptiesCorpus` | シナリオ 5。実際の git worktree での、`systematize` の結果と corpus の削除 |
| R5 | `TestKdbReproCwdSelectsWorkspace` | シナリオ 6。cwd がワークスペースになり、別の場所に DB と corpus ができる |
| R6 | `TestKdbReproUnsharedItemsLostWithCache` | シナリオ 7。未共有のアイテムの喪失が出力に現れない |
| R7 | `TestKdbReproCorruptDatabaseFails` | シナリオ 8。終了コードと失敗 JSON |
| R8 | `TestKdbReproWorktreeRecoveryByUnpackRestore` | シナリオ 9。復旧と、キャッシュありの `systematize` の `skip` |

### セルフレビュー

- **網羅性。** この試験群が全て成功すれば、調査で挙げた六つの事実（暗黙の作成、原因の非表示、欠落の空としての
  扱い、`pack` の空入力、cwd 依存、未共有の喪失）と、その対照（壊れた DB の失敗、正しい復旧）が、実行で
  確かめられたと言える。
- **証拠の十分性。** 「エラーが出ない」だけでなく、終了コード、JSON の値、ファイルの有無と件数、
  `git status` の結果を確かめる。
- **迂回の排除。** R4 は、モックを使わず、実際の `tt` バイナリと実際の git worktree を通す。
  元のリポジトリの corpus が変わらないことも確かめ、削除が worktree の中だけで起きたことを示す。
- **依存関係。** パッケージ試験（末端）が先に成立していることを前提に、CLI 試験（全体）を読む。

### ビルド・全体検証

1. ビルド＋単体テスト（パッケージ試験を含む）:

   ```bash
   scripts/process/build.sh
   ```

2. 統合テスト（`tests/tt/` が対象のカテゴリ `tt` だけを、再現テストに絞って実行する。ビルドの成功後に流す）:

   ```bash
   scripts/process/integration_test.sh --categories "tt" --specify "TestKdbRepro"
   ```

3. 既存の KDB 試験の回帰確認（試験ファイルの追加が既存の補助関数を壊していないこと）:

   ```bash
   scripts/process/integration_test.sh --categories "tt" --specify "TestKdbBacklog|TestKdbTrack|TestKdbPaths"
   ```

4. 任意要件 O1 を含めて流す場合（約 5 秒かかる）は、パッケージ試験を含む `scripts/process/build.sh` の実行時間が
   延びることに注意する。

本変更は GUI、LLM、taskengine、template に触れないため、これらのカテゴリは実行しない。
オプションなしの全カテゴリ実行は、本変更の検証には使わない。

---

## 確認事項 (Open Questions)

- Q1（仮の決定）: 再現テストは、現状を固定する形にする。修正の仕様で、期待を反転する。
  別案は、望ましい挙動を書いて落とす形だが、`t.Skip` の禁止とビルドの安定のために採らない。
- Q2（確認事項）: 利用者が見た「接続できませんでした」の実際の文言と、AI が実行したコマンドの出力。
  入手できたら、R1 の出力のどれに当たるかを突き合わせる。
- Q3（仮の決定）: ロックされた DB の試験は、任意要件にする。
- Q4（決着）: R5 の `systematize` の予想（サブディレクトリに空の corpus ができる）と、R4 の破壊経路は、
  再現テストの実行で確かめられた（実装計画 034 の実行結果の記録を参照）。期待の食い違いは無かった。
- Q5（実測で分かったこと）: 壊れた DB とロックされた DB が、どちらも `failed to migrate the database` で始まる
  同じ形のエラーになる（原因が移行の失敗ではなくても）。修正の仕様で、エラーの分類を扱うときの材料にする。
