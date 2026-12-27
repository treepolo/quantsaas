# Local contract test. No login, HTTP request, notification window or real job.
$ErrorActionPreference='Stop'
$source=Get-Content -Raw -LiteralPath "$PSScriptRoot/quant.ps1"
$login='& "$PSScriptRoot\quant-login.ps1" 6>$null'
if(!$source.Contains($login)){throw 'Check login stub'}
$client=[scriptblock]::Create($source.Replace($login,'').Replace('$env:QUANTSAAS_API_TOKEN','$testAuthorization'))
$testAuthorization=$true
function Invoke-WebRequest {
 param($Uri,$Method,$MaximumRedirection,$UseBasicParsing,$Headers,$Body,$ContentType)
 $route=([uri]$Uri).PathAndQuery
 if($MaximumRedirection -ne 0 -or !$route.StartsWith('/api/v1/lab/universe/')){throw 'unexpected request'}
 @{Content="$Method $($route.Substring('/api/v1/lab/universe'.Length))"}
}
$batch=& $client batch -Json '[42,15]'
if(($batch -join ',') -ne 'POST /runs/42/start,POST /runs/15/start'){throw 'batch'}
$compare=& $client compare -Id 42 -Other 15
if(($compare -join ',') -ne 'GET /runs/42/summary,GET /runs/15/summary'){throw 'compare'}
if((& $client trace -Id 15 -Offset 0 -Symbol TW/2330 -Date 2024-01-04) -ne 'GET /runs/15/trace/0?from=0&limit=25&symbol=TW%2F2330&date=2024-01-04'){throw 'trace'}
if((& $client replay -Id 15 -Offset 0) -ne 'POST /estimate'){throw 'replay'}
'PASS batch, compare, trace, replay'
