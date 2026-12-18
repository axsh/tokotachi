---
activation:
  mode: always
apiVersion: agent.meta/v1
id: prefer-powershell-scripts
uid: 6138db19-37f6-48b6-a75e-9869fb5c228e
kind: policy
scope: project
title: Prefer PowerShell Scripts
applies_when: When the user has explicitly enabled PowerShell-first script execution
tags:
  - prefer-powershell

---
# Prefer PowerShell Scripts (opt-in)

本ポリシーは **明示的に有効化したときだけ** 適用される。スキャフォールド既定の `baseline` デプロイには含まれない。

## 前提（必須）

- `.ps1` の実行には **PowerShell 7+（`pwsh`）が必須**である。Windows PowerShell 5.1（`powershell.exe`）は対象外。
- `pwsh` が PATH に無い環境では本ポリシーを有効化しない（または先に PowerShell 7+ を導入する）。

## 規則

1. スキル・ポリシー・計画書などに `scripts/**/*.sh` の実行が書かれていても、同じ相対パスで拡張子だけ `.ps1` のファイルが存在するなら、**そちらを優先**する。
2. 起動は次の形式とする（`-NoProfile` 推奨）:
   `pwsh -File <ps1-relative-path> [元の引数...]`
   （`powershell -File` への代替は認めない）
3. 同名 `.ps1` が無い場合は `.sh` にフォールバックしてよい。ただしそのときエージェントは、欠落した `.ps1` パスを示して **WARN** する（沈黙フォールバック禁止）。
4. OS を自動判定して切替えない。本ポリシーがデプロイ／有効なときだけ `.ps1` を優先する。
5. 有効化例: `tt prompt update --tags baseline,prefer-powershell`  
   無効化: `prefer-powershell` を外して再デプロイし、成果物（例: `.cursor/rules`）から本 Rule が消えたことを確認する。
6. P0 の `*.sh` を変更するコミットでは、同名 `*.ps1` も同じ契約に更新する（`scripts/process` を含む）。
