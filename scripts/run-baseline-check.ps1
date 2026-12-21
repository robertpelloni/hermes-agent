<#
.SYNOPSIS
Baseline verification for hermes-agent (queue items 1-2). Run once after
the shell sandbox is restored. Read-only for git/gates; the hermes step
dot-sources activate.ps1, which runs setup-hermes.ps1 -RuntimeOnly (PM
sync) and uses a disposable HERMES_HOME that is restored afterwards.

.DESCRIPTION
Runs, in order: git status/log, per-ref branch check, drift count (local
refs), refresh commit show, drift checker, hermes --version (disposable
HERMES_HOME; no conversation — that needs model credentials), repo gates
(just check, just test tests/agent/), Go tests.
Each step reports PASS/FAIL/WARN/SKIP; failures do not stop later steps.
Drift over threshold (drift-checker exit 2) is WARN, not FAIL.
Never merges, pushes, or edits tracked files.

.EXAMPLE
powershell -File scripts/run-baseline-check.ps1
powershell -File scripts/run-baseline-check.ps1 -SkipSmoke
#>
param(
    [switch]$SkipSmoke,
    [switch]$SkipGo
)

$ErrorActionPreference = 'Continue'
Set-Location (Split-Path $PSScriptRoot -Parent)
$results = [System.Collections.Generic.List[string]]::new()
$script:stepOutcome = $null
function Step([string]$Name, [scriptblock]$Body) {
    Write-Output "`n=== $Name ==="
    $script:stepOutcome = $null
    try {
        & $Body
        if ($script:stepOutcome) {
            $results.Add("$($script:stepOutcome): $Name")
        } elseif ($?) {
            $results.Add("PASS: $Name")
        } else {
            $results.Add("FAIL: $Name (exit $LASTEXITCODE)")
        }
    } catch {
        Write-Output "ERROR: $($_.Exception.Message)"
        $results.Add("FAIL: $Name ($($_.Exception.Message))")
    }
}
function Skip-Step([string]$Reason) {
    Write-Output "SKIP: $Reason"
    $script:stepOutcome = 'SKIP'
}

Step 'git status' { git status -sb; git status --short }
Step 'git log -20' { git log --oneline -20 }
Step 'branch check' {
    foreach ($ref in @(
        'refs/heads/main',
        'refs/heads/backup/pre-refresh-20261206',
        'refs/heads/refresh/20261206',
        'refs/remotes/upstream/main'
    )) {
        $sha = (git rev-parse --verify --quiet $ref | Out-String).Trim()
        if (-not $? -or -not $sha) { throw "ref not found: $ref" }
        Write-Output "$ref $sha"
    }
}
Step 'drift count (local refs)' { git rev-list --left-right --count refs/heads/main...refs/remotes/upstream/main }
Step 'refresh commit 5f978882' { git show 5f9788823e27ce1677c2c161b466f3bdbd703fba --stat | Select-Object -First 80 }
Step 'drift checker' {
    powershell -File scripts/check-upstream-drift.ps1
    if ($LASTEXITCODE -eq 2) {
        Write-Output 'Drift exceeds threshold: WARN, plan a manual refresh.'
        $script:stepOutcome = 'WARN'
    } elseif ($LASTEXITCODE -ne 0) {
        throw "drift checker failed (exit $LASTEXITCODE)"
    }
}

if (-not $SkipSmoke) {
    Step 'hermes --version' {
        $priorHermesHome = $env:HERMES_HOME
        $priorEap = $ErrorActionPreference
        try {
            $smokeHome = Join-Path $env:TEMP 'hermes-smoke-home'
            New-Item -ItemType Directory -Force -Path $smokeHome | Out-Null
            $env:HERMES_HOME = $smokeHome
            if (Test-Path .\activate.ps1) { . .\activate.ps1 }
            hermes --version
            if (-not $?) { throw 'hermes --version failed' }
            Write-Output "Smoke HERMES_HOME: $smokeHome (disposable, safe to delete)"
            Write-Output 'No smoke conversation: that needs model credentials, out of scope here.'
        } finally {
            if (Test-Path function:deactivate) { deactivate }
            if ($null -eq $priorHermesHome) { Remove-Item env:HERMES_HOME -ErrorAction SilentlyContinue }
            else { $env:HERMES_HOME = $priorHermesHome }
            $ErrorActionPreference = $priorEap
        }
    }
} else {
    $results.Add('SKIP: hermes --version (-SkipSmoke)')
}

Step 'repo gate: just check' {
    # Check $LASTEXITCODE explicitly: `$?` after an if-block reports the
    # block, not the recipe, which made failed recipes read PASS.
    if (Get-Command just -ErrorAction SilentlyContinue) { just check; if ($LASTEXITCODE -ne 0) { throw "just check failed (exit $LASTEXITCODE)" } }
    else { Skip-Step 'just not on PATH; run just check manually (canonical gate, Justfile:39-40)' }
}
Step 'repo gate: just test tests/agent/' {
    if (Get-Command just -ErrorAction SilentlyContinue) { just test tests/agent/; if ($LASTEXITCODE -ne 0) { throw "just test failed (exit $LASTEXITCODE)" } }
    else { Skip-Step 'just not on PATH; run just test tests/agent/ manually (Justfile:99-100)' }
}

if (-not $SkipGo) {
    Step 'go test ./pkg/... ./cmd/...' {
        if (Get-Command go -ErrorAction SilentlyContinue) { go test ./pkg/... ./cmd/... }
        else { Skip-Step 'go not on PATH' }
    }
} else {
    $results.Add('SKIP: go test (-SkipGo)')
}

Write-Output "`n=== SUMMARY ==="
$results | ForEach-Object { Write-Output $_ }
if ($results -match '^FAIL') { exit 1 }
exit 0
