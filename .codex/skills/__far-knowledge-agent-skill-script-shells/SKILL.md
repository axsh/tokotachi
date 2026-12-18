---
apiVersion: agent.meta/v1
kind: capability
id: __far-knowledge-agent-skill-script-shells
title: "Far-Knowledge: Skill Script Shell Preference"
description: >-
  Cross-cutting knowledge about skill-facing script shells:
  Bash (.sh) remains the default path; PowerShell is opt-in via
  the prefer-powershell selection tag and paired .ps1 contracts.
user_visible: false
manual_only: false
status: current
body: inline
---

# Skill Script Shell Preference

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
