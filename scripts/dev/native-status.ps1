$ErrorActionPreference = "Continue"
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$proc = Get-Process -Name "quantsaas" -ErrorAction SilentlyContinue
if ($proc) {
    $memMB = [Math]::Round(($proc | Measure-Object WorkingSet64 -Sum).Sum / 1MB, 1)
    Write-Host "[QuantSaaS] 原生服務運行中 (PID: $(($proc.Id) -join ', '), 記憶體: $memMB MB)" -ForegroundColor Green
} else {
    Write-Host "[QuantSaaS] 原生服務目前未啟動。" -ForegroundColor Yellow
}

try {
    $resp = Invoke-WebRequest -Uri "http://localhost:8080/" -UseBasicParsing -TimeoutSec 3
    Write-Host "[QuantSaaS] 本機網頁 http://localhost:8080 回應正常 (HTTP $($resp.StatusCode))" -ForegroundColor Cyan
} catch {
    Write-Host "[QuantSaaS] http://localhost:8080 目前無法連線。" -ForegroundColor DarkYellow
}
