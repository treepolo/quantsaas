param(
 [ValidateSet('help','estimate','run','list','inspect','result','summary','trace','pause','resume','notes','note','data','dataset','compare','replay','product','daily')]
 [string]$Action='help',
 [uint32]$Id,
 [string]$Json,
 [int]$Offset=0,
 [int]$Limit=25,
 [switch]$InputSpec,
 [uint32]$Other
)
$ErrorActionPreference='Stop'
if ($Action -eq 'help') {
 'estimate -Json {kind,input,parent?} | run -Id N | list [-Offset beforeId]'
 'inspect -Id N [-InputSpec] | result -Id N [-Offset N -Limit 1..200] | trace -Id N -Offset candidate'
 'pause/resume/notes -Id N | note -Id N -Json {author:AI,kind,body,evidence?,candidate?,symbol?,date?}'
 'data | dataset -Json {Runs,Symbols,Benchmark} | summary -Id N | compare -Id N -Other N'
 'replay/product -Id N -Offset candidate creates estimate only. run -Id estimateId to submit.'
 'daily [-Json {Source:twse|tpex|massive,Enabled:boolean}]'
 return
}
if ($Action -notin 'list','estimate','data','dataset','daily' -and !$Id) { throw 'Missing -Id' }
if ($Action -eq 'compare' -and !$Other) {throw 'Missing -Other'}
if ($Action -in 'replay','product') {
 $Json=@{Kind=$Action;Input=@{Run=$Id;Candidate=$Offset}}|ConvertTo-Json -Compress
 $Action='estimate'
}
$base='http://127.0.0.1:8080/api/v1/lab/universe'
$route="/runs/$Id"
$method='GET'
switch($Action) {
 'estimate' { $route='/estimate'; $method='POST' }
 'data' { $route='/sources' }
 'daily' { $route='/daily'; if($Json){ $method='POST' } }
 'dataset' { $route='/dataset'; $method='POST' }
 'summary' { $route+='/summary' }
 'compare' { $route+='/summary' }
 'list' { $route='/runs'; if($Offset){$route+="?before=$Offset"} }
 'run' { $route+='/start'; $method='POST' }
 'inspect' { if($InputSpec){ $route+='?input=1' } }
 'result' { $route+="/results?offset=$Offset&limit=$Limit" }
 'trace' { $route+="/results?offset=$Offset&limit=1&detail=1" }
 'notes' { $route+='/notes'; if($Offset){$route+="?before=$Offset"} }
 'note' { $route+='/notes'; $method='POST' }
 default { $route+="/$Action"; $method='POST' }
}
$params=@{ Uri=$base+$route; Method=$method; MaximumRedirection=0; UseBasicParsing=$true }
if($Action -in 'note','estimate','dataset' -or ($Action -eq 'daily' -and $Json)) {
 if(!$Json){throw 'Missing -Json'}
 $params.Body=[Text.Encoding]::UTF8.GetBytes($Json)
 $params.ContentType='application/json; charset=utf-8'
}
& "$PSScriptRoot\quant-login.ps1" 6>$null
if(!$env:QUANTSAAS_API_TOKEN){ throw 'Missing local authorization' }
$params.Headers=@{Authorization="Bearer $env:QUANTSAAS_API_TOKEN"}
(Invoke-WebRequest @params).Content
if($Action -eq 'compare') {
 $params.Uri="$base/runs/$Other/summary"
 (Invoke-WebRequest @params).Content
}
