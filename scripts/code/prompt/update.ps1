# scripts/code/prompt/update.ps1 -- tt prompt update wrapper (workspace: pass-through)
$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot "../_resolve_tool.ps1")
$TOOL = Resolve-TtTool

$all = @('prompt', 'update') + @($args)
& $TOOL @all
exit $LASTEXITCODE
