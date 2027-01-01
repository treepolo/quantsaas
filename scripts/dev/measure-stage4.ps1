# Explicit, bounded capacity measurement only. No research queue or release.
param(
    [Parameter(Mandatory)][ValidateSet('Prepare','Check','Probe','Full','Verify','Compare','Prefix','Work','Grid','SignalCheck','Signals')][string]$Mode,
    [Parameter(Mandatory)][ValidatePattern('^[a-z][a-z0-9]{0,22}$')][string]$Source,
    [Parameter(Mandatory)][ValidatePattern('^[a-z][a-z0-9]{0,22}$')][string]$Label,
    [ValidatePattern('^[a-z][a-z0-9]{0,22}$')][string]$Proof,
    [ValidatePattern('^[a-z][a-z0-9]{0,22}$')][string]$Grid,
    [ValidatePattern('^[a-z][a-z0-9]{0,22}$')][string]$Cache,
    [switch]$AVX2,
    [switch]$Worker
)
$ErrorActionPreference = 'Stop'
Set-Location (Resolve-Path "$PSScriptRoot/../..")
$root = "$PWD/.cache/fast4"
$pack = "$root/$Source"
$log = "$root/$Label"
if ($Label -eq $Source) { throw 'Use different names for the log and input.' }
if (($Mode -eq 'Verify') -ne [bool]$Proof) { throw 'Only Verify requires -Proof with the label of a completed Full run.' }
if ($Proof -and !((Get-Content -LiteralPath "$root/$Proof/status.txt" -Raw).StartsWith('PASS Full '))) { throw 'Missing successful Full run.' }
if (($Mode -in @('SignalCheck','Signals')) -ne [bool]$Grid) {throw 'Select the verified expanded grid only for signal measurements.'}
if ($Grid -and !((Get-Content -LiteralPath "$root/$Grid/status.txt" -Raw).StartsWith('PASS Grid '))) {throw 'Incomplete grid.'}
if (($Mode -eq 'Signals') -ne [bool]$Cache) {throw 'Signals requires -Cache pointing to a verified SignalCheck.'}
if ($Cache -and !((Get-Content -LiteralPath "$root/$Cache/status.txt" -Raw).StartsWith('PASS SignalCheck '))) {throw 'SignalCheck required.'}
if (!$Worker) {
    New-Item -Path $root -ItemType Directory -Force | Out-Null
    if (Test-Path -LiteralPath $log) { throw 'Existing log. Choose a new label.' }
    if (($Mode -eq 'Prepare') -eq (Test-Path -LiteralPath $pack)) { throw 'Prepare requires a new source. Later measurements reuse a completed source.' }
    New-Item -Path $log -ItemType Directory | Out-Null
    $args4 = "-NoProfile -File scripts/dev/measure-stage4.ps1 -Mode $Mode -Source $Source -Label $Label -Worker"
    if ($Proof) {$args4+=" -Proof $Proof"}
    if ($Grid) {$args4+=" -Grid $Grid"}
    if ($Cache) {$args4+=" -Cache $Cache"}
    if ($AVX2) {$args4+=' -AVX2'}
    $child = Start-Process -FilePath (Get-Process -Id $PID).Path -ArgumentList $args4 -PassThru -WindowStyle Hidden -WorkingDirectory "$PWD" -RedirectStandardOutput "$log/worker.log" -RedirectStandardError "$log/worker.err"
    Write-Output ("PID={0} summary={1}/status.txt" -f $child.Id,$log)
    return
}
$part = 'guard'
$clock4 = [Diagnostics.Stopwatch]::StartNew()
$summary = "FAIL $Mode"
try {
    $lock4 = [IO.File]::Open("$root/worker.lock",'OpenOrCreate','ReadWrite','None')
    $notice = New-Object -ComObject WScript.Shell
    if ((Get-Item -LiteralPath $root).PSDrive.Free -lt 2GB) {throw 'Disk reserve too small.'}
    python -B -c "import ctypes as c; m=(c.c_ulonglong*8)();m[0]=64; assert c.windll.kernel32.GlobalMemoryStatusEx(c.byref(m)) and m[2]>=(2600<<20); print('start_free_mib',m[2]>>20)"
    if ($LASTEXITCODE) {throw 'Insufficient free memory.'}
    $env:GOROOT="$PWD/.tools/go1.26.3/go"
    $env:PATH="$env:GOROOT/bin;$env:PATH"
    $env:GOCACHE="$PWD/.tools/gocache"
    $env:GOMODCACHE="$PWD/.tools/gomodcache"
    $env:GOPATH="$PWD/.tools/gopath"
    $env:GOTMPDIR=$env:TEMP=$env:TMP=$log
    $env:GOTELEMETRY='off'
    $env:CGO_ENABLED='0'
    # Keep the standard scalar ledger's separate rounding. v3 enables
    # contraction to FMA even outside the explicitly vectorized kernel.
    $env:GOAMD64='v1'
    $env:GOEXPERIMENT=''
    if ($AVX2) {
        $env:GOEXPERIMENT='simd'
    }
    $env:GOMEMLIMIT='240MiB'
    $env:GOMAXPROCS='2'
    $env:GOFLAGS='-p=1'
    $env:GOTOOLCHAIN='local'
    $env:GOPROXY='off'
    $env:QS_TIMING_INPUT=$Source
    $env:QS_TIMING_RUN=$Label
    $env:QS_TIMING_PROOF=$Proof
    $env:QS_TIMING_GRID=$Grid
    $env:QS_TIMING_CACHE=$Cache
    if ($Mode -eq 'Signals' -and (Get-Item -LiteralPath $root).PSDrive.Free -lt 14GB) {throw 'Insufficient disk for bounded signal stripes.'}
    if ($Mode -eq 'Prepare') {
        New-Item -ItemType Directory -Path $pack | Out-Null
    } else {
        $fingerprint = (Get-FileHash -LiteralPath "$pack/input.json" -Algorithm SHA256).Hash.ToLowerInvariant()
        if ((Get-Content -LiteralPath "$pack/verified.id" -Raw).Trim() -cne $fingerprint) {throw 'Input manifest changed.'}
        $env:QS_TIMING_HASH=$fingerprint
    }
    if ($Mode -in @('Check','Verify','Compare')) {
        $part='account'
        & "$env:GOROOT/bin/go.exe" test ./internal/universe/twbatch
        if ($LASTEXITCODE) {throw 'Account regression failed.'}
    }
    $part='build'
    & "$env:GOROOT/bin/go.exe" test -c -tags stage4capacity -o "$log/speed.test.exe" ./cmd/contest-structure
    if ($LASTEXITCODE) {throw 'Capacity build failed.'}
    $part='authorization'
    & .\scripts\dev\quant-login.ps1 6>$null | Out-Null
    if (!$env:QUANTSAAS_API_TOKEN) {throw 'No authorized local API.'}
    $checks=@('Small',$Mode)
    if ($Mode -eq 'Compare') { $checks=@('Small','Check','Probe') }
    foreach ($case in $checks) {
        $part=$case
        $lines = & "$log/speed.test.exe" ('-test.run=^TestSpeed4{0}$' -f $case) '-test.v' '-test.timeout=50m' 2>&1
        $result=$LASTEXITCODE
        $lines | Set-Content -LiteralPath "$log/$case.log" -Encoding utf8
        if ($result -ne 0 -or !($lines -match "^--- PASS: TestSpeed4$case ")) {throw "Check $case.log"}
        if ($case -eq 'Small' -and $AVX2 -and !($lines -match 'kernel=avx2-f64')) {throw 'Vector kernel not active.'}
    }
    if ($Mode -eq 'Prepare') {
        $fingerprint = (Get-FileHash -LiteralPath "$pack/input.json" -Algorithm SHA256).Hash.ToLowerInvariant()
        if (!($lines -match "id=$fingerprint")) {throw 'No authenticated manifest.'}
        Set-Content -LiteralPath "$pack/verified.id" -Value $fingerprint
    }
    $summary="PASS $Mode"
} catch {
    $summary="FAIL $Mode ($part)"
    Write-Output $_.Exception.Message
} finally {
    if ($lock4) {$lock4.Dispose()}
    $seconds=[math]::Round($clock4.Elapsed.TotalSeconds,2)
    Set-Content -LiteralPath "$log/status.txt" -Value "$summary elapsed_s=$seconds"
    if ($notice) {$notice.Popup("QuantSaaS $Label $summary",4,'QuantSaaS',64) | Out-Null}
}
