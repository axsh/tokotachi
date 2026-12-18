# integration_test.ps1 — Integration Test Runner (catalog template)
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
Usage: ./scripts/process/integration_test.ps1 [OPTIONS]

Runs Go integration tests in the tests/ directory.
Requires tests/go.mod to exist.

Options:
  --specify <Filter>   Run only tests matching the filter
                       (passed to 'go test -run')
  --help               Show this help message

Exit Codes:
  0 = All tests passed (or no tests to run)
  1 = Test failure

Examples:
  # Run all integration tests
  ./scripts/process/integration_test.ps1

  # Run a specific test by name
  ./scripts/process/integration_test.ps1 --specify "TestNewFeature"
"@ | Write-Output
}

$Specify = ""
$i = 0
while ($i -lt $args.Count) {
    switch ($args[$i]) {
        '--specify' {
            if (($i + 1) -ge $args.Count -or [string]::IsNullOrWhiteSpace([string]$args[$i + 1])) {
                Write-Fail "--specify requires a value"
                exit 1
            }
            $Specify = [string]$args[$i + 1]
            $i += 2
        }
        { $_ -in @('--help', '-h') } { Show-Help; exit 0 }
        default {
            Write-Fail "Unknown option: $($args[$i])"
            Show-Help
            exit 1
        }
    }
}

Write-Host ""
Write-Host "╔══════════════════════════════════════════╗"
Write-Host "║     Integration Test Pipeline            ║"
Write-Host "╚══════════════════════════════════════════╝"
Write-Host ""

Set-Location $ProjectRoot
$sw = [System.Diagnostics.Stopwatch]::StartNew()

if (-not (Test-Path -LiteralPath "tests" -PathType Container)) {
    Write-Warn "tests/ directory not found — no integration tests to run."
    exit 0
}
if (-not (Test-Path -LiteralPath "tests/go.mod")) {
    Write-Warn "tests/go.mod not found — no integration tests to run."
    exit 0
}

Write-Step "Running Go integration tests"
Set-Location (Join-Path $ProjectRoot "tests")
$goArgs = @('-v', '-count=1')
if (-not [string]::IsNullOrWhiteSpace($Specify)) {
    $goArgs += @('-run', $Specify)
    Write-Info "Test filter: $Specify"
}
& go test @goArgs ./...
$code = $LASTEXITCODE
$sw.Stop()
$elapsed = [int]$sw.Elapsed.TotalSeconds
Write-Host ""
Write-Host "─────────────────────────────────────────────"
if ($code -eq 0) {
    Write-Success "All integration tests passed! (${elapsed}s)"
    exit 0
}
Write-Fail "Integration tests FAILED. (${elapsed}s)"
exit 1
