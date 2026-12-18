---
id: skill-script-shell-preference
knowledge_id: skill-script-shell-preference
title: Skill Script Shell Preference
status: current
category_path: agent/skill-script-shells
created_at: 2026-12-15T02:54:39.349221465Z
last_updated: 2026-12-15T02:54:39.349221465Z
source_event_ids:
    - E-01M9SZ0JQY1THXQ1HBC93EHFFV
---

# Skill-facing scripts: Bash default, PowerShell opt-in

## Default execution path
- Skill and procedure docs keep `.sh` as the default execution path (WSL / Git Bash).
- Agents must **not** auto-switch to PowerShell based on OS detection alone.

## Opt-in PowerShell preference
- PowerShell preference is enabled only by deploying the policy `prefer-powershell-scripts` with the selection tag `prefer-powershell` (not part of baseline).
- When `prefer-powershell` is active, the same-path `.ps1` is preferred via `pwsh -File`.
- **PowerShell 7+ (`pwsh`) is required**; Windows PowerShell 5.1 (`powershell.exe`) is out of scope.
- If the matching `.ps1` is missing, falling back to `.sh` is allowed only with an explicit WARN that names the missing path.

## Contract pairing
- P0 `.sh` / `.ps1` pairs (including under `scripts/process`) must be updated in the **same commit** when the Bash contract changes.
