# Common tool discovery logic for tt wrapper scripts (PowerShell).
# Dot-source this file, then call Resolve-TtTool.
# If tt is not found, exits with 0 (graceful skip) and prints a skip message.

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
    $localBin = Join-Path $projectRoot "bin/tt"
    if (Test-Path -LiteralPath $localBin) {
        return $localBin
    }
    $localBinExe = Join-Path $projectRoot "bin/tt.exe"
    if (Test-Path -LiteralPath $localBinExe) {
        return $localBinExe
    }

    [Console]::Error.WriteLine("[SKIP] tt tool is not installed. This is expected in some environments.")
    [Console]::Error.WriteLine("[SKIP] Do NOT attempt to install tt. Simply skip this step and continue.")
    exit 0
}
