---
apiVersion: agent.meta/v1
id: create-backlog-item
uid: 94fda777-812f-484d-a7d8-b112cc0b35bb
kind: procedure
title: Create Backlog Item
trigger:
    command: create-backlog-item
description: >-
  Record a provisional decision, confirmation item, or deferred matter via
  tt kdb backlog, referenced as backlog:<uuid>.
tags:
    - baseline

---

# バックログ項目作成ワークフロー (Backlog Item)

このワークフローは、あとで確かめる事項や決める事項を、builtin backlog（知識DB）に 1 件として残す。
正本は Markdown ファイルではない。操作は `tt kdb backlog` のみとする。

## 目的

- 仕様や実装の途中で仮に決めたことを、あとで見直せるようにする。
- 運営者（発注者）など、外の人に確かめる事項を、答えが出るまで失わないようにする。
- 先送りにした決めごとを、いつまでに決めるかと一緒に残す。

## 1. 対象にするもの

| 種類 | 使うとき |
| --- | --- |
| 仮の決定 | 資料や関係者が決めていないことを、仮に決めて先へ進んだ。答えによっては直す |
| 確認事項 | 運営者・社内・外のサービスに確かめないと決められない |
| 先送り | 今は決めず、後の仕様や作業で決める |

次のものは対象にしない。

- その場で決まり、見直す予定の無いこと。仕様書に書けば足りる。
- 作業の TODO。実装計画に書く。

## 2. 制約事項

> [!CAUTION]
> - Markdown の backlog ファイルを作らない。SQLite や corpus を手編集しない。
> - 詳細なフラグ・終了コードはスキルに写さない。必ず `tt help kdb backlog <op>` を読む。
> - 出どころの文書への `backlog:<uuid>` リンクは、出どころを作っているワークフロー側で足す。このワークフローだけを実行したときは、リンクを足すかをユーザーに確かめる。
> - 項目は `uuid` で識別する。参照は `backlog:<uuid>` と書く。`local_id`（`--id`）は、この端末の DB の中の位置を示す番号で、corpus にも保存されず、作業層へ取り込むたびに振り直されるので、文書や指示での参照には使わない。
> - `file_name` は項目の人が読む名前で、corpus の各ファイルの中に保存される。ファイルの場所は uuid から決まる（`items/<aa>/<bb>/<uuid>.json`）。大文字小文字を区別せずユニークである。新規作成のときは必ず `--file-name` を決める。
> - `git push` はユーザーが明示したときだけ行う。
> - corpus を他者と共有するために commit するときは `{{procedure:systematize-knowledge-database}}` を使う。ローカルだけの追加なら任意。

## 3. ステータスと重なりの確認

1.  **ステータスの取得**:
    *   `scripts/utils/show_current_status.sh` を実行し、JSON 出力から `phase`、`branch` を取得する。
    *   番号は自分で決めない。`local_id` は `tt kdb backlog add` が決める。
    *   以下、`[Phase]`、`[Branch]` とする。
2.  **重なりの確認**:
    *   `tt help kdb backlog list` を読む。
    *   `tt kdb backlog list --phase [Phase] --branch [Branch] --include-closed 1 --match <要約の正規表現>` で同じ事項が無いかを確かめる。`--include-closed 1` を付けないと、状態が `決着` と `取り下げ` の項目は一覧に出ないので、すでに決まった事項と重複して作るおそれがある。
    *   `list --match` は `file_name` も検索する。候補のファイル名が使われていないかは `tt kdb backlog get --file-name <候補>` で確かめる（見つからなければ終了コード 1 で、それは「使える」の意味）。
    *   同じ事項があれば新規は作らず、`tt kdb backlog update`（経緯の追記は `--append-history`）で直す。詳細は help。

## 4. 新規作成

1.  **ファイル名（`file_name`）を考える**。内容と合致するユニークな名前にする。

| 観点 | 指針 |
| --- | --- |
| 何を表すか | その項目が決める対象や問いを表す（例: `acs-implicit-tag-keeps-baseline`、`manifest-stable-id-field-name`） |
| 表記 | 小文字の ASCII、単語はハイフンでつなぐ。日付や連番は、内容を表さないので入れない |
| 長さ | 内容が分かる範囲で、目安は 80 文字まで。上限は 128 文字 |
| 衝突したとき | ユニーク制約に当たったら、連番を付けずに名前を考え直す。失敗 JSON の `conflict` に既存の項目が出るので、それとの違い（対象、範囲、時期）を名前に足す |

2.  `tt help kdb backlog add` を読む。
3.  次を実行する（`--id` は原則省略）:

```bash
tt kdb backlog add \
  --phase [Phase] \
  --branch [Branch] \
  --title "<事項を短く表す見出し>" \
  --kind "<仮の決定|確認事項|先送り>" \
  --file-name "<内容に合う名前>" \
  --ask-to "<確かめる相手>" \
  --due "<いつまでに>" \
  --origin "<出どころ>" \
  --problem "<何が問題か>" \
  --current-handling "<今の扱い>" \
  --options "<選択肢と影響>" \
  --questions "<確かめるときの質問>" \
  --after-decision "<決まったらすること>" \
  --history "<経緯の初行>"
```

4.  任意フラグの文章の書き方（中身の指針）:

| フラグ | 書くこと |
| --- | --- |
| `--problem` | 背景と、何が決まっていないか。資料を開かなくても判断できるように書く |
| `--current-handling` | 仮に決めた内容と理由。先送りなら「決めていない」と、それまでの扱い |
| `--options` | 考えられる答えと、答えごとに変わること |
| `--questions` | 相手に送る質問をそのまま使える文で。不要なら省略可 |
| `--after-decision` | 答えが出たときに直す場所 |
| `--history` | 日付付きの経緯（作成時点） |

5.  `--file-name` がユニーク制約に当たって失敗したら（終了コード 1）、失敗 JSON の `conflict`（既存の `file_name`・`uuid`・`title`）と `requested_file_name` を読み、同じ事項なら新規は作らず `update` で直す。別の事項なら、違いが分かる名前に直して再実行する。規則違反（終了コード 2）のときは、文字種と長さを直す。
6.  成功 JSON の `item.uuid`（または `uuid`）を取り、文書では `backlog:<uuid>` と書く。
7.  `prompts/phases/.../backlogs/` に新しい `.md` が増えていないことを確かめる。`add` が書くのは作業層だけである。作業層は、スラッシュを含まないブランチ名では `shared/kdb/backlog/data/<branch-id>/backlog.sqlite`、スラッシュを含むブランチ名では `shared/kdb/backlog/data/<branch>/backlog.sqlite` にある。項目のブランチにも、スラッシュを含むブランチ名を指定できる。corpus には、次の `pack`（共有するときは `tt kdb-track systematize`）で、項目ごとに `items/<aa>/<bb>/<uuid>.json` ができる（`aa` と `bb` は uuid の先頭 4 桁）。`pack` の結果の `item_count`・`written`・`removed` で確かめられる。

## 5. 答えが出たとき

1.  `tt help kdb backlog resolve` を読む。
2.  `tt kdb backlog resolve --uuid <uuid> --state 決着|取り下げ`（必要なら `--decision`。`--phase`・`--branch` は不要）。
3.  部分更新や経緯の追記だけなら `tt kdb backlog update`（状態を `決着` / `取り下げ` にするのは `resolve`）。

## 6. 完了

1.  corpus を共有するなら `{{procedure:systematize-knowledge-database}}` のあと、呼び出し元の成果物と一緒に commit してよい。
2.  ユーザーには `backlog:<uuid>` をインラインコードで示す（`{{capability:portable-file-references}}` の知識DB参照）。
