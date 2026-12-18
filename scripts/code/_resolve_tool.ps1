# Common tool discovery logic for tt wrapper scripts (PowerShell).
# Dot-source this file, then call Resolve-TtTool.
# If tt is not found, exits with 0 (graceful skip) and prints a skip message.
# Requires PowerShell 7+ (pwsh).

function Resolve-TtTool {
    if (-not [string]::IsNullOrWhiteSpace($env:TT_TOOL)) {
        return $env:TT_TOOL
    }

    $cmd = Get-Command tt -ErrorAction SilentlyContinue
    if ($null -ne $cmd) {
        return "tt"
    }

    $scriptDir = $PSScriptRoot
    if ([string]::IsNullOrWhiteSpace($scriptDir)) {
        $scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
    }
    $projectRoot = (Resolve-Path (Join-Path $scriptDir "../..")).Path

    # On Windows prefer bin/tt.exe over extensionless bin/tt (may be a non-PE
    # leftover from WSL / Git Bash builds). Tool resolution may use OS checks;
    # that is not the same as auto-switching .sh vs .ps1.
    $onWindows = [bool]$IsWindows -or ($env:OS -eq 'Windows_NT')
    $candidates = if ($onWindows) {
        @(
            (Join-Path $projectRoot "bin/tt.exe"),
            (Join-Path $projectRoot "bin/tt")
        )
    } else {
        @(
            (Join-Path $projectRoot "bin/tt"),
            (Join-Path $projectRoot "bin/tt.exe")
        )
    }
    foreach ($localBin in $candidates) {
        if (Test-Path -LiteralPath $localBin) {
            return $localBin
        }
    }

    [Console]::Error.WriteLine("[SKIP] tt tool is not installed. This is expected in some environments.")
    [Console]::Error.WriteLine("[SKIP] Do NOT attempt to install tt. Simply skip this step and continue.")
    exit 0
}
