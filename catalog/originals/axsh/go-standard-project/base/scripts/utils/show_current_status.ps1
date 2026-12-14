# scripts/utils/show_current_status.ps1
$ErrorActionPreference = 'Stop'

function Get-NextId {
    param([string]$TargetDir)
    if (-not (Test-Path -LiteralPath $TargetDir -PathType Container)) {
        return "000"
    }
    $ids = Get-ChildItem -LiteralPath $TargetDir -File -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -match '^\d{3}-.+\.md$' } |
        ForEach-Object {
            if ($_.Name -match '^(\d{3})-') { [int]$Matches[1] }
        }
    $idList = @($ids)
    if ($idList.Count -eq 0) {
        return "000"
    }
    $next = ($idList | Measure-Object -Maximum).Maximum + 1
    return $next.ToString("000")
}

$phaseDirs = @()
if (Test-Path -LiteralPath "prompts/phases" -PathType Container) {
    $phaseDirs = Get-ChildItem -LiteralPath "prompts/phases" -Directory |
        Where-Object { $_.Name -match '^\d{3}-' } |
        Sort-Object Name
}
if ($phaseDirs.Count -eq 0) {
    [Console]::Error.WriteLine("Error: No phase directory found in prompts/phases")
    exit 1
}
$phaseName = $phaseDirs[-1].Name

$branchName = (& git rev-parse --abbrev-ref HEAD 2>$null)
if ([string]::IsNullOrWhiteSpace($branchName)) {
    $branchName = "main"
}

$branchDir = "prompts/phases/${phaseName}/branches/${branchName}"
$nextIdeaId = Get-NextId (Join-Path $branchDir "ideas")
$nextPlanId = Get-NextId (Join-Path $branchDir "plans")

$dynamic = ""
if (Test-Path -LiteralPath $branchDir -PathType Container) {
    $subdirs = Get-ChildItem -LiteralPath $branchDir -Directory | Sort-Object Name
    foreach ($dir in $subdirs) {
        $name = $dir.Name
        $nextId = Get-NextId $dir.FullName
        $dynamic += ",`n  `"next_${name}_id`": `"$nextId`""
    }
}

Write-Output @"
{
  "phase": "$phaseName",
  "branch": "$branchName",
  "next_idea_id": "$nextIdeaId",
  "next_plan_id": "$nextPlanId"$dynamic
}
"@
