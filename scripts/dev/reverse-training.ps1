# Run from the project, PowerShell 7 x64 on Windows. No browser or direct database access.
[CmdletBinding()]
param(
    [ValidateSet('Verify','Register','Full')][string]$Mode='Verify',
    [Parameter(DontShow)][ValidateSet('Start','Watch','Work')][string]$Phase='Start',
    [Parameter(DontShow)][ValidatePattern('^\d{8}_\d{6}_\d{3}$')][string]$Stamp
)
$ErrorActionPreference='Stop'
if ($PSVersionTable.PSVersion.Major -lt 7 -or !$IsWindows -or ![Environment]::Is64BitProcess) {
    throw 'PowerShell 7 x64 on Windows required'
}
Set-Location -LiteralPath (Resolve-Path "$PSScriptRoot\..\..")
$root=(Get-Location).ProviderPath
$scratch=Join-Path $root '.cache\reverse'
$archive=Join-Path $root 'data\contest-training\1\reverse-v1'
$work=(Get-Process -Id $PID).Path
if($Phase -eq 'Start'){
    [void][IO.Directory]::CreateDirectory($scratch)
    $Stamp=Get-Date -Format 'yyyyMMdd_HHmmss_fff'
    $watch=Start-Process -FilePath $work -WorkingDirectory $root -WindowStyle Hidden -PassThru -ArgumentList @(
        '-NoProfile','-File','scripts/dev/reverse-training.ps1','-Phase','Watch','-Stamp',$Stamp,'-Mode',$Mode
    )
    [pscustomobject]@{PID=$watch.Id;Mode=$Mode;Summary="$scratch\$Stamp.json"}
    return
}
if(!$Stamp){throw 'Missing run ID'}
$base=Join-Path $scratch $Stamp
if($Phase -eq 'Watch'){
    $state='INTERRUPTED'
    try{
        $child=Start-Process -FilePath $work -WorkingDirectory $root -WindowStyle Hidden -PassThru -ArgumentList @(
            '-NoProfile','-File','scripts/dev/reverse-training.ps1','-Phase','Work','-Stamp',$Stamp,'-Mode',$Mode
        ) -RedirectStandardOutput "$base.out" -RedirectStandardError "$base.err"
        $child.WaitForExit()
        if(Test-Path -LiteralPath "$base.json"){
            $state=(Get-Content -Raw -LiteralPath "$base.json" | ConvertFrom-Json).status
            if($child.ExitCode -ne 0){$state='FAILED'}
        }
    } finally {
        if($state -eq 'INTERRUPTED'){
            @{status=$state;mode=$Mode}|ConvertTo-Json|Set-Content -LiteralPath "$base.json"
        }
        (New-Object -ComObject WScript.Shell).Popup("QuantSaaS training $Mode $state  $Stamp",6,'QuantSaaS',64)|Out-Null
    }
    return
}
$step='lock'
$started=[Diagnostics.Stopwatch]::StartNew()
$summary=[ordered]@{mode=$Mode;status='FAILED'}
function Invoke-TrainingAPI([string]$Path,[string]$Body){
    $params=@{Uri="http://127.0.0.1:8080/api/v1/lab/universe$Path";Headers=@{Authorization="Bearer $env:QUANTSAAS_API_TOKEN"};MaximumRedirection=0;TimeoutSec=90}
    if($Body){$params.Method='POST';$params.ContentType='application/json';$params.Body=$Body}
    Invoke-RestMethod @params
}
function Invoke-TrainingTool([string]$Name,[string]$Action){
    $script:step="$Name $Action"
    & "$scratch\$Name.exe" $Action
    if($LASTEXITCODE){throw "Tool failed $Name $Action"}
}
function Connect-TrainingSource {
    & "$PSScriptRoot\quant-login.ps1" 6>$null | Out-Null
    if(!$env:QUANTSAAS_API_TOKEN){throw 'No local API authorization'}
    $c=Invoke-TrainingAPI '/capabilities'
    if($c.tasks -notcontains 'reverse' -or $c.accounting -notcontains 'holdout_from_2021'){throw 'Training service or lock unavailable'}
    $r=(Invoke-TrainingAPI '/runs/1').run
    if($r.Kind -ne 'segments' -or $r.Status -ne 'completed' -or $r.Done -ne 1707 -or $r.Digest -cne 'e84e0e615ee20192daefa21577568de15d6982940755dca335128bcf308a48ff'){
        throw 'Source mismatch'
    }
}
try{
    $lock=[IO.File]::Open("$scratch\training.lock",'OpenOrCreate','ReadWrite','None')
    $step='source'
    Connect-TrainingSource
    $manifest=Join-Path $archive 'manifest.json'
    if($Mode -eq 'Full' -and !(Test-Path -LiteralPath $manifest)){
        $step='preflight'
        foreach($f in 'tape.bin','columns.bin','logret.bin','allcols.bin','full/moments.bin','full/edges55.bin'){
            if(!(Test-Path -LiteralPath ".cache/fast2/$f" -PathType Leaf)){throw 'Missing verified grid, see docs'}
        }
        if((Get-PSDrive -Name $root.Substring(0,1)).Free -lt 10GB){throw 'Disk reserve'}
        if(Test-Path -LiteralPath $archive){
            if(Get-ChildItem -LiteralPath $archive -Filter '*.partial'){throw 'Interrupted file needs review'}
        }
        $env:GOROOT="$root\.tools\go1.26.3\go"
        $env:PATH="$env:GOROOT\bin;$env:PATH"
        $env:GOCACHE="$root\.tools\gocache"
        $env:GOMODCACHE="$root\.tools\gomodcache"
        $env:GOPATH="$root\.tools\gopath"
        $env:GOTMPDIR=$scratch
        $env:GOTELEMETRY='off'
        $env:GOMEMLIMIT='320MiB'
        $env:GOMAXPROCS='4'
        $env:GOFLAGS='-p=2'
        $env:CGO_ENABLED='0'
        $env:TEMP=$env:TMP=$scratch
        $step='build'
        go build -o "$scratch\study.exe" ./cmd/contest-reverse
        if($LASTEXITCODE){throw 'Go build'}
        $env:TEMP=$env:TMP=$env:TMPDIR='.cache/reverse'
        foreach($name in 'singles','pairs'){
            & 'C:\msys64\ucrt64\bin\g++.exe' '-std=c++20' '-march=native' '-O3' '-ffp-contract=off' '-fno-math-errno' '-save-temps=obj' '-Wl,--stack,8388608' "cmd/contest-reverse/native/$name.cpp" -o ".cache/reverse/grid-$name.exe" -lpsapi
            if($LASTEXITCODE){throw "Native build $name"}
        }
        if(!(Test-Path -LiteralPath "$archive\index.json")){
            Invoke-TrainingTool study pilot
            Invoke-TrainingTool study prepare
        }
        if(!(Test-Path -LiteralPath "$archive\profiles.json")){
            Invoke-TrainingTool study shapes-pilot
            Invoke-TrainingTool study shapes
        }
        if(!(Test-Path -LiteralPath "$archive\singles.bin")){
            Invoke-TrainingTool grid-singles pilot
            Invoke-TrainingTool grid-singles full
        }
        if(!(Test-Path -LiteralPath "$archive\relations.json")){
            Connect-TrainingSource
            Invoke-TrainingTool study relations-pilot
            Invoke-TrainingTool study relations
        }
        Invoke-TrainingTool study audit-windows
        if(!(Test-Path -LiteralPath "$archive\counts.json")){
            Invoke-TrainingTool study counts-pilot
            Invoke-TrainingTool study check-single
            Invoke-TrainingTool grid-pairs pilot
            Invoke-TrainingTool grid-pairs full
            Invoke-TrainingTool study check-pairs
            Invoke-TrainingTool study counts
        }
        Connect-TrainingSource
        Invoke-TrainingTool study seal
    }
    $step='manifest'
    $hash=(Get-FileHash -LiteralPath $manifest -Algorithm SHA256).Hash.ToLowerInvariant()
    $summary.archive=$hash
    $step='record'
    if($Mode -eq 'Verify'){
        $run=$null
        $url='/runs?kind=reverse'
        do {
            $batch=Invoke-TrainingAPI $url
            foreach($item in $batch){
                $record=Invoke-TrainingAPI "/runs/$($item.ID)?input=1"
                if($record.input.Archive -ceq $hash -and $record.input.Run -eq 1){$run=$record.run;break}
            }
            if($run -or $batch.Count -lt 50){break}
            $url="/runs?kind=reverse&before=$($batch[-1].ID)"
        }while($true)
        if(!$run){throw 'No matching recorded job'}
    }else{
        $body=@{Kind='reverse';Input=@{Run=1;Archive=$hash}} | ConvertTo-Json -Compress
        $run=Invoke-TrainingAPI '/estimate' $body
        if($run.Total -ne 39 -or $run.Space -ne 6860740 -or $run.Symbols -ne 1707 -or $run.Role -ne 'train'){throw 'Invalid estimate'}
        if($run.Status -eq 'estimated'){$run=Invoke-TrainingAPI "/runs/$($run.ID)/start" '{}'}
    }
    $summary.run=$run.ID
    $summary.link="http://127.0.0.1:8080/universe?tab=records&run=$($run.ID)"
    $summary.job=$run.Status
    if($run.Status -eq 'completed'){
        $step='coverage'
        $data=Invoke-TrainingAPI "/runs/$($run.ID)/summary"
        $r=$data.reverse
        if($data.states.valid -ne 39 -or $r.Archive -cne $hash -or $r.SourceRun -ne 1 -or $r.Columns -ne 13658139 -or $r.From -ne '2013-01-02' -or $r.To -ne '2017-12-29'){throw 'Invalid coverage'}
        $summary.columns=$r.Columns
        $summary.status='VERIFIED'
    }elseif($run.Status -in 'running','queued'){
        $summary.status='SUBMITTED'
    }else{throw 'Job requires review'}
} catch {
    $summary.error=$_.Exception.GetType().Name
    $summary.line=$_.InvocationInfo.ScriptLineNumber
} finally {
    if($lock){$lock.Dispose()}
    $summary.step=$step
    $summary.seconds=[math]::Round($started.Elapsed.TotalSeconds,2)
    $summary|ConvertTo-Json|Set-Content -LiteralPath "$base.json" -Encoding utf8
}
if($summary.status -eq 'FAILED'){exit 1}
