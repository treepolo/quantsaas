// Run with jsdom 26 on NODE_PATH. No browser, network or production credentials.
const {JSDOM}=require("jsdom"),assert=require("node:assert/strict");
const dom=new JSDOM('<main></main>',{url:'http://localhost/universe',pretendToBeVisual:true});
const {window}=dom;
for(const k of ["window","document","location","localStorage","HTMLElement","Element","SVGElement","Node","requestAnimationFrame","cancelAnimationFrame"])global[k]=window[k];
global.IS_REACT_ACT_ENVIRONMENT=true;
global.ResizeObserver=class{observe(){}disconnect(){}};
window.HTMLElement.prototype.getBoundingClientRect=()=>({width:800,height:255,x:0,y:0,left:0,top:0,bottom:255,right:800});
const React=require("react"),{act,createElement:h}=React;
const root=require("react-dom/client").createRoot(document.querySelector("main"));
const source=require("esbuild").buildSync({stdin:{contents:["model","Editor","Analysis","Universe","Segments"].map(n=>'export * from "./src/features/universe/'+n+'"').join("\n"),resolveDir:__dirname},loader:{".css":"empty"},platform:"node",format:"cjs",bundle:true,packages:"external",jsx:"automatic",write:false}).outputFiles[0].text;
const lib={};new Function("module","require",source)(lib,require);
const m=lib.exports;
let s=m.initial();
function mount(){root.render(h(m.Editor,{events:false,spec:s,set:x=>{s=x;mount()}}))}
function click(label){const b=[...document.querySelectorAll("button")].find(x=>x.textContent===label);assert.ok(b,label);act(()=>b.click())}
act(mount);
const count=s.Trial.Plan.Nodes.length;
click("連線畫布");click("＋ 指標");
assert.equal(s.Trial.Plan.Nodes.length,count+1);
const id=s.Trial.Plan.Nodes.at(-1).ID;
function field(){return [...document.querySelectorAll("label")].find(x=>x.firstChild.textContent===id).querySelector("select")}
function change(v){act(()=>{const f=field();f.value=v;f.dispatchEvent(new window.Event("change",{bubbles:true}))})}
change("high");click("結構樹");assert.equal(field().value,"high");
change("low");click("連線畫布");assert.equal(field().value,"low");
const rows=[1,2].map(i=>({Day:"2024-01-0"+i,Equity:100+i,Cash:90,Drawdown:0,Benchmark:100,Held:{XYZ:1},Marks:{XYZ:10+i},Goal:{XYZ:.1},Eligible:["XYZ"],Signals:{close:{XYZ:10+i}},Orders:[{Symbol:"XYZ",Price:10,Change:1,Fee:0,Remaining:0}]}));
let chosen;
const detail=k=>act(()=>root.render(h(m.Analysis,{key:k,rows,href:m.link(8,0),compare:(...x)=>chosen=x})));
detail(0);
for(const tab of ["持股演變","報酬歸因","強勢股捕捉","交易追蹤","資產走勢"]){click(tab);if(tab!=="資產走勢")assert.ok(document.querySelector("tbody").textContent.includes("XYZ"),tab)}
window.history.replaceState(null,"",m.link(8,0)+"#date=2024-01-02&symbol=XYZ&view=交易追蹤");
detail(1);
click("帶入比較");assert.deepEqual(chosen,["2024-01-02","XYZ"]);
click("查指標");assert.match(document.body.textContent,/close 12/);
console.log("PASS editor and ledger");
const {QueryClient,QueryClientProvider}=require("@tanstack/react-query");
const {MemoryRouter}=require("react-router-dom");
const client=new QueryClient({defaultOptions:{queries:{gcTime:Infinity,staleTime:Infinity}}});
const before=JSON.stringify(s);
let calls=0;
global.fetch=async (path,opt)=>{
 assert.equal(opt.method??"GET","GET");
 calls++;
 const run={ID:7,Kind:"portfolio",Status:"completed",Done:2,Total:2};
 const response=path.split("?")[0].endsWith("/summary")?{run,remaining:0,states:{valid:2}}:
 path.includes("/results?")?{rows:[0,1].map(candidate=>({candidate,status:"valid",summary:{Period:"2024",Role:"train",Index:candidate,Params:{N:2-candidate},Performance:{Benchmark:"base",Annual:.1,Excess:.05,Drawdown:-.03,Reference:.05,Trades:1}}}))}:
 path.endsWith("?input=1")?{input:s}:[];
 return new Response(JSON.stringify(response),{status:200});
};
async function verify(){
 window.history.replaceState(null,"",m.link(7));
 const app=h(QueryClientProvider,{client},h(MemoryRouter,{initialEntries:[m.link(7)],future:{v7_startTransition:true,v7_relativeSplatPath:true}},h(m.Universe)));
 await act(async()=>root.render(app));
 // A query can schedule a second render (summary -> detail). Flush both
 // React and the Query notification queue, including chained requests.
 const flush=async()=>{
  for(let pass=0;pass<8;pass++){
   await act(async()=>{await new Promise(done=>setTimeout(done,6))});
   if(pass>=1 && client.isFetching()===0)return;
  }
  assert.equal(client.isFetching(),0,"mock queries did not settle");
 };
 await flush();
 const headings=[...document.querySelectorAll("h3")];
 const links=label=>[...headings.find(x=>x.textContent.startsWith(label)).closest("article").querySelectorAll("a")];
 const targets=links("候選比較").map(x=>x.getAttribute("href"));
 assert.deepEqual(targets,[m.link(7,0),m.link(7,1)]);
 const sorted=links("參數地形");
 assert.deepEqual(sorted.map(x=>x.getAttribute("href")),[targets[1],targets[0]]);
 await act(async()=>sorted[1].click());
 await flush();
 const back=[...document.querySelectorAll("a")].find(x=>x.textContent==="返回候選");
 assert.equal(back.getAttribute("href"),m.link(7));
 await act(async()=>back.click());
 await flush();
 assert.match(document.body.textContent,/候選比較/);
 assert.equal(JSON.stringify(s),before);
 assert.ok(calls>=4);
 const data={Symbol:"1234",Calendar:["2013-01-02","2013-01-03","2013-01-04"],Status:"SSX",Close:[5,10,0],Source:"test",Grid:{Rise:[20,30],Drawdown:[5],Days:[5],Continuation:[1],Offsets:[-1,0,1]},Rallies:[{Group:1,Start:0,Peak:1,Missing:0,Cuts:[{Drawdown:5,Levels:2,Confirmed:-1}]}],Pauses:[],Highs:[{At:1,Levels:[2],Windows:[{Best:-1,Observed:0}]}]};
 act(()=>root.render(h(m.SegmentDetail,{data})));
 assert.match(document.body.textContent,/尚未確認/);
 click("2013-01-02");
 assert.match(document.body.textContent,/期間外/);
 click("停滯");assert.match(document.body.textContent,/無此類事件/);
 click("新高");assert.match(document.body.textContent,/僅 0 日/);
 click("逐日對照");assert.match(document.body.textContent,/缺報/);
 assert.doesNotMatch(document.body.textContent,/年化|首選/);
 const totals={WithRallies:1,Stocks:2,Rallies:1,Groups:1,Pauses:0,Highs:1,Checks:63,Reached:0,Stalled:0,Unknown:63,Observed:2,Unquoted:1,GapRallies:0,OpenCuts:1,Available:2,Missing:1,Outside:0,Flags:0};
 act(()=>root.render(h(MemoryRouter,null,h(m.SegmentTable,{id:8,totals,members:{"1234":0},offset:0,rows:[{candidate:0,status:"valid",summary:{...totals,Symbol:"1234"}}]}))));
 assert.equal(document.querySelector("a").getAttribute("href"),m.link(8,0));
 assert.match(document.body.textContent,/觀察不足 63/);
 // Reverse research is read-only. Exercise the full route with synthetic dates.
 global.FormData=window.FormData
 const run2={ID:9,Kind:"reverse",Status:"completed",Done:39,Total:39}
 const names=Array.from({length:37},(_,i)=>"指標"+i)
 names[9]="RSI";names[36]="MACD 柱體";
 const c={SourceRun:1,From:"2013-01-02",To:"2017-12-29",Quoted:4,Names:names,Stocks:1,Roles:[1,2,3],Columns:13658139,Parameters:6860740}
 const a={Column:495,Family:9,Name:"RSI",N:20,State:"高於 50"}
 const y={Symbol:"1234",Signal:"2013-01-03",At:"2013-01-04",NextRole:1,Fill:"2013-01-04",Raw:10,SignalDistance:.01,FillDistance:.01,High:null,Low:null,After:null}
 const queries=[]
 global.fetch=async (path,opt)=>{
  assert.equal(opt.method??"GET","GET")
  const {pathname,searchParams:p}=new URL(path,"http://localhost")
  let v=[]
  if(pathname.endsWith("/summary"))v={run:run2,remaining:0,states:{valid:39},reverse:c}
  else if(pathname.endsWith("/results"))v={rows:[{candidate:0,status:"valid",summary:{Name:"欄位"}}]}
  else if(pathname.endsWith("/reverse")){
   queries.push(p)
   switch(p.get("view")){
    case "column":
     v={Feature:a,Role:0,Way:0,Background:{},Profile:[{Z:0,Offset:0,N:3,Positive:1}],Probe:{Total:2,Known:1,Full5:0,Hit:[1],Early:[0],Same:[0],Late:[0],Stocks:[1],Expected:[.3],Years:[[1]]},Nearby:null,Cases:[y],Counter:null}
     break
    case "trace":
     v={Symbol:"1234",Anchor:"2013-01-04",Step:0,Total:1,From:0,Events:[y],Positions:[{Offset:0,Status:"observed",Price:10,Trigger:1,Date:"2013-01-04",Role:1}]}
     break
    case "match":
     v={Symbol:"1234",Date:p.get("date"),Count:[[1,0,1,0]],Rows:[a],Total:26,From:+p.get("from"),Step:0}
     break
    case "scale":
     v={shapes:["同口徑全部股日"],scale:{Period:20,Controls:[{Counts:[1,0,1],StockYear:[1,0,1],Date:[.5,.5,1],Years:[]}],Rows:[{N:2,Stocks:1,Future:[1,0,0,1],ByYear:[[1,0,0,1]],RandomUp:.5,RandomDown:0,Hits:[1],Expected:[1]}],Captures:[]}}
     break
    case "stalls":
     v=[{Days:20,Level:5,Highs:2,Breakout:1,Stall:1,Unknown:0,Outcome:[[1,0,0,0]]}]
     break
   }
  }
  return new Response(JSON.stringify(v),{status:200})
 }
 const goTo=async(label)=>{
  const a=[...document.querySelectorAll("a")].find(x=>x.textContent===label)
  assert.ok(a,label)
  await act(async()=>a.click());await flush()
 }
 const route=m.link(9)
 window.history.replaceState(null,"",route)
 await act(async()=>root.render(h(QueryClientProvider,{client},h(MemoryRouter,{initialEntries:[route],future:{v7_startTransition:true,v7_relativeSplatPath:true}},h(m.Universe)))))
 await flush();await flush()
 assert.match(document.body.textContent,/跨股精準案例/)
 assert.doesNotMatch(document.body.textContent,/首選|候選比較/)
 await goTo("1234")
 assert.match(document.body.textContent,/1234 全期轉為成立/)
 assert.equal(queries.at(-1).get("date"),y.At)
 await goTo("2013-01-03")
 assert.equal(queries.at(-1).get("view"),"match")
 assert.equal(queries.at(-1).get("date"),y.Signal)
 await goTo("下一頁")
 assert.equal(queries.at(-1).get("from"),"25")
 await goTo("RSI 20")
 const select=document.querySelector(".rx form select")
 act(()=>{select.value="36";select.dispatchEvent(new window.Event("change",{bubbles:true}))})
 const form=select.form
 for(const [k,n] of Object.entries({f:239,l:240,g:240}))form.elements[k].value=n
 await act(async()=>form.requestSubmit())
 await flush()
 assert.ok(queries.some(p=>p.get("column")==="13658138"))
 await goTo("共同條件與先後")
 assert.match(document.body.textContent,/同口徑全部股日/)
 assert.match(document.body.textContent,/訊號年/)
 await goTo("停滯後續")
 assert.match(document.body.textContent,/均線上、排名上半/)
// Private structure research. Every URL remains a read of a saved training job.
 const run3={ID:10,Kind:"structure",Status:"completed",Total:3,Done:3};
 const headers=[1,2].map(n=>({ID:"check"+n,Batch:"test",Family:"方向",Name:"結構"+n,Signals:10,Entries:2,Conflicts:0,Trades:n-1,Years:1,Matched:0,Groups:1,Both:0,Tests:1,Group:.6,Time:.1,Mean:.1,Up:0,Down:0}));
 const period={Trades:{Buys:1,Closed:0,Profit:0,Loss:0,Return:0,Days:1,NoFill:0,Deferred:0,Fees:0,Open:1,OpenMark:.5,EndGap:1,Pending:0,Missing:1,Uncertain:0,Cancelled:0,Clean:0,CleanReturn:0,OffRally:1,OffLosses:0,Partial:0,OffReturn:0},
 Observations:{Starts:1,Stops:0,Eligible:1,Unknown:0,Active:1,Resolved:[0,0,0,1],Full:[0,0,0]}};
 const match0={N:0,Dates:0,Months:0,Stocks:0,Observed:[0,0,0],Expected:[0,0,0],NoControl:1,Day:[0,0,0],Month:[0,0,0],Stock:[0,0,0],Years:[0],Edges:[[0,0]],Low:[0,0],High:[0,0],Lost:0,Blocks:0};
 const sums={Rules:2,Tests:2,Stocks:1,From:"2013-01-02",To:"2017-12-29",Pairs:1,Run:2}
 const find0={Section:"訓練",Title:"舉例判讀",Observation:"來源完整",Evidence:"合成資料"};
 const taps=[]
 global.fetch=async (path,opt)=>{
  assert.equal(opt.method??"GET","GET")
  const {pathname,searchParams:p}=new URL(path,"http://localhost")
  let v=[]
  if(pathname.endsWith("/summary"))v={run:run3,remaining:0,states:{valid:3},structure:sums}
  else if(pathname.endsWith("/results"))v={rows:headers.map((summary,i)=>({candidate:i+1,status:"valid",summary}))}
  else if(pathname.endsWith("/structure")){
   taps.push(p)
   let k=Number(p.get("step"))
   if(!k)v={total:1,rows:p.get("view")==="report"?[find0]:[{Label:"測試組",Round:"test",Parent:"1",Notes:"觀察",Coverage:sums}]}
   else if(p.get("view")==="report")v={head:headers[k-1],notes:[find0],rule:{Idea:"先觀察再判斷",Enter:"0",Leave:"0",Params:{}},result:{Setting:"原設定",Total:period,Years:[period],Trading:1,Catch:{Observed:2,Spans:3,Groups:1,GroupsSeen:1,GroupsTouched:1,Participated:1,Missed:1,NearBoth:0,EqualGroups:.6}},match:{Broad:match0,Joint:match0,Context:match0,UnknownRisk:0,UnknownBreakout:0,Full:1,TriggerDates:1,FirstTenN:1,EffectiveDays:1},axes:Array.from({length:8},(_,j)=>({name:j?"先行"+j:"持續時間",count:201,method:"縮放",parameter:"N"}))}
   else if(p.get("view")==="pairs")v={total:1,rows:[{B:"check2",Known:3,Both:1,Common:1,AOnly:0,BOnly:0,Enters:1,AtOdds:1,FlipAB:0,FlipBA:0,ActiveA:2,ActiveB:3}]}
   else if(p.get("view")==="scale"){
    const off=Number(p.get("offset"))
    v={total:201,rows:Array.from({length:off?1:200},(_,i)=>({Value:off+i+1,Entries:1,Closed:0,Group:0,PnL:0,Matched:0,Up:0,Down:0}))}
   }else v={total:0,rows:null}
  }
  return new Response(JSON.stringify(v),{status:200})
 }
 window.history.replaceState(null,"",m.link(10))
 await act(async()=>root.render(h(QueryClientProvider,{client},h(MemoryRouter,{key:'structure',initialEntries:[m.link(10)],future:{v7_startTransition:true,v7_relativeSplatPath:true}},h(m.Universe)))))
 await flush();await flush()
 await goTo("結構1")
 assert.match(document.body.textContent,/先觀察再判斷/)
 await goTo("成交與配對")
 assert.match(document.body.textContent,/觸發後 60 個交易日/)
 assert.doesNotMatch(document.querySelector(".st").textContent,/NaN|Infinity|undefined/)
 await goTo("個股與反例");assert.match(document.body.textContent,/沒有符合的紀錄/)
 await goTo("鄰近設定");assert.match(document.body.textContent,/原設定/)
 await goTo("尺度檢查");await flush()
 assert.ok(taps.some(p=>p.get("offset")==="200"))
 const axis=document.querySelector('select[aria-label="比較尺度與先行條件"]')
 assert.equal(axis.options.length,8)
 await act(async()=>{axis.value="7";axis.dispatchEvent(new window.Event("change",{bubbles:true}))})
 await flush()
 assert.ok(taps.some(p=>p.get("axis")==="7"&&p.get("offset")==="200"))
 await goTo("重疊與互補")
 await goTo("結構2");assert.ok(taps.some(p=>p.get("step")==="2"))
 await goTo("← 返回結構清單")
 await goTo("研究判斷");assert.match(document.body.textContent,/舉例判讀/)
 await goTo("批次與來源");await goTo("測試組")
 assert.equal(document.querySelectorAll(".stGrid tbody tr").length,2)
 console.log("PASS structure settings, controls, examples, paged axes, pair links, sources");
 console.log("PASS reverse, trace, inversion, page, last MACD, scale, stalls");
 console.log("PASS comparison, terrain, candidate zero, return, read-only queries and segments");
}
verify().catch(err=>{console.error(err);process.exitCode=1}).finally(()=>{act(()=>root.unmount());client.clear();dom.window.close()});
