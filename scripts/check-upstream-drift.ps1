<#
.SYNOPSIS
Read-only upstream drift check for this fork.

.DESCRIPTION
Reports how far local main is behind and ahead of upstream/main using
local refs only. It never merges, rebases, pushes, or changes refs.
Pass -Fetch to refresh remote refs first (network access, still no merge).

Exit codes: 0 = at or under threshold, 2 = behind exceeds threshold,
1 = git/ref error. Run weekly; act before drift grows large again
(the 2026-12-06 refresh had to cross 67,559 commits).

.EXAMPLE
powershell -File scripts/check-upstream-drift.ps1
powershell -File scripts/check-upstream-drift.ps1 -Fetch -Threshold 500
#>
param(
    [ValidateRange(0, 1000000)]
    [int]$Threshold = 500,
    [switch]$Fetch
)

$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)

try {
    if ($Fetch) {
        git fetch upstream --quiet
        if (-not $?) { throw 'git fetch upstream failed' }
    }

    $main = (git rev-parse --verify --quiet refs/heads/main | Out-String).Trim()
    if (-not $? -or -not $main) { throw 'refs/heads/main not found' }
    $upstream = (git rev-parse --verify --quiet refs/remotes/upstream/main | Out-String).Trim()
    if (-not $? -or -not $upstream) { throw 'refs/remotes/upstream/main not found (run with -Fetch once)' }

    $counts = (git rev-list --left-right --count refs/heads/main...refs/remotes/upstream/main | Out-String).Trim()
    if (-not $? -or -not $counts) { throw 'git rev-list failed' }
    $parts = @($counts -split '\s+' | Where-Object { $_ -ne '' })
    if ($parts.Count -ne 2) { throw "unexpected git rev-list output: $counts" }
    $ahead = [int]$parts[0]
    $behind = [int]$parts[1]

    Write-Output "main         $main"
    Write-Output "upstream/main $upstream"
    Write-Output "ahead=$ahead behind=$behind threshold=$Threshold"

    if ($behind -gt $Threshold) {
        Write-Output "WARN: behind exceeds threshold. Plan a manual refresh; do not auto-merge."
        exit 2
    }
    Write-Output "OK: drift is within threshold."
    exit 0
}
catch {
    Write-Output "ERROR: $($_.Exception.Message)"
    exit 1
}
