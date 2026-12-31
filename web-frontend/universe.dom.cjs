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
 const flush=()=>act(async()=>{await new Promise(done=>setTimeout(done,12))});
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
 console.log("PASS comparison, terrain, candidate zero, return, read-only queries and segments");
}
verify().catch(err=>{console.error(err);process.exitCode=1}).finally(()=>{act(()=>root.unmount());client.clear();dom.window.close()});
