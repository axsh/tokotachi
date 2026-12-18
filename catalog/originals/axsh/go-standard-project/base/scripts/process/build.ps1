# build.ps1 — Full Build & Unit Test Runner (catalog template)
$ErrorActionPreference = 'Stop'

$ScriptDir = $PSScriptRoot
$ProjectRoot = (Resolve-Path (Join-Path $ScriptDir "../..")).Path

function Write-Info([string]$Message) { Write-Host "[INFO] $Message" }
function Write-Success([string]$Message) { Write-Host "[PASS] $Message" }
function Write-Warn([string]$Message) { Write-Host "[WARN] $Message" }
function Write-Fail([string]$Message) { Write-Host "[FAIL] $Message" }
function Write-Step([string]$Message) { Write-Host "===> $Message" }

function Show-Help {
    @"
Usage: ./scripts/process/build.ps1 [OPTIONS]

Builds the entire project and runs unit tests.
Integration tests (under tests/) are excluded.

Options:
  --help           Show this help message

Exit Codes:
  0 = All builds and tests passed
  1 = Build or test failure

Examples:
  # Full build
  ./scripts/process/build.ps1

"@ | Write-Output
}

$i = 0
while ($i -lt $args.Count) {
    switch ($args[$i]) {
        { $_ -in @('--help', '-h') } { Show-Help; exit 0 }
        default {
            Write-Fail "Unknown option: $($args[$i])"
            Show-Help
            exit 1
        }
    }
}

$script:Failed = $false

function Build-Go {
    Write-Step "Go: Build & Unit Test"
    Set-Location $ProjectRoot
    New-Item -ItemType Directory -Force -Path (Join-Path $ProjectRoot "bin") | Out-Null

    $foundAny = $false
    $featureRoot = Join-Path $ProjectRoot "features"
    if (Test-Path -LiteralPath $featureRoot -PathType Container) {
        foreach ($dir in @(Get-ChildItem -LiteralPath $featureRoot -Directory)) {
            $featureDir = $dir.FullName
            $goMod = Join-Path $featureDir "go.mod"
            if (-not (Test-Path -LiteralPath $goMod)) {
                Write-Info "Skipping $($dir.Name) — no go.mod found."
                continue
            }
            $foundAny = $true
            $featureName = $dir.Name
            Write-Step "Feature: $featureName"
            Set-Location $featureDir

            Write-Info "Running Go unit tests for $featureName (excluding tests/ directory)..."
            $unitPkgs = @(& go list ./... 2>$null | Where-Object { $_ -notmatch '/tests(/|$)' })
            if (-not $unitPkgs) {
                Write-Warn "No Go unit test packages found for $featureName."
            } else {
                & go test -v -count=1 @unitPkgs
                if ($LASTEXITCODE -ne 0) {
                    Write-Fail "Unit tests failed for $featureName."
                    $script:Failed = $true
                    Set-Location $ProjectRoot
                    return
                }
                Write-Success "Unit tests passed for $featureName."
            }

            Write-Info "Building $featureName..."
            $out = Join-Path $ProjectRoot "bin/$featureName"
            & go build -o $out ./...
            if ($LASTEXITCODE -ne 0) {
                Write-Fail "Build failed for $featureName."
                $script:Failed = $true
                Set-Location $ProjectRoot
                return
            }
            Write-Success "Build succeeded for $featureName → bin/$featureName"
            Set-Location $ProjectRoot
        }
    }

    if (-not $foundAny) {
        Write-Warn "No Go projects found under features/*/."
        Write-Warn "Expected structure: features/{name}/go.mod"
    }
}

Write-Host ""
Write-Host "╔══════════════════════════════════════════╗"
Write-Host "║     Build & Unit Test Pipeline           ║"
Write-Host "╚══════════════════════════════════════════╝"
Write-Host ""

$sw = [System.Diagnostics.Stopwatch]::StartNew()
Build-Go
$sw.Stop()
$elapsed = [int]$sw.Elapsed.TotalSeconds

Write-Host ""
Write-Host "─────────────────────────────────────────────"
if ($script:Failed) {
    Write-Fail "Build pipeline FAILED (${elapsed}s)"
    Write-Host "Fix the errors above before running integration tests."
    exit 1
}
Write-Success "Build pipeline PASSED (${elapsed}s)"
Write-Host "Ready for integration tests: ./scripts/process/integration_test.ps1"
exit 0
