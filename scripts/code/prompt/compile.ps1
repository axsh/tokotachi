# scripts/code/prompt/compile.ps1 -- tt prompt compile wrapper (workspace: pass-through)
$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot "../_resolve_tool.ps1")
$TOOL = Resolve-TtTool

$all = @('prompt', 'compile') + @($args)
& $TOOL @all
exit $LASTEXITCODE
