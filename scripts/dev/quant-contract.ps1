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
if((& $client trace -Id 1 -View positions -Date 2016-04-07) -ne 'GET /runs/1/trace/0?from=0&limit=25&symbol=&date=2016-04-07&view=positions'){throw 'positions'}
if((& $client summary -Id 1 -Members) -ne 'GET /runs/1/summary?members=1'){throw 'members'}
if((& $client reverse -Id 2 -View column -Column 0 -Way 1 -Role 2 -Detail) -ne 'GET /runs/2/reverse?view=column&column=0&role=2&way=1'){throw 'reverse column'}
if((& $client reverse -Id 2 -View match -Way 0 -Family 35 -From 3000 -Limit 10 -Symbol 2330 -Date 2014-06-03 -Detail) -ne 'GET /runs/2/reverse?view=match&way=0&family=35&symbol=2330&from=3000&limit=10&date=2014-06-03'){throw 'reverse paging'}
if((& $client reverse -Id 2 -View scale -Period 240 -Detail) -ne 'GET /runs/2/reverse?view=scale&n=240'){throw 'reverse scale'}
if((& $client reverse -Id 2 -View stalls -Days 20 -Level 5 -Detail) -ne 'GET /runs/2/reverse?view=stalls&days=20&level=5'){throw 'reverse stalls'}
if((& $client structure -Id 3 -View scale -Offset 2 -Axis 1 -From 200 -Limit 39 -Detail) -ne 'GET /runs/3/structure?view=scale&step=2&axis=1&offset=200&limit=39'){throw 'structure scale'}
if((& $client structure -Id 3 -View rule -Offset 1) -ne 'GET /runs/3/structure?view=rule&step=1&axis=0&offset=0&limit=25'){throw 'structure definition'}
'PASS batch, compare, trace, replay, positions, members, reverse, structure'
