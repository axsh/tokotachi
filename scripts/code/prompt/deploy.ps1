# scripts/code/prompt/deploy.ps1 -- tt prompt deploy wrapper (workspace: pass-through)
$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot "../_resolve_tool.ps1")
$TOOL = Resolve-TtTool

$all = @('prompt', 'deploy') + @($args)
& $TOOL @all
exit $LASTEXITCODE
