# scripts/code/agent/record.ps1 -- tt agent record wrapper
# Maps Coding Agent options to tt agent record options explicitly.
$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot "../_resolve_tool.ps1")
$TOOL = Resolve-TtTool

$ttArgs = New-Object System.Collections.Generic.List[string]
$i = 0
while ($i -lt $args.Count) {
    switch ($args[$i]) {
        '--agent' { $ttArgs.Add('--agent'); $ttArgs.Add([string]$args[$i + 1]); $i += 2 }
        '--summary' { $ttArgs.Add('--summary'); $ttArgs.Add([string]$args[$i + 1]); $i += 2 }
        '--summary-file' { $ttArgs.Add('--summary-file'); $ttArgs.Add([string]$args[$i + 1]); $i += 2 }
        '--note' { $ttArgs.Add('--note'); $ttArgs.Add([string]$args[$i + 1]); $i += 2 }
        '--notes-file' { $ttArgs.Add('--notes-file'); $ttArgs.Add([string]$args[$i + 1]); $i += 2 }
        '--changed-path' { $ttArgs.Add('--changed-path'); $ttArgs.Add([string]$args[$i + 1]); $i += 2 }
        '--changed-paths-from-git' { $ttArgs.Add('--changed-paths-from-git'); $i += 1 }
        '--architecture-impact' { $ttArgs.Add('--architecture-impact'); $i += 1 }
        '--memory-related' { $ttArgs.Add('--memory-related'); $i += 1 }
        '--prompt-related' { $ttArgs.Add('--prompt-related'); $i += 1 }
        '--agent-behavior-related' { $ttArgs.Add('--agent-behavior-related'); $i += 1 }
        '--requires-immediate-action' { $ttArgs.Add('--requires-immediate-action'); $i += 1 }
        '--design-pattern' { $ttArgs.Add('--design-pattern'); $i += 1 }
        '--convention' { $ttArgs.Add('--convention'); $i += 1 }
        '--lesson-learned' { $ttArgs.Add('--lesson-learned'); $i += 1 }
        '--preference' { $ttArgs.Add('--preference'); $i += 1 }
        '--client-request-id' { $ttArgs.Add('--client-request-id'); $ttArgs.Add([string]$args[$i + 1]); $i += 2 }
        '--dry-run' { $ttArgs.Add('--dry-run'); $i += 1 }
        '--print-payload' { $ttArgs.Add('--print-payload'); $i += 1 }
        default {
            [Console]::Error.WriteLine("[ERROR] Unknown argument: $($args[$i])")
            exit 1
        }
    }
}

$all = @('agent', 'record') + $ttArgs.ToArray()
& $TOOL @all
exit $LASTEXITCODE
