# scripts/code/prompt/compile.ps1 -- tt prompt compile wrapper
$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot "../_resolve_tool.ps1")
$TOOL = Resolve-TtTool

$ttArgs = New-Object System.Collections.Generic.List[string]
$i = 0
while ($i -lt $args.Count) {
    switch ($args[$i]) {
        '--force' { $ttArgs.Add('--force'); $i += 1 }
        '--verbose' { $ttArgs.Add('--verbose'); $i += 1 }
        '--dry-run' { $ttArgs.Add('--dry-run'); $i += 1 }
        default {
            [Console]::Error.WriteLine("[ERROR] Unknown argument: $($args[$i])")
            exit 1
        }
    }
}

$all = @('prompt', 'compile') + $ttArgs.ToArray()
& $TOOL @all
exit $LASTEXITCODE
