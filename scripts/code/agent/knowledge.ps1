# scripts/code/agent/knowledge.ps1 -- tt agent knowledge wrapper
$ErrorActionPreference = 'Stop'

. (Join-Path $PSScriptRoot "../_resolve_tool.ps1")
$TOOL = Resolve-TtTool

if ($args.Count -lt 1) {
    [Console]::Error.WriteLine("Usage: knowledge.ps1 <add|append|list|split|merge|rename|move> [OPTIONS]")
    exit 1
}

$subcmd = [string]$args[0]
$rest = @()
if ($args.Count -gt 1) {
    $rest = $args[1..($args.Count - 1)]
}

function Parse-KVArgs {
    param(
        [object[]]$InputArgs,
        [string[]]$Keys,
        [string]$ErrorLabel
    )
    $ttArgs = New-Object System.Collections.Generic.List[string]
    $i = 0
    while ($i -lt $InputArgs.Count) {
        $key = [string]$InputArgs[$i]
        if ($Keys -contains $key) {
            $ttArgs.Add($key)
            $ttArgs.Add([string]$InputArgs[$i + 1])
            $i += 2
            continue
        }
        [Console]::Error.WriteLine("[ERROR] Unknown argument for ${ErrorLabel}: $key")
        exit 1
    }
    return $ttArgs
}

switch ($subcmd) {
    'add' {
        $ttArgs = Parse-KVArgs -InputArgs $rest -Keys @('--category-path', '--title', '--description', '--content-file', '--source-events') -ErrorLabel 'add'
        $all = @('agent', 'knowledge', 'add') + $ttArgs.ToArray()
        & $TOOL @all
        exit $LASTEXITCODE
    }
    'append' {
        $ttArgs = Parse-KVArgs -InputArgs $rest -Keys @('--category-path', '--title', '--content-file', '--source-events') -ErrorLabel 'append'
        $all = @('agent', 'knowledge', 'append') + $ttArgs.ToArray()
        & $TOOL @all
        exit $LASTEXITCODE
    }
    'list' {
        & $TOOL @('agent', 'knowledge', 'list')
        exit $LASTEXITCODE
    }
    'split' {
        if ($rest.Count -lt 1) {
            [Console]::Error.WriteLine("[ERROR] Unknown argument for split: (missing category path)")
            exit 1
        }
        $categoryPath = [string]$rest[0]
        $more = @()
        if ($rest.Count -gt 1) { $more = $rest[1..($rest.Count - 1)] }
        $ttArgs = Parse-KVArgs -InputArgs $more -Keys @('--into', '--plan') -ErrorLabel 'split'
        $all = @('agent', 'knowledge', 'split', $categoryPath) + $ttArgs.ToArray()
        & $TOOL @all
        exit $LASTEXITCODE
    }
    'merge' {
        $cats = New-Object System.Collections.Generic.List[string]
        $i = 0
        while ($i -lt $rest.Count -and -not ([string]$rest[$i]).StartsWith('--')) {
            $cats.Add([string]$rest[$i])
            $i += 1
        }
        $more = @()
        if ($i -lt $rest.Count) { $more = $rest[$i..($rest.Count - 1)] }
        $ttArgs = Parse-KVArgs -InputArgs $more -Keys @('--into', '--plan') -ErrorLabel 'merge'
        $all = @('agent', 'knowledge', 'merge') + $cats.ToArray() + $ttArgs.ToArray()
        & $TOOL @all
        exit $LASTEXITCODE
    }
    'rename' {
        if ($rest.Count -lt 2) {
            [Console]::Error.WriteLine("[ERROR] Unknown argument for rename: (missing paths)")
            exit 1
        }
        $oldPath = [string]$rest[0]
        $newPath = [string]$rest[1]
        $more = @()
        if ($rest.Count -gt 2) { $more = $rest[2..($rest.Count - 1)] }
        $ttArgs = Parse-KVArgs -InputArgs $more -Keys @('--title') -ErrorLabel 'rename'
        $all = @('agent', 'knowledge', 'rename', $oldPath, $newPath) + $ttArgs.ToArray()
        & $TOOL @all
        exit $LASTEXITCODE
    }
    'move' {
        $ttArgs = Parse-KVArgs -InputArgs $rest -Keys @('--from', '--to') -ErrorLabel 'move'
        $all = @('agent', 'knowledge', 'move') + $ttArgs.ToArray()
        & $TOOL @all
        exit $LASTEXITCODE
    }
    default {
        [Console]::Error.WriteLine("[ERROR] Unknown subcommand: $subcmd. Use 'add', 'append', 'list', 'split', 'merge', 'rename', or 'move'.")
        exit 1
    }
}
