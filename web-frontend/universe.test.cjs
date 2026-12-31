const {test} = require("node:test");
const assert = require("node:assert/strict");
const React = require("react");
const {renderToStaticMarkup} = require("react-dom/server");
const {buildSync} = require("esbuild");
const source = buildSync({
 stdin: {contents:["model","Editor","Analysis","Segments"].map(n=>'export * from "./src/features/universe/'+n+'"').join("\n"),resolveDir:__dirname},
 platform:"node",format:"cjs",bundle:true,packages:"external",jsx:"automatic",write:false
}).outputFiles[0].text;
const lib={};
new Function("module","require","window",source)(lib,require,{localStorage:{getItem:()=>null}});
const m=lib.exports;
const render=(view,props)=>renderToStaticMarkup(React.createElement(view,props));
test("separate research entry points",()=>{
 const spec=m.initial();
 const html=render(m.Editor,{spec,events:false,set:()=>{}});
 for(const t of ["價格條件","策略調度","進場集合","出場集合","資金分配","操縱變因","連線畫布"])assert.ok(html.includes(t),t);
 const event=render(m.Editor,{spec,events:true,set:()=>{}});
 assert.ok(event.includes("命中前後天數")&&!event.includes("資金分配"));
 assert.equal(Object.keys(m.methods).length,6);
});
test("candidate zero and original offsets survive links",()=>{
 assert.equal(m.link(17,0,25),"/universe?tab=records&run=17&offset=25&step=0");
 assert.equal(m.pct(0.01," pp"),"1.00 pp");
 assert.equal(m.pct(null),"—");
});
test("event results keep missed cases",()=>{
 const html=render(m.Analysis,{rows:[{Day:"2024-01-02",Symbol:"TW/2330",Lag:null,Adverse:-0.05,Move:0.5}]});
 assert.match(html,/TW\/2330/);assert.match(html,/50.00%/);assert.match(html,/-5.00%/);
});
test("trade results expose trace and account",()=>{
 const html=render(m.Analysis,{rows:[{Day:"2024-01-03",Equity:123,Marks:{"TW/X":10},Held:{},Cash:123,Benchmark:100,Drawdown:0}]});
 for(const t of ["資產走勢","持股演變","報酬歸因","強勢股捕捉","交易追蹤","123"])assert.ok(html.includes(t));
});

test("structure branches add instead of cross multiplying unrelated axes",()=>{
 const s=m.initial(); const a={Path:"Plan.Cost",Values:[0,1]}
 s.Search.Axes=[a];s.Search.Branches=[[a],[a,a]]
 assert.equal(m.space(s),12n)
})
test("case traces keep zero execution bias and random control separate",()=>{
 const html=render(m.Analysis,{rows:[{Day:"2021-01-01",Symbol:"A",Lag:0,ExecutionError:0,Control:true,Capture:.4,Move:.2,Adverse:0}]})
 for(const word of ["40.00%","0.00%","同頻對照","開盤偏差"])assert.ok(html.includes(word))
})

test("event and portfolio fields round trip without modifying the source",()=>{
 function find(n,label){
  if(Array.isArray(n))return n.map(x=>find(x,label)).find(Boolean);
  if(!React.isValidElement(n))return;
  return n.type===m.Field&&n.props.label===label?n:find(n.props.children,label);
 }
 for(const [events,label,read] of [[true,"觀察天數",s=>s.Trial.Event.Horizon],[false,"檔數（0 為全部）",s=>s.Trial.Plan.Allocation.Limit]]){
  const spec=m.initial(),original=JSON.stringify(spec);
  let changed;
  const tree=m.Editor({spec,events,set:v=>changed=v});
  find(tree,label).props.set(37);
  assert.equal(JSON.stringify(spec),original);
  const saved=JSON.parse(JSON.stringify(changed));
  assert.equal(read(saved),37);
  assert.equal(find(m.Editor({spec:saved,events,set:()=>{}}),label).props.value,37);
 }
});

test("market fees are optional, independent and expose sell tax",()=>{
 const spec=m.initial();
 spec.Trial.Plan.Rates.TW={Buy:0.001,Sell:0.002,Tax:0.003};
 const html=render(m.Editor,{spec,events:false,set:()=>{}});
 for(const label of ["台股自訂費率","美股自訂費率","買進費率","賣出費率","賣出稅率","0.003"]) assert.ok(html.includes(label),label);
 assert.equal((html.match(/賣出稅率/g)||[]).length,1)
});
