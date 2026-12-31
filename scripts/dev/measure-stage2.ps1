# PowerShell 7, x64 Windows. No HTTP, database or formal research jobs.
[CmdletBinding()]
param(
    [ValidateSet('Pilot','Full','Verify')] [string]$Mode = 'Verify',
    [Parameter(DontShow)][switch]$Worker
)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Resolve-Path "$PSScriptRoot\..\..")
$dir = Join-Path $PWD '.cache\fast2'
$label = $Mode.ToLowerInvariant()
if (!(Test-Path -LiteralPath '.cache/stage2time/run1.gob' -PathType Leaf)) {
    throw 'Missing validated snapshot of training job #1. See docs/第二階段反查計時.md.'
}
if (!($PSVersionTable.PSVersion.Major -ge 7 -and $IsWindows -and [Environment]::Is64BitProcess)) {
    throw 'PowerShell 7 x64 on Windows is required.'
}
[void][IO.Directory]::CreateDirectory($dir)
if (!$Worker) {
    if ($Mode -ne 'Verify' -and (Test-Path -LiteralPath "$dir/$label")) {
        throw "Existing $label output. Refusing to overwrite it."
    }
    $stamp = Get-Date -Format 'yyyyMMdd_HHmmss_fff'
    $log = Join-Path $dir "$label-$stamp"
    $exe = (Get-Process -Id $PID).Path
    $task = Start-Process -FilePath $exe -WindowStyle Hidden -PassThru -ArgumentList @(
        '-NoProfile','-File','scripts/dev/measure-stage2.ps1','-Mode',$Mode,'-Worker'
    ) -RedirectStandardOutput "$log.out" -RedirectStandardError "$log.err"
    [pscustomobject]@{ PID = $task.Id; Summary = "$dir\$label-result.json"; Log = "$log.out" }
    return
}
$step = 'preflight'
$lock = $null
$clock = [Diagnostics.Stopwatch]::StartNew()
$report = [ordered]@{mode=$label; started=[DateTimeOffset]::Now.ToString("o"); status='FAILED'}
function Invoke-CapacityPart([string]$Name, [string]$Program, [string[]]$Parameters) {
    $script:step = $Name
    & $Program @Parameters
    if ($LASTEXITCODE -ne 0) { throw "$Name failed with exit code $LASTEXITCODE" }
}
function Remove-CapacityScratch {
    # Only the 239 transient difference files in this new run. Keep every result and log.
    $rootPath = (Get-Location).ProviderPath
    $base = [IO.Path]::GetFullPath((Join-Path $rootPath '.cache\fast2\full'))
    foreach ($folder in @('.cache','.cache\fast2','.cache\fast2\full')) {
        $parent = Get-Item -LiteralPath (Join-Path $rootPath $folder) -Force
        if (!$parent.PSIsContainer -or ($parent.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw 'Unexpected scratch directory.'
        }
    }
    $paths = foreach ($g in 2..240) {
        $path = Join-Path $base "correction$g.bin"
        $entry = Get-Item -LiteralPath $path -Force
        if ($entry.DirectoryName -ne $base -or $entry.PSIsContainer -or $entry.Length -ne 50457600L -or
            ($entry.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw 'Unexpected scratch file.'
        }
        $entry.FullName
    }
    if ($paths.Count -ne 239) { throw 'Scratch count mismatch.' }
    Remove-Item -LiteralPath $paths -ErrorAction Stop
}
function Test-CapacitySnapshot([string]$Name) {
    Push-Location cmd/contest-training
    try {
        Invoke-CapacityPart $Name "$dir/verify2.test.exe" @(('-test.run=^TestCapacity{0}$' -f $Name),'-test.timeout=120s','-test.v')
    } finally { Pop-Location }
}
try {
    $go = Join-Path $PWD '.tools\go1.26.3\go'
    $env:GOROOT = $go
    $env:PATH = "$go\bin;$env:PATH"
    $env:GOCACHE = "$PWD\.tools\gocache"
    $env:GOMODCACHE = "$PWD\.tools\gomodcache"
    $env:GOPATH = "$PWD\.tools\gopath"
    $env:GOTMPDIR = $dir
    $env:GOTELEMETRY = 'off'
    $env:CGO_ENABLED = '0'
    $env:GOMEMLIMIT = '320MiB'
    $env:GOMAXPROCS = '4'
    $env:GOFLAGS = '-p=2'
    $env:TEMP = $env:TMP = $env:TMPDIR = $dir
    $step = 'unique work directory'
    if ($Mode -ne 'Verify' -and (Test-Path -LiteralPath "$dir/$label")) {
        throw "Existing $label output. Refusing to overwrite it."
    }
    $lock = [IO.File]::Open("$dir/capacity.lock",'OpenOrCreate','ReadWrite','None')
    $reserve = if ($Mode -eq 'Full') {65GB} else {12GB}
    if ($Mode -ne 'Verify' -and (Get-Item -LiteralPath $dir).PSDrive.Free -lt $reserve) {
        throw 'Insufficient free disk space.'
    }
    if ($Mode -eq 'Verify' -and !(Test-Path -LiteralPath "$dir/full/moments.bin" -PathType Leaf)) {
        throw 'No complete moment file to verify.'
    }
    $step = 'build verification program'
    Invoke-CapacityPart $step "$go/bin/go.exe" @('test','-c','-tags','capacity','./cmd/contest-training','-o','.cache/fast2/verify2.test.exe')
    if ($Mode -ne 'Verify') {
        $env:TEMP = $env:TMP = $env:TMPDIR = '.cache/fast2'
        foreach ($name in @('prepare','sums','pairs')) {
            Invoke-CapacityPart "build $name" 'g++.exe' @(
                '-std=c++20','-march=native','-O3','-ffp-contract=off','-fno-math-errno','-save-temps=obj',
                '-Wl,--stack,8388608',"cmd/contest-training/capacity/$name.cpp",'-o',".cache/fast2/$name.exe",'-lpsapi'
            )
        }
        $env:TEMP = $env:TMP = $env:TMPDIR = $dir
        $run = [Diagnostics.Stopwatch]::StartNew()
        $data = [ordered]@{
            Tape = @('tape.bin',76587244)
            Columns = @('columns.bin',4866760)
            Log = @('logret.bin',17756832)
            gram = @('gram.bin',5348827968L)
            features = @('allcols.bin',22632336)
        }
        $report.reused = @()
        foreach ($name in $data.Keys) {
            $step = "prepare $name"
            $file = Join-Path $dir ($data[$name][0])
            if (Test-Path -LiteralPath $file) {
                $report.reused += $name
            } elseif ($name -in 'gram','features') {
                Invoke-CapacityPart $step "$dir/prepare.exe" @($name)
            } else {
                Test-CapacitySnapshot $name
            }
            if ((Get-Item -LiteralPath $file).Length -ne $data[$name][1]) { throw "Invalid $file" }
        }
        $report.preparationSeconds = $run.Elapsed.TotalSeconds
        $step = "compute $label"
        [void](New-Item -ItemType Directory -Path "$dir/$label" -ErrorAction Stop)
        $env:TEMP = $env:TMP = $env:TMPDIR = '.cache/fast2'
        $tasks = @()
        try {
            foreach ($name in @('sums','pairs')) {
                $tasks += Start-Process -FilePath "$dir/$name.exe" -ArgumentList $label -PassThru -WindowStyle Hidden -RedirectStandardOutput "$dir/$label/$name.out" -RedirectStandardError "$dir/$label/$name.err"
            }
        } finally {
            foreach ($task in $tasks) { $task.WaitForExit() }
            $env:TEMP = $env:TMP = $env:TMPDIR = $dir
        }
        $report.computeAndWriteSeconds = $run.Elapsed.TotalSeconds - $report.preparationSeconds
        foreach ($task in $tasks) {
            if ($task.ExitCode -ne 0) { throw "Computation failed. See $dir/$label/*.err" }
        }
        foreach ($name in @('sums','pairs')) {
            $report[$name] = Get-Content -LiteralPath "$dir/$label/$name.out" -Tail 2
        }
    }
    if ($Mode -eq 'Pilot') {
        Test-CapacitySnapshot 'Pilot'
    } else {
        if ($Mode -eq 'Full') { Test-CapacitySnapshot 'Read' }
        Test-CapacitySnapshot 'Coverage'
    }
    if ($Mode -eq 'Full') {
        $step = 'release verified scratch'
        Remove-CapacityScratch
    }
    $report.status = 'PASS'
} catch {
    $report.error = $_.Exception.Message
    [Console]::Error.WriteLine($report.error)
} finally {
    $report.step = $step
    $report.allSeconds = $clock.Elapsed.TotalSeconds
    $report | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath "$dir/$label-result.json" -Encoding utf8
    if ($lock) { $lock.Dispose() }
    (New-Object -ComObject WScript.Shell).Popup("QuantSaaS $label $($report.status) ($step)",5,'QuantSaaS',64) | Out-Null
}
if ($report.status -ne 'PASS') { exit 1 }
