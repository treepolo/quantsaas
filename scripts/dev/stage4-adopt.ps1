# Verify the complete decision chain before bringing the winning source back.
param([Parameter(Mandatory)][int]$AfterPid)
$ErrorActionPreference='Stop'
Set-Location (Resolve-Path "$PSScriptRoot/../..")
$root="$PWD/.cache/fast4"
$dir="$root/series3"
$state='FAIL'
try {
    $notice=New-Object -ComObject WScript.Shell
    $prior=Get-Process -Id $AfterPid -ErrorAction SilentlyContinue
    if($prior) {$prior.WaitForExit()}
    if((Get-Content "$dir/status.txt" -Raw) -notmatch '^PASS best_us=') {throw 'Series incomplete'}
    $path="$PWD/cmd/contest-structure/capacity4/ledger.cpp"
    $base=[IO.File]::ReadAllText($path)
    if((git hash-object --path=cmd/contest-structure/capacity4/ledger.cpp cmd/contest-structure/capacity4/ledger.cpp) -ne '3ed35df6ba7c94bfef55fd31abe26c3833e233ac') {throw 'Source changed'}
    $best=1720210
    $src=$base.Replace("`r","")
    $steps=Get-Content -Raw -Encoding UTF8 "$PSScriptRoot/stage4-series.json" | ConvertFrom-Json
    $results=@(Get-Content "$dir/results.txt")
    if($steps.Count -ne 14 -or $results.Count -ne $steps.Count){throw 'Incomplete steps'}
    foreach($step in $steps){
        $label="iter$($step.id)v3"
        $candidate=$src
        foreach($edit in $step.edits){$candidate=$candidate.Replace($edit.before,$edit.after)}
        if($candidate -cne [IO.File]::ReadAllText("$root/$label/trial.cpp")){throw "Source mismatch $label"}
        $log=Get-Content -Raw "$root/$label/Iterate.log"
        if($log -notmatch '--- PASS: TestSpeed4Iterate ' -or $log -notmatch 'variant=3 tile=1 workers=6 pairs=256 differences=0 seconds=(\d+)\.(\d{6})'){throw "Invalid test $label"}
        $us=[int]$Matches[1]*1000000+[int]$Matches[2]
        $decision='rollback'
        if($us -lt $best){$src=$candidate;$best=$us;$decision='keep'}
        if($results[$step.id-9] -cne "$label $us $decision best_us=$best"){throw "Decision mismatch $label"}
    }
    if($best -lt 1720210) {
        if($src -cne [IO.File]::ReadAllText("$dir/best.cpp")){throw 'Winner mismatch'}
        if([IO.File]::ReadAllText($path) -cne $base){throw 'Concurrent change'}
        [IO.File]::WriteAllText($path,$src)
    }
    $days=[math]::Round($best/1e6*134829816/256/86400,3)
    $state="PASS best_us=$best extrapolated_pair_days=$days"
} finally {
    $state | Set-Content "$dir/adopt.txt"
    if($notice){$notice.Popup("QuantSaaS series3 adopt $state",5,'QuantSaaS',64) | Out-Null}
}
