param(
 [ValidateSet('help','structure','reverse','legacy','capabilities','batch','estimate','run','list','inspect','result','summary','trace','pause','resume','notes','note','data','refill','dataset','compare','replay','product','daily')]
 [string]$Action='help',
 [uint32]$Id,
 [string]$Json,
 [int]$Offset=0,
 [int]$Limit=25,
 [switch]$InputSpec,
 [uint32]$Other, [int]$From=0, [string]$Symbol, [string]$Date, [string]$View, [switch]$Members,
 [int]$Axis=0,[int]$Column=495,[int]$Role=0,[int]$Way=0,[int]$Family=-1,[int]$Period=20,[int]$Days=0,[int]$Level=0,[switch]$Detail
)
$ErrorActionPreference='Stop'
if ($Action -eq 'help') {
 'structure -Id N [-Offset step] [-View report|sources|rule|nearby|scale|pairs] [-Axis 0 -From 0 -Limit 25 -Detail]'
 'reverse -Id N -View column|trace|match|scale|stalls|family [-Column 495 -Role 0 -Way 0 -Symbol 2330 -Date yyyy-mm-dd -Period 20 -Family 9 -Detail]'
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
 'structure' {
  if(!$View){$View='report'}
  if($View -notin 'report','rule','sources','nearby','pairs','scale'){throw 'Unknown structure view'}
  $route+="/structure?view=$View&step=$Offset&axis=$Axis&offset=$From&limit=$Limit"
 }
 'reverse' {
  if(!$View){$View='column'}
  $p=[ordered]@{view=$View}
  switch($View) {
   'family' {$p.family=if($Family -ge 0){$Family}else{9}}
   'scale' {$p.n=$Period}
   'stalls' {if($Days){$p.days=$Days};if($Level){$p.level=$Level}}
   'match' {$p.way=$Way; if($Family -ge 0){$p.family=$Family}}
   'column' {$p.column=$Column;$p.role=$Role;$p.way=$Way}
   'trace' {$p.column=$Column;$p.role=$Role;$p.way=$Way}
   default {throw 'Unknown reverse view'}
  }
  if($View -in 'trace','match'){
   $p.symbol=$Symbol;$p.from=$From;$p.limit=$Limit
   if($Date){$p.date=$Date}
  }
  $route+='/reverse?'+(($p.GetEnumerator() | ForEach-Object { $_.Key+'='+[Uri]::EscapeDataString([string]$_.Value) }) -join '&')
 }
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
$result=(Invoke-WebRequest @params).Content
if($Action -eq 'structure' -and !$Detail -and $View -ne 'rule'){
 $a=$result|ConvertFrom-Json
 if($View -eq 'report' -and $Offset){
  $brief=[ordered]@{step=$Offset;result=$a.head;hypothesis=$a.rule.Idea;notes=@($a.notes | ForEach-Object { $_.Observation });axes=@($a.axes | Select-Object name,count)}
 }else{
  $compact=switch($View){
   'nearby' { $a.rows | ForEach-Object { [ordered]@{setting=$_.Setting;count=$_.Total.Trades.Closed;sum=$_.Total.Trades.Return;group=$_.Catch.EqualGroups} } }
   'pairs' { $a.rows | Select-Object B,Both,AOnly,BOnly,Common,AtOdds }
   'scale' { $a.rows | Select-Object Value,Entries,Closed,PnL,Matched,Up,Down,Group }
   'sources' { $a.rows | Select-Object Round,Label,Parent }
   default { $a.rows | Select-Object Section,Title,Observation }
  }
  $brief=[ordered]@{offset=$a.offset;total=$a.total;rows=@($compact)}
 }
 ConvertTo-Json -Depth 10 -Compress -InputObject $brief
 return
}
if($Action -eq 'reverse' -and !$Detail){
 $data=$result|ConvertFrom-Json
 $brief=switch($View){
  'column' {[ordered]@{feature=$data.Feature;trigger=$data.Probe.Total;known=$data.Probe.Known;hit=$data.Probe.Hit[$Role];expected=$data.Probe.Expected[$Role];tickers=$data.Probe.Stocks[$Role];early=$data.Probe.Early[$Role];same=$data.Probe.Same[$Role];late=$data.Probe.Late[$Role];fate=$data.Probe.Fate;examples=@($data.Cases|Select-Object Symbol,Signal,At,FillDistance);counter=$data.Counter.Signal}}
  'trace' {[ordered]@{stock=$data.Symbol;anchor=$data.Anchor;total=$data.Total;near=@($data.Positions|Where-Object { $_.Offset -in -1,0,1 });events=@($data.Events|Select-Object Signal,At,NextRole)}}
  'match' {[ordered]@{stock=$data.Symbol;date=$data.Date;total=$data.Total;columns=@($data.Rows|ForEach-Object {$_.Column})}}
  'family' {[ordered]@{name=$data.Profile.Name;directions=@($data.Statistics.Directions|Select-Object Columns,Empty,Signals,Eligible,Hits,Expected)}}
  'scale' {for($j=0;$j -lt $data.shapes.Count;$j++){$v=$data.scale.Rows[$j];[ordered]@{name=$data.shapes[$j];N=$v.N;future=$v.Future;randomUp=$v.RandomUp;randomDown=$v.RandomDown}}}
  'stalls' {$data|Select-Object Days,Level,Breakout,Stall,Unknown}
 }
 ConvertTo-Json -Depth 9 -Compress -InputObject $brief
 return
}
$result
if($Action -eq 'compare') {
 $params.Uri="$base/runs/$Other/summary"
 (Invoke-WebRequest @params).Content
}
