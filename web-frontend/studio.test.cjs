// node --test studio.test.cjs
const {test}=require("node:test")
const assert=require("node:assert/strict")
const React=require("react")
const {renderToStaticMarkup}=require("react-dom/server")
const {buildSync}=require("esbuild")
const {createElement:h}=React
const M={}
const source=buildSync({stdin:{contents:["navigation","jobResults","types","Editor","Galaxy","Results","Analysis","Assemble","Contributions","Export","Joint"].map(n=>'export * from "./src/features/studio/'+n+'"').join("\n"),resolveDir:__dirname},platform:"node",format:"cjs",bundle:true,packages:"external",jsx:"automatic",write:false}).outputFiles[0].text
const bundled={};new Function("module","require",source)(bundled,require);Object.assign(M,bundled.exports)
const render=(view,props)=>renderToStaticMarkup(h(view,props))
for(const kind of Object.keys(M.kinds)){
 test(kind+" 呈現編輯器與操縱變因",()=>{
  const job=M.create(kind)
  const html=render(M.Editor,{job,set:()=>{}})
  for(const text of ["邏輯","進場","出場","行為","每日倍數","操縱變因"])assert.ok(html.includes(text))
  const paths=job.axes.flatMap(a=>[a.path,...a.links??[]])
  assert.equal(paths.length,new Set(paths).size)
  for(const p of paths)assert.notEqual(p.split(".").reduce((x,k)=>x[k],job.plan),undefined)
 })
}
test("事件序列空因子可載入",()=>{
 const job=M.create("model")
 job.plan.models[0].engines[0]={factors:null,entryMode:"",exitMode:"",transitions:[{from:0,to:1,when:M.cond()}]}
 assert.match(render(M.Editor,{job,set:()=>{}}),/事件 1/)
})
test("固定成品延續分期與行情，績效核對不容許微差",()=>{
 const q={...M.create("strategy"),holdout:2744,max_drawdown:.4}
 const fixed=M.fixedJob(q,q.plan,"bars")
 assert.equal(fixed.holdout,2744)
 assert.equal(fixed.market_hash,"bars")
 assert.deepEqual(fixed.axes,[])
 assert.equal(fixed.max_drawdown,undefined)
 const point={start_time_ms:Date.UTC(1988,0,4),end_time_ms:Date.UTC(2015,11,31),excess:.2325,drawdown:.2}
 assert.equal(M.matchesScore(point,{...point,excess:point.excess+Number.EPSILON}),false)
 const result={points:[{time:point.start_time_ms/1000},{time:Date.UTC(2026,11,1)/1000}],excess:.1606,maxDrawdown:.8}
 const html=render(M.Performance,{point,result,split:true,fold:{test:-.0124,drawdown:.76}})
 assert.match(html,/訓練期.*2015-12-31.*23.25.*測驗期.*-1.24.*全期.*16.06/)
 assert.match(render(M.Performance,{point,result,split:true}),/無法計分/)
})
const date=(year)=>Date.UTC(year,11,31)/1000
const data=[[100,110,110],[100,100,110],[100,100,100]].map((prices,i)=>({instrument:String(i),result:{points:prices.map((benchmark,t)=>({time:date(2020+t),benchmark,equity:100+10*t}))}}))
test("星系顯示 231 組年度再平衡，單一標的只比較持有，無資料不排名",()=>{
 const a=M.comparisons(data,"0")
 assert.equal(a.mixes.length,231)
 assert.equal(a.value,120)
 assert.ok(Math.abs(a.mixes.find(m=>m.weights.join()==="50,50,0").wealth-110.25)<1e-8)
 assert.equal(M.comparisons(data.slice(0,1),"0").mixes.length,1)
 assert.equal(M.comparisons(data,"0","2021").value,110)
 assert.equal(M.comparisons([],"0"),undefined)
 assert.match(render(M.Galaxy,{data:{results:data},instrument:"0",name:x=>x}),/領先 231 \/ 231/)
 assert.doesNotMatch(render(M.Galaxy,{instrument:"0",name:x=>x}),/領先/)
})
test("呈現負值與錯誤點",()=>{
 const job={...M.create("factor"),instruments:["a","b"]}
 const html=render(M.Matrix,{job,batch:{points:[{instrument:"a",index:0,excess:-.2,drawdown:.25,values:[20,1,1]},{instrument:"b",index:0,error:"暖機不足"}]},name:x=>x})
 assert.match(html,/-20.00 \/ 25.00/)
 assert.match(html,/暖機不足/)
})
test("貢獻差額、失敗原因與重疊分母",()=>{
 const html=render(M.ContributionTables,{data:{
  differences:[{name:"甲",excess:-.035,risk:.02,trades:3},{name:"乙",error:"條件衝突"}],
  overlap:[{name:"甲乙",valid:8,both:2,left:3,right:1},{name:"乙丙",valid:0,both:0,left:0,right:0}]
 }})
 for(const s of ["-3.50","2.00","條件衝突","25.00%","—"])assert.ok(html.includes(s))
 assert.ok(!html.includes("NaN"))
})
test("CSV 防止執行公式並保留負數",()=>{
 const value=M.csv([['=A1',-.125,'a"b']])
 assert.ok(value.includes("'=A1"))
 assert.ok(value.includes('"-0.125"'))
 assert.ok(value.includes('a""b'))
})

test("載入舊計分組與全額成交",()=>{
 const job=M.create("model")
 job.plan.models[0].engines=[{factors:null,scores:{trend:true,slow:60,slope:"mid",exit:"fast_mid"}}]
 job.plan.full={atrPeriod:14,atrMultiple:2}
 const view=render(M.Editor,{job,set:()=>{}})
 assert.match(view,/加權訊號與解除規則/)
 assert.match(view,/ATR 週期/)
 assert.doesNotMatch(view,/＋因子/)
})
test("多行為使用獨立倍數並保留共同限制",()=>{
 const job=M.create("strategy")
 job.plan.sleeves=[1,2].map((leverage,model)=>({model,weight:1,behavior:{leverage,allocation:1}}))
 const view=render(M.Editor,{job,set:()=>{}})
 assert.match(view,/共同倉位/)
 assert.match(view,/行為 2/)
 assert.equal((view.match(/每日倍數/g)||[]).length,2)
 assert.ok(!M.axesFor(job.plan).find(a=>a.path==="behavior.leverage"))
})

test("跨頁保留同分前緣，拒絕游標缺口",async()=>{
 const rows=[1,2,2].map(excess=>({instrument:"A",drawdown:.2,excess}))
 const read=async i=>({points:[rows[i]],id:"d",market_hash:"m",next:i+1,done:3,total:5})
 const r=await M.loadResults("d",3,1,read,()=>{})
 assert.deepEqual(r.points.map(x=>x.pareto),[false,true,true])
 await assert.rejects(M.loadResults("d",3,1,async()=>read(1),()=>{}),/不連續/)
})
test("保存成果的原生連結固定工作、範圍及選點",()=>{
 const {StaticRouter}=require("react-router-dom/server")
 const source={id:58,until:33},point={index:0,instrument:"A+B / 台"}
 const href=p=>M.studioUrl("factor",1,false,source,p)
 const job={...M.create("factor"),instruments:[point.instrument]}
 const html=renderToStaticMarkup(h(StaticRouter,{location:"/studio"},h(M.Matrix,{job,batch:{points:[{...point,excess:0,drawdown:0}]},name:x=>x,href})))
 assert.ok(html.includes('href="'+href(point).replaceAll("&","&amp;")+'"'))
 assert.deepEqual(M.readStudioUrl(new URL(href(point),"http://localhost").search),{kind:"factor",tab:1,testing:false,source,point})
 assert.equal(M.readStudioUrl("?tab=1&job=-3&until=5").source,undefined)
})
test("每個研究層級都有獨立的回測位置",()=>{
 const keys=new Set()
 for(const kind of Object.keys(M.kinds)){
  for(const testing of [true,false]){
   const page=M.readStudioUrl(new URL(M.studioUrl(kind,4,testing),"http://localhost").search)
   assert.equal(page.tab,4)
   keys.add(M.slot(page.kind,page.testing))
  }
 }
 assert.equal(keys.size,Object.keys(M.kinds).length*2)
})

test("聯合比較保留並列、風險取捨與跨頁優勢",()=>{
 const joint={mean:.2,worst:.1,risk:.3,deviation:.08,wins:1,score:.2}
 const points=[joint,{...joint,worst:0},joint,{...joint,risk:.4,mean:.25},undefined].flatMap((joint,index)=>
  ["NDX","TWII"].map((instrument,i)=>({
   joint:i===0?joint:undefined,index,instrument,start_time_ms:Date.UTC(2014,0,2+i),
   end_time_ms:Date.UTC(2015,11,31),excess:joint?i?joint.worst:2*joint.mean-joint.worst:0,
   drawdown:joint?.risk??0,error:joint?undefined:"計算失敗"
  })))
 const result=M.jointRows(points)
 assert.deepEqual(result.filter(r=>r.front).map(r=>r.point.index).sort(),[0,2,3])
 const html=render(M.Ranking,{points,joint:{period:"common",cutoff:Date.UTC(2016,0,1)-1},choose:()=>{}})
 assert.match(html,/NDX · 2014-01-02 ～ 2015-12-31/)
 assert.match(html,/TWII · 2014-01-03 ～ 2015-12-31/)
 assert.match(html,/帕累托/)
 assert.match(html,/最低超額/)
 assert.match(html,/訓練期/)
})
test("聯合設定、跨層開放及固定回測保留分界與暖機",()=>{
 const job={...M.create("strategy"),instruments:["a","b"],joint:{period:"full",cutoff:1650000000000,markets:{a:{fee:0},b:{dividend:.042}}}}
 job.plan.models[0].engines.push(M.engine())
 job.plan.models[0].engines[0].factors.push(M.factor())
 const linked=M.paired(job)
 assert.ok(linked.axes.some(a=>a.links?.includes("models.0.engines.0.factors.0.exit.right.kind")))
 const open=M.expand(job)
 assert.deepEqual(M.expand(open),open)
 for(const path of ["models.0.include","models.0.engines.0.include","models.0.engines.0.factors.0.include","models.0.when.op","models.0.engines.0.factors.0.entry.right.kind","behavior.leverage","overlap"])assert.ok(open.axes.some(a=>a.path===path),path)
 const fixed=M.fixedJob(open,job.plan,"locked",60)
 assert.deepEqual(fixed.joint,{...job.joint,warm:60})
 assert.deepEqual(fixed.axes,[])
 assert.match(render(M.Environments,{job,set:()=>{},name:k=>k}),/4.2/)
 assert.match(render(M.Estimate,{job,limit:"100",data:{total:1000,other:{}}}),/400 次/)
})
