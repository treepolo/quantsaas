# Requires a local, completed SQLite snapshot, never a live DB or WAL file.
$ErrorActionPreference = 'Stop'
$root = Resolve-Path (Join-Path $PSScriptRoot '../..')
Push-Location $root
try {
    $dir = Join-Path $root ('.cache/stage6/replay-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $dir | Out-Null
    $env:S6ROOT = $dir
    $env:S6STRICT = '1'
    $env:GOCACHE = "$root\.cache\gobuild-local"
    $env:GOMODCACHE = "$root\.tools\gomodcache"
    $env:GOTMPDIR = $dir
    $env:GOPROXY = 'off'
    $env:GOTOOLCHAIN = 'local'
    $env:GOTELEMETRY = 'off'
    $env:GOENV = 'off'
    $env:TEMP = $dir
    $env:TMP = $dir
    $go = "$root\.tools\go1.26.3\go\bin\go.exe"
    Write-Output $dir
    python -B scripts/dev/testdata/freeze_research.py
    if ($LASTEXITCODE) { throw 'Snapshot verification failed' }
    & $go test "-overlay=$dir/overlay.json" -run '^TestFreezeResearch$' -count=1 ./internal/resonance
    if ($LASTEXITCODE) { throw 'Baseline export failed' }
    & $go test -count=1 -v ./internal/researchcore/... ./internal/saas/research
    if ($LASTEXITCODE) { throw 'Research verification failed' }
} finally {
    Pop-Location
}
