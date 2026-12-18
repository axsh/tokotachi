# build.ps1 — Full Build & Unit Test Runner (workspace)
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
  --backend-only   Run only the Go backend build & unit tests
  --help           Show this help message

Exit Codes:
  0 = All builds and tests passed
  1 = Build or test failure

Examples:
  # Full build (all components)
  ./scripts/process/build.ps1

  # Backend (Go) only
  ./scripts/process/build.ps1 --backend-only
"@ | Write-Output
}

$BackendOnly = $false
$i = 0
while ($i -lt $args.Count) {
    switch ($args[$i]) {
        '--backend-only' { $BackendOnly = $true; $i += 1 }
        { $_ -in @('--help', '-h') } { Show-Help; exit 0 }
        default {
            Write-Fail "Unknown option: $($args[$i])"
            Show-Help
            exit 1
        }
    }
}

$script:Failed = $false

function Invoke-GoTestPackages([string[]]$Packages) {
    if (-not $Packages -or $Packages.Count -eq 0) { return 0 }
    & go test -v -count=1 @Packages
    return $LASTEXITCODE
}

function Build-Backend {
    Write-Step "Backend (Go): Build & Unit Test"
    Set-Location $ProjectRoot
    if (-not (Test-Path -LiteralPath "go.mod")) {
        Write-Warn "go.mod not found — skipping Go backend build."
        Write-Warn "Initialize the module with: go mod init <module-name>"
        return
    }
    Write-Info "Building Go packages..."
    & go build ./...
    if ($LASTEXITCODE -ne 0) { Write-Fail "Go build failed."; $script:Failed = $true; return }
    Write-Success "Go build succeeded."

    Write-Info "Running Go unit tests (excluding tests/ directory)..."
    $unitPkgs = @(& go list ./... 2>$null | Where-Object { $_ -notmatch '/tests(/|$)' })
    if (-not $unitPkgs) {
        Write-Warn "No Go unit test packages found."
        return
    }
    $code = Invoke-GoTestPackages $unitPkgs
    if ($code -ne 0) { Write-Fail "Go unit tests failed."; $script:Failed = $true; return }
    Write-Success "All Go unit tests passed."
}

function Build-Frontend {
    Write-Step "Frontend: Build & Test"
    $frontendFound = $false
    foreach ($rel in @("frontend", "webview", "ide/webview")) {
        $dir = Join-Path $ProjectRoot $rel
        if (Test-Path -LiteralPath (Join-Path $dir "package.json")) {
            $frontendFound = $true
            Write-Info "Found frontend project at: $dir"
            Set-Location $dir
            Write-Info "Installing dependencies..."
            & npm ci --silent 2>$null
            if ($LASTEXITCODE -ne 0) { & npm install --silent }
            Write-Info "Building frontend..."
            & npm run build
            if ($LASTEXITCODE -ne 0) { Write-Fail "Frontend build failed."; $script:Failed = $true; Set-Location $ProjectRoot; return }
            Write-Success "Frontend build succeeded."
            & npm test --if-present 2>$null
            if ($LASTEXITCODE -ne 0) { Write-Fail "Frontend tests failed."; $script:Failed = $true; Set-Location $ProjectRoot; return }
            Write-Success "Frontend tests passed."
            Set-Location $ProjectRoot
        }
    }
    if (-not $frontendFound) { Write-Warn "No frontend project found — skipping." }
}

function Build-FeatureModule([string]$RelDir, [string]$BinaryName) {
    Write-Step "$RelDir (Go): Build & Unit Test"
    $modDir = Join-Path $ProjectRoot $RelDir
    if (-not (Test-Path -LiteralPath (Join-Path $modDir "go.mod"))) {
        Write-Warn "$RelDir/go.mod not found — skipping."
        return
    }
    Set-Location $modDir
    $isWindows = $IsWindows -or ($env:OS -eq 'Windows_NT')
    $outName = if ($isWindows -and -not $BinaryName.EndsWith('.exe')) { "$BinaryName.exe" } else { $BinaryName }
    Write-Info "Building $BinaryName..."
    & go build -o (Join-Path $ProjectRoot "bin/$outName") .
    if ($LASTEXITCODE -ne 0) { Write-Fail "$BinaryName build failed."; $script:Failed = $true; Set-Location $ProjectRoot; return }
    Write-Success "$BinaryName build succeeded."
    Write-Info "Running $BinaryName unit tests..."
    & go test -v -count=1 ./...
    if ($LASTEXITCODE -ne 0) { Write-Fail "$BinaryName unit tests failed."; $script:Failed = $true; Set-Location $ProjectRoot; return }
    Write-Success "All $BinaryName unit tests passed."
    Set-Location $ProjectRoot
}

function Build-Originals {
    Write-Step "Originals: Build & Unit Test"
    Set-Location $ProjectRoot
    New-Item -ItemType Directory -Force -Path (Join-Path $ProjectRoot "bin") | Out-Null
    $foundAny = $false
    $originals = Join-Path $ProjectRoot "catalog/originals"
    if (Test-Path -LiteralPath $originals) {
        foreach ($gomod in @(Get-ChildItem -LiteralPath $originals -Recurse -Filter go.mod -File)) {
            $foundAny = $true
            $modDir = $gomod.Directory.FullName
            $relDir = $modDir.Substring($ProjectRoot.Length).TrimStart('\','/')
            Write-Step "Original: $relDir"
            Set-Location $modDir
            Write-Info "Running Go unit tests for $relDir..."
            $unitPkgs = @(& go list ./... 2>$null | Where-Object { $_ -notmatch '/integration(/|$)' })
            if (-not $unitPkgs) {
                Write-Warn "No Go unit test packages found for $relDir."
            } else {
                $code = Invoke-GoTestPackages $unitPkgs
                if ($code -ne 0) { Write-Fail "Unit tests failed for $relDir."; $script:Failed = $true; Set-Location $ProjectRoot; return }
                Write-Success "Unit tests passed for $relDir."
            }
            $binName = Split-Path (Split-Path $modDir -Parent) -Leaf
            $suffix = ""
            if ($IsWindows -or ($env:OS -eq 'Windows_NT')) { $suffix = ".exe" }
            $buildTarget = "."
            if (Test-Path -LiteralPath (Join-Path $modDir "cmd") -PathType Container) { $buildTarget = "./cmd/" }
            Write-Info "Building $relDir -> bin/${binName}${suffix} ..."
            & go build -o (Join-Path $ProjectRoot "bin/${binName}${suffix}") $buildTarget
            if ($LASTEXITCODE -ne 0) { Write-Fail "Build failed for $relDir."; $script:Failed = $true; Set-Location $ProjectRoot; return }
            Write-Success "Build succeeded for $relDir → bin/${binName}${suffix}"
            Set-Location $ProjectRoot
        }
    }
    if (-not $foundAny) { Write-Warn "No Go projects found under catalog/originals/." }
}

Write-Host ""
Write-Host "╔══════════════════════════════════════════╗"
Write-Host "║     Build & Unit Test Pipeline           ║"
Write-Host "╚══════════════════════════════════════════╝"
Write-Host ""

$sw = [System.Diagnostics.Stopwatch]::StartNew()
Build-Backend
Build-FeatureModule "features/tt" "tt"
Build-FeatureModule "features/release-note" "release-note"
Build-FeatureModule "features/templatizer" "templatizer"
Build-Originals
if (-not $BackendOnly) { Build-Frontend }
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
