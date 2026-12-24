# integration_test.ps1 — Integration & E2E Test Runner (workspace)
$ErrorActionPreference = 'Stop'

$ScriptDir = $PSScriptRoot
$ProjectRoot = (Resolve-Path (Join-Path $ScriptDir "../..")).Path
$TmpDir = Join-Path $ProjectRoot "tmp"
$LastFailedFile = Join-Path $TmpDir ".last_failed_tests"

function Write-Info([string]$Message) { Write-Host "[INFO] $Message" }
function Write-Success([string]$Message) { Write-Host "[PASS] $Message" }
function Write-Warn([string]$Message) { Write-Host "[WARN] $Message" }
function Write-Fail([string]$Message) { Write-Host "[FAIL] $Message" }
function Write-Step([string]$Message) { Write-Host "===> $Message" }

function Show-Help {
    @"
Usage: ./scripts/process/integration_test.ps1 [OPTIONS]

Runs integration tests in the tests/ directory.
Each subdirectory under tests/ is treated as a "category".
Supports both Go (*_test.go) and Python (test_*.py / pytest) tests.

Options:
  --categories <c1,c2>    Comma-separated list of test categories to run
                           (subdirectory names under tests/)
  --specify <Filter>      Run only tests matching the given filter
                           (Go: passed to 'go test -run',
                            Python: passed to 'pytest -k')
  --resume                Resume from the last failed test category
  --help                  Show this help message

Notes:
  Categories with a .opt-in-only marker (e.g. live-gitlab) are skipped when
  discovering all categories; pass them explicitly via --categories.

Exit Codes:
  0 = All tests passed
  1 = One or more tests failed

Examples:
  # Run all integration tests
  ./scripts/process/integration_test.ps1

  # Run only 'llm' and 'taskengine' categories
  ./scripts/process/integration_test.ps1 --categories "llm,taskengine"

  # Run a specific test by name
  ./scripts/process/integration_test.ps1 --specify "TestNewFeature"

  # Combine category and test name filter
  ./scripts/process/integration_test.ps1 --categories "llm" --specify "TestGeminiAPI"

  # Run Python integration tests
  ./scripts/process/integration_test.ps1 --categories "integration-test"

  # Resume from last failure point
  ./scripts/process/integration_test.ps1 --resume
"@ | Write-Output
}

$Categories = ""
$Specify = ""
$Resume = $false
$i = 0
while ($i -lt $args.Count) {
    switch ($args[$i]) {
        '--categories' {
            if (($i + 1) -ge $args.Count -or [string]::IsNullOrWhiteSpace([string]$args[$i + 1])) {
                Write-Fail "--categories requires a value"; exit 1
            }
            $Categories = [string]$args[$i + 1]; $i += 2
        }
        '--specify' {
            if (($i + 1) -ge $args.Count -or [string]::IsNullOrWhiteSpace([string]$args[$i + 1])) {
                Write-Fail "--specify requires a value"; exit 1
            }
            $Specify = [string]$args[$i + 1]; $i += 2
        }
        '--resume' { $Resume = $true; $i += 1 }
        { $_ -in @('--help', '-h') } { Show-Help; exit 0 }
        default {
            Write-Fail "Unknown option: $($args[$i])"
            Show-Help
            exit 1
        }
    }
}

if ($env:GITHUB_TOKEN -and $env:GITHUB_TOKEN -like '*antigravitydummytoken*') {
    Write-Warn "Detected Antigravity dummy GITHUB_TOKEN — clearing it."
    Remove-Item Env:GITHUB_TOKEN -ErrorAction SilentlyContinue
}

function Ensure-Tmp { New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null }

function Detect-CategoryLang([string]$TestDir) {
    if (Get-ChildItem -LiteralPath $TestDir -Filter '*_test.go' -File -ErrorAction SilentlyContinue) { return 'go' }
    if ((Get-ChildItem -LiteralPath $TestDir -Filter 'test_*.py' -File -ErrorAction SilentlyContinue) -or
        (Test-Path -LiteralPath (Join-Path $TestDir 'conftest.py'))) { return 'python' }
    return 'none'
}

function Discover-Categories {
    $testsDir = Join-Path $ProjectRoot 'tests'
    if (-not (Test-Path -LiteralPath $testsDir -PathType Container)) { return ,@() }
    $out = @()
    Get-ChildItem -LiteralPath $testsDir -Directory | ForEach-Object {
        if (Test-Path -LiteralPath (Join-Path $_.FullName '.opt-in-only')) { return }
        $lang = Detect-CategoryLang $_.FullName
        if ($lang -ne 'none') { $out += $_.Name }
    }
    return ,@($out)
}

function Get-TargetCategories {
    if ($Resume) {
        if (-not (Test-Path -LiteralPath $LastFailedFile)) {
            Write-Warn "No previous failure record found. Running all categories."
            return Discover-Categories
        }
        $failedCat = (Get-Content -LiteralPath $LastFailedFile -TotalCount 1).Trim()
        Write-Info "Resuming from failed category: $failedCat"
        $all = @(Discover-Categories)
        $found = $false
        $out = @()
        foreach ($cat in $all) {
            if ($cat -eq $failedCat) { $found = $true }
            if ($found) { $out += $cat }
        }
        if (-not $found) {
            Write-Warn "Previously failed category '$failedCat' not found. Running all."
            return Discover-Categories
        }
        return ,@($out)
    }
    if (-not [string]::IsNullOrWhiteSpace($Categories)) {
        return ,@($Categories.Split(',') | ForEach-Object { $_.Trim() } | Where-Object { $_ })
    }
    return Discover-Categories
}

function Run-GoTests([string]$Category, [string]$TestDir) {
    Write-Step "Running Go integration tests: $Category"
    $goArgs = @('-v', '-count=1')
    if (-not [string]::IsNullOrWhiteSpace($Specify)) { $goArgs += @('-run', $Specify) }
    if (Test-Path -LiteralPath (Join-Path $TestDir 'go.mod')) {
        Set-Location $TestDir
        & go test @goArgs ./...
        $code = $LASTEXITCODE
        Set-Location $ProjectRoot
        if ($code -eq 0) { Write-Success "Category '$Category' (Go) — all tests passed."; return $true }
        Write-Fail "Category '$Category' (Go) — tests FAILED."; return $false
    }
    Set-Location $ProjectRoot
    Push-Location $TestDir
    $pkg = & go list . 2>$null
    Pop-Location
    if ([string]::IsNullOrWhiteSpace($pkg)) { $pkg = "./tests/$Category" }
    & go test @goArgs $pkg
    if ($LASTEXITCODE -eq 0) { Write-Success "Category '$Category' (Go) — all tests passed."; return $true }
    Write-Fail "Category '$Category' (Go) — tests FAILED."; return $false
}

function Run-PythonTests([string]$Category, [string]$TestDir) {
    Write-Step "Running Python integration tests: $Category"
    $pythonCmd = if (Get-Command python -ErrorAction SilentlyContinue) { 'python' } else { 'python3' }
    & $pythonCmd -m pytest --version 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) {
        Write-Fail "pytest is not installed. Install with: pip install pytest"
        return $false
    }
    $pytestArgs = @('-v', '--tb=short')
    if (-not [string]::IsNullOrWhiteSpace($Specify)) { $pytestArgs += @('-k', $Specify) }
    $pytestArgs += $TestDir
    Set-Location $ProjectRoot
    & $pythonCmd -m pytest @pytestArgs
    if ($LASTEXITCODE -eq 0) { Write-Success "Category '$Category' (Python) — all tests passed."; return $true }
    Write-Fail "Category '$Category' (Python) — tests FAILED."; return $false
}

function Run-CategoryTests([string]$Category) {
    $testDir = Join-Path $ProjectRoot "tests/$Category"
    if (-not (Test-Path -LiteralPath $testDir -PathType Container)) {
        Write-Warn "Category directory not found: tests/$Category — skipping"
        return $true
    }
    switch (Detect-CategoryLang $testDir) {
        'go' { return Run-GoTests $Category $testDir }
        'python' { return Run-PythonTests $Category $testDir }
        default { Write-Warn "No test files in tests/$Category — skipping"; return $true }
    }
}

function Save-FailureInfo([string]$FailedCategory) {
    Ensure-Tmp
    Set-Content -LiteralPath $LastFailedFile -Value $FailedCategory -NoNewline
    Write-Info "Failure recorded in $LastFailedFile (use --resume to continue)"
}

function Clear-FailureInfo {
    Remove-Item -LiteralPath $LastFailedFile -ErrorAction SilentlyContinue
}

Write-Host ""
Write-Host "╔══════════════════════════════════════════╗"
Write-Host "║     Integration Test Pipeline            ║"
Write-Host "╚══════════════════════════════════════════╝"
Write-Host ""

Set-Location $ProjectRoot
if (-not (Test-Path -LiteralPath 'tests' -PathType Container)) {
    Write-Warn "tests/ directory not found — no integration tests to run."
    exit 0
}
if (Test-Path -LiteralPath 'settings/test/config.yaml') {
    Write-Info "Test configuration found: settings/test/config.yaml"
} else {
    Write-Info "Test configuration not found: settings/test/config.yaml (optional)"
}

Ensure-Tmp
$sw = [System.Diagnostics.Stopwatch]::StartNew()
$cats = @(Get-TargetCategories)
if (-not $cats -or $cats.Count -eq 0) {
    Write-Warn "No test categories found under tests/."
    exit 0
}

Write-Info "Categories to run:"
foreach ($cat in $cats) {
    $lang = Detect-CategoryLang (Join-Path $ProjectRoot "tests/$cat")
    Write-Host "  • $cat [$lang]"
}
if (-not [string]::IsNullOrWhiteSpace($Specify)) { Write-Info "Test filter: $Specify" }
Write-Host ""

$total = 0; $passed = 0; $failedCount = 0
$failedCats = New-Object System.Collections.Generic.List[string]
foreach ($category in $cats) {
    if ([string]::IsNullOrWhiteSpace($category)) { continue }
    $total += 1
    if (Run-CategoryTests $category) {
        $passed += 1
    } else {
        $failedCount += 1
        $failedCats.Add($category)
        Save-FailureInfo $category
    }
    Write-Host ""
}

$elapsed = [int]$sw.Elapsed.TotalSeconds
Write-Host "─────────────────────────────────────────────"
Write-Host "Integration Test Summary"
Write-Host "  Total categories:  $total"
Write-Host "  Passed:            $passed"
Write-Host "  Failed:            $failedCount"
Write-Host "  Elapsed:           ${elapsed}s"

if ($failedCats.Count -gt 0) {
    Write-Host ""
    Write-Fail "Failed categories:"
    foreach ($cat in $failedCats) { Write-Host "  ✗ $cat" }
    Write-Host ""
    Write-Host "To re-run a failed test:"
    Write-Host "  ./scripts/process/integration_test.ps1 --categories `"$($failedCats[0])`" --specify `"TestName`""
    Write-Host ""
    Write-Host "To resume from failure point:"
    Write-Host "  ./scripts/process/integration_test.ps1 --resume"
    exit 1
}

Clear-FailureInfo
Write-Success "All integration tests passed! (${elapsed}s)"
exit 0
