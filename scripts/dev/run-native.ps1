param(
    [switch]$Rebuild,
    [switch]$Restart,
    [switch]$NoBrowser,
    [string]$ConfigPath = "config.native.yaml"
)

$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$repoRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
Set-Location $repoRoot

# 若為重啟或重建，先停止舊的原生 quantsaas 進程（不觸碰 Docker）
if ($Restart -or $Rebuild) {
    $existing = Get-Process -Name "quantsaas" -ErrorAction SilentlyContinue
    if ($existing) {
        Write-Host "[QuantSaaS] 正在停止舊的原生服務..." -ForegroundColor Yellow
        $existing | Stop-Process -Force
        Start-Sleep -Milliseconds 600
    }
}

# 自動搜尋專案內 .tools 或常見安裝路徑中的 Go / Node
$candidateBins = New-Object System.Collections.Generic.List[string]
$candidateBins.Add((Join-Path $repoRoot ".tools\go\bin"))
$toolsDir = Join-Path $repoRoot ".tools"
if (Test-Path $toolsDir) {
    Get-ChildItem -Path $toolsDir -Directory -Filter "go*" -ErrorAction SilentlyContinue |
        Sort-Object Name -Descending |
        ForEach-Object {
            $candidateBins.Add((Join-Path $_.FullName "go\bin"))
            $candidateBins.Add((Join-Path $_.FullName "bin"))
        }
}
$candidateBins.Add((Join-Path $repoRoot ".tools\node"))
$candidateBins.Add("C:\Program Files\Go\bin")
$candidateBins.Add("C:\Program Files\nodejs")

foreach ($dir in $candidateBins) {
    if (Test-Path $dir) {
        if ($env:PATH -notlike "*$dir*") {
            $env:PATH = "$dir;$env:PATH"
        }
    }
}

$localGoCache = Join-Path $repoRoot ".tools\gocache"
if (-not $env:GOCACHE -and (Test-Path $localGoCache)) {
    $env:GOCACHE = $localGoCache
}
$localGoModCache = Join-Path $repoRoot ".tools\gomodcache"
if (-not $env:GOMODCACHE -and (Test-Path $localGoModCache)) {
    $env:GOMODCACHE = $localGoModCache
}

# 自動沿用根目錄 .env 中的 FRED_API_KEY（若存在）
$dotEnv = Join-Path $repoRoot ".env"
if (Test-Path $dotEnv) {
    Get-Content $dotEnv | ForEach-Object {
        $line = $_.Trim()
        if ($line -and -not $line.StartsWith("#") -and $line.Contains("=")) {
            $parts = $line.Split("=", 2)
            $k = $parts[0].Trim()
            $v = $parts[1].Trim().Trim('"').Trim("'")
            if ($k -eq "FRED_API_KEY" -and -not $env:FRED_API_KEY -and $v) {
                $env:FRED_API_KEY = $v
            }
        }
    }
}

$binDir = Join-Path $repoRoot "bin"
$exePath = Join-Path $binDir "quantsaas.exe"
$distIndex = Join-Path $repoRoot "web-frontend\dist\index.html"
$dataDir = Join-Path $repoRoot "data"
$secretFile = Join-Path $dataDir ".jwt_secret"

New-Item -ItemType Directory -Force -Path $binDir | Out-Null
New-Item -ItemType Directory -Force -Path $dataDir | Out-Null

if (-not $env:JWT_SECRET) {
    if (Test-Path $secretFile) {
        $env:JWT_SECRET = (Get-Content -Raw $secretFile).Trim()
    } else {
        $bytes = New-Object byte[] 32
        $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
        try {
            $rng.GetBytes($bytes)
        } finally {
            $rng.Dispose()
        }
        $generated = [System.Convert]::ToBase64String($bytes)
        Set-Content -Path $secretFile -Value $generated -NoNewline
        $env:JWT_SECRET = $generated
    }
}

$needFrontend = $Rebuild -or (-not (Test-Path $distIndex))
if ($needFrontend) {
    if (-not (Get-Command npm -ErrorAction SilentlyContinue)) {
        throw "找不到 npm（Node.js），請先安裝 Node.js LTS（或執行 winget install OpenJS.NodeJS.LTS）後重試。"
    }
    Write-Host "[QuantSaaS] 建置前端畫面..." -ForegroundColor Cyan
    Push-Location (Join-Path $repoRoot "web-frontend")
    try {
        if (-not (Test-Path "node_modules")) {
            npm ci
        }
        npm run build
        if ($LASTEXITCODE -ne 0) { throw "前端建置失敗" }
    } finally {
        Pop-Location
    }
}

$needBackend = $Rebuild -or (-not (Test-Path $exePath))
if ($needBackend) {
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "找不到 go 編譯器，請先安裝 Go 1.25+（可執行 winget install GoLang.Go 或至 https://go.dev/dl/ 下載），安裝後即可永久免 Docker 啟動。"
    }
    Write-Host "[QuantSaaS] 建置原生執行檔 (免 Docker / 純 Go SQLite)..." -ForegroundColor Cyan
    $env:CGO_ENABLED = "0"
    go build -trimpath -ldflags="-s -w" -o $exePath ./cmd/saas
    if ($LASTEXITCODE -ne 0) { throw "後端原生建置失敗" }
}

Write-Host ""
Write-Host "[QuantSaaS] 正在以原生單檔模式啟動（免 Docker；關閉此視窗即完全退出並釋放記憶體）..." -ForegroundColor Green
if (-not $NoBrowser) {
    Start-Job -ScriptBlock {
        Start-Sleep -Seconds 2
        Start-Process "http://localhost:8080"
    } | Out-Null
}

& $exePath -config $ConfigPath
