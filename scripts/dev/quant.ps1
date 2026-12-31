param(
 [ValidateSet('help','legacy','capabilities','batch','estimate','run','list','inspect','result','summary','trace','pause','resume','notes','note','data','refill','dataset','compare','replay','product','daily')]
 [string]$Action='help',
 [uint32]$Id,
 [string]$Json,
 [int]$Offset=0,
 [int]$Limit=25,
 [switch]$InputSpec,
 [uint32]$Other, [int]$From=0, [string]$Symbol, [string]$Date, [string]$View, [switch]$Members
)
$ErrorActionPreference='Stop'
if ($Action -eq 'help') {
 'legacy -Id StudioProductId'
 'capabilities | batch -Json [estimateId,...] | trace -Id N -Offset candidate [-Symbol X -Date YYYY-MM-DD -From 0 -Limit 25]'
 'estimate -Json {kind,input,parent?} | run -Id N | list [-Offset beforeId]'
 'segments: summary -Id N [-Members] | trace -Id N -Offset step -View rallies/pauses/highs/path/positions/flags/actions [-Date YYYY-MM-DD]'
 'inspect -Id N [-InputSpec] | result -Id N [-Offset N -Limit 1..200] | trace -Id N -Offset candidate'
 'pause/resume/notes -Id N | note -Id N -Json {author:AI,kind,body,evidence?,candidate?,symbol?,date?}'
 'refill -Json {Source:TWT49U,Symbol:1519,Date:2024-07-25}'
 'data | dataset -Json {Runs,Symbols,Benchmark} | summary -Id N | compare -Id N -Other N'
 'replay/product -Id N -Offset candidate creates estimate only. run -Id estimateId to submit.'
 'daily [-Json {Source:twse|tpex|massive,Enabled:boolean}]'
 return
}
if ($Action -notin 'capabilities','batch','list','estimate','data','refill','dataset','daily' -and !$Id) { throw 'Missing -Id' }
if ($Action -eq 'compare' -and !$Other) {throw 'Missing -Other'}
if ($Action -in 'replay','product') {
 $Json=@{Kind=$Action;Input=@{Run=$Id;Candidate=$Offset}}|ConvertTo-Json -Compress
 $Action='estimate'
}
$base='http://127.0.0.1:8080/api/v1/lab/universe'
$route="/runs/$Id"
$method='GET'
switch($Action) {
 'legacy' { $route="/legacy/$Id" }
 'batch' { $method='POST' }
 'capabilities' { $route='/capabilities' }
 'estimate' { $route='/estimate'; $method='POST' }
 'data' { $route='/sources' }
 'daily' { $route='/daily'; if($Json){ $method='POST' } }
 'refill' { $route='/refill'; $method='POST' }
 'dataset' { $route='/dataset'; $method='POST' }
 'summary' { $route+='/summary'; if($Members){$route+='?members=1'} }
 'compare' { $route+='/summary' }
 'list' { $route='/runs'; if($Offset){$route+="?before=$Offset"} }
 'run' { $route+='/start'; $method='POST' }
 'inspect' { if($InputSpec){ $route+='?input=1' } }
 'result' { $route+="/results?offset=$Offset&limit=$Limit" }
 'trace' { $route+="/trace/${Offset}?from=$From&limit=$Limit&symbol=$([Uri]::EscapeDataString([string]$Symbol))&date=$([Uri]::EscapeDataString([string]$Date))"; if($View){$route+="&view=$([Uri]::EscapeDataString([string]$View))"} }
 'notes' { $route+='/notes'; if($Offset){$route+="?before=$Offset"} }
 'note' { $route+='/notes'; $method='POST' }
 default { $route+="/$Action"; $method='POST' }
}
$params=@{ Uri=$base+$route; Method=$method; MaximumRedirection=0; UseBasicParsing=$true }
if($Action -in 'note','estimate','refill','dataset' -or ($Action -eq 'daily' -and $Json)) {
 if(!$Json){throw 'Missing -Json'}
 $params.Body=[Text.Encoding]::UTF8.GetBytes($Json)
 $params.ContentType='application/json; charset=utf-8'
}
& "$PSScriptRoot\quant-login.ps1" 6>$null
if(!$env:QUANTSAAS_API_TOKEN){ throw 'Missing local authorization' }
$params.Headers=@{Authorization="Bearer $env:QUANTSAAS_API_TOKEN"}
if($Action -eq 'batch') {
 $ids=@($Json | ConvertFrom-Json)
 if(!$ids.Count){throw 'Missing IDs'}
 foreach($n in $ids){if("$n" -notmatch '^[1-9][0-9]*$'){throw 'Invalid estimate ID'}}
 foreach($n in $ids){
  $params.Uri="$base/runs/$n/start"
  (Invoke-WebRequest @params).Content
 }
 return
}
(Invoke-WebRequest @params).Content
if($Action -eq 'compare') {
 $params.Uri="$base/runs/$Other/summary"
 (Invoke-WebRequest @params).Content
}
