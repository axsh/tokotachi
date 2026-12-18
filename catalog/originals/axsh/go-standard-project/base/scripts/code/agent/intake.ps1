# scripts/code/agent/intake.ps1 -- tt agent intake list/show wrapper
$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot "../_resolve_tool.ps1")
$TOOL = Resolve-TtTool

if ($args.Count -lt 1) {
    [Console]::Error.WriteLine("Usage: intake.ps1 <list|show|processed> [OPTIONS]")
    exit 1
}

$subcmd = [string]$args[0]
$rest = @()
if ($args.Count -gt 1) {
    $rest = $args[1..($args.Count - 1)]
}

switch ($subcmd) {
    'list' {
        $ttArgs = New-Object System.Collections.Generic.List[string]
        $i = 0
        while ($i -lt $rest.Count) {
            switch ($rest[$i]) {
                '--status' { $ttArgs.Add('--status'); $ttArgs.Add([string]$rest[$i + 1]); $i += 2 }
                '--agent' { $ttArgs.Add('--agent'); $ttArgs.Add([string]$rest[$i + 1]); $i += 2 }
                '--branch' { $ttArgs.Add('--branch'); $ttArgs.Add([string]$rest[$i + 1]); $i += 2 }
                '--query' { $ttArgs.Add('--query'); $ttArgs.Add([string]$rest[$i + 1]); $i += 2 }
                '--from' { $ttArgs.Add('--from'); $ttArgs.Add([string]$rest[$i + 1]); $i += 2 }
                '--to' { $ttArgs.Add('--to'); $ttArgs.Add([string]$rest[$i + 1]); $i += 2 }
                '--format' { $ttArgs.Add('--format'); $ttArgs.Add([string]$rest[$i + 1]); $i += 2 }
                '--limit' { $ttArgs.Add('--limit'); $ttArgs.Add([string]$rest[$i + 1]); $i += 2 }
                default {
                    [Console]::Error.WriteLine("[ERROR] Unknown argument for list: $($rest[$i])")
                    exit 1
                }
            }
        }
        $all = @('agent', 'intake', 'list') + $ttArgs.ToArray()
        & $TOOL @all
        exit $LASTEXITCODE
    }
    'show' {
        if ($rest.Count -lt 1) {
            [Console]::Error.WriteLine("Usage: intake.ps1 show <event-id>")
            exit 1
        }
        & $TOOL @('agent', 'intake', 'show', [string]$rest[0])
        exit $LASTEXITCODE
    }
    'processed' {
        if ($rest.Count -lt 1) {
            [Console]::Error.WriteLine("Usage: intake.ps1 processed <event-id>")
            exit 1
        }
        & $TOOL @('agent', 'intake', 'processed', [string]$rest[0])
        exit $LASTEXITCODE
    }
    default {
        [Console]::Error.WriteLine("[ERROR] Unknown subcommand: $subcmd. Use 'list', 'show', or 'processed'.")
        exit 1
    }
}
