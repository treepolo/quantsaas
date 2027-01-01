# Read-only source tree. Each step is applied to the last verified winner.
param([switch]$Worker)
$ErrorActionPreference='Stop'
Set-Location (Resolve-Path "$PSScriptRoot/../..")
$root="$PWD/.cache/fast4"
$dir="$root/series3"
if (!$Worker) {
    New-Item -ItemType Directory -Path $dir | Out-Null
    $child=Start-Process -FilePath (Get-Process -Id $PID).Path -WindowStyle Hidden -WorkingDirectory "$PWD" -ArgumentList '-NoProfile -File scripts/dev/stage4-series.ps1 -Worker' -PassThru -RedirectStandardOutput "$dir/worker.log" -RedirectStandardError "$dir/worker.err"
    Write-Output "PID=$($child.Id) summary=$dir/status.txt"
    return
}
$state='FAIL'
try {
    $notice=New-Object -ComObject WScript.Shell
    $best=1720210
    $source=[IO.File]::ReadAllText("$PWD/cmd/contest-structure/capacity4/ledger.cpp").Replace("`r","")
    if ((git hash-object --path=cmd/contest-structure/capacity4/ledger.cpp cmd/contest-structure/capacity4/ledger.cpp) -notlike '3ed35df*') {throw 'Expected the restored third version.'}
    $steps=Get-Content -Raw -Encoding UTF8 "$PSScriptRoot/stage4-series.json" | ConvertFrom-Json
    foreach($step in $steps) {
        $label="iter$($step.id)v3"
        $state="FAIL $label"
        $trial=$source
        foreach($edit in $step.edits) {
            $token=$edit.before
            if ($trial.IndexOf($token) -lt 0 -or $trial.IndexOf($token) -ne $trial.LastIndexOf($token)) {throw "Patch mismatch $label"}
            $trial=$trial.Replace($token,$edit.after)
        }
        if($trial -ceq $source) {throw 'No change'}
        New-Item -ItemType Directory -Path "$root/$label" | Out-Null
        [IO.File]::WriteAllText("$root/$label/trial.cpp",$trial)
        # Local admission guard only. No monitoring of running experiments.
        python -B -c "import ctypes as c,time; m=(c.c_ulonglong*8)();m[0]=64; stop=time.monotonic()+28800
while c.windll.kernel32.GlobalMemoryStatusEx(c.byref(m)) and m[2]<(3072<<20) and time.monotonic()<stop: time.sleep(30)
assert m[2]>=(3072<<20)"
        if($LASTEXITCODE){throw 'Insufficient memory'}
        & (Get-Process -Id $PID).Path -NoProfile -File scripts/dev/measure-stage4.ps1 -Mode Iterate -Source sourcea -Label $label -AVX2 -Worker -SeriesTrial
        $status=Get-Content -Raw "$root/$label/status.txt"
        if($LASTEXITCODE -or $status -notmatch '^PASS Iterate ') {throw $status}
        $data=Get-Content -Raw "$root/$label/Iterate.log"
        if($data -notmatch 'variant=3 tile=1 workers=6 pairs=256 differences=0 seconds=(\d+)\.(\d{6})') {throw 'Invalid trial coverage'}
        $us=[int]$Matches[1]*1000000+[int]$Matches[2]
        if ($us -le 0) {throw 'Invalid duration'}
        $decision='rollback'
        if($us -lt $best) {
            $best=$us
            $source=$trial
            $decision='keep'
            [IO.File]::WriteAllText("$dir/best.cpp",$source)
        }
        "$label $us $decision best_us=$best" | Add-Content "$dir/results.txt"
    }
    $state="PASS best_us=$best"
} finally {
    $state | Set-Content "$dir/status.txt"
    if ($notice) {$notice.Popup("QuantSaaS series3 $state",6,'QuantSaaS',64) | Out-Null}
}
