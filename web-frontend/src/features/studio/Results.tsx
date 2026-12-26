import {useState} from "react"
import {Link} from "react-router-dom"
import {Line,LineChart,ResponsiveContainer,Tooltip,XAxis,YAxis} from "recharts"
import {date,label,labels,pct,type Batch,type Forward,type Job,type Result,type Sample} from "./types"
import {pick,num} from "./Editor"

export function Matrix({batch,job,selected,choose,name,href}:{batch:Batch,job:Job,selected?:Sample,choose:(s:Sample)=>void,name:(s:string)=>string,href?:(s:Sample)=>string}){
 const [ref,setRef]=useState<number>(),[front,filter]=useState(false),[page,go]=useState(0),[order,sort]=useState("index"),[weight,setWeight]=useState(1)
 const data=new Map<number,Map<string,Sample>>()
 for(const p of batch.points??[]){
  if(!data.has(p.index))data.set(p.index,new Map())
  data.get(p.index)!.set(p.instrument,p)
 }
 const periods=new Map<string,string>()
 let comparable=true
 for(const p of batch.points??[]){
  if(p.error)continue
  const range=p.start_time_ms+"-"+p.end_time_ms
  if(periods.has(p.instrument)&&periods.get(p.instrument)!==range)comparable=false
  periods.set(p.instrument,range)
 }
 const score=(r:Map<string,Sample>)=>{
  const values=Array.from(r.values()).filter(v=>!v.error)
  return values.length===job.instruments.length?values.reduce((s,p)=>s+(order==="risk"?-p.drawdown:order==="return"?p.excess:p.excess-weight*p.drawdown),0)/values.length:-Infinity
 }
 const rows=Array.from(data).filter(([,r])=>!front||Array.from(r.values()).some(s=>s.pareto))
 if(comparable&&order!=="index")rows.sort((a,b)=>score(b[1])-score(a[1]))
 const offset=Math.max(0,Math.min(page,Math.ceil(rows.length/40)-1))*40
 return <>
 <div className="st-row">{!comparable?"計分期間不同，暫停排名":pick("排序",order,{index:"計算順序",return:"平均超額年化",risk:"平均回撤由小到大",score:"平均超額年化 − 權重 × 平均回撤"},sort)}
 {order==="score"&&num("權重",weight,setWeight)}
 {job.mode==="optimize"&&<label><input type="checkbox" checked={front} onChange={e=>filter(e.target.checked)}/>含前緣點</label>}
 {ref!==undefined&&<button onClick={()=>setRef(undefined)}>取消對照 #{ref+1}</button>}
 <small>{job.holdout||job.joint?.cutoff?"訓練期":"全期"} · {ref!==undefined?"相對對照組的超額年化差／最大回撤差（百分點）":"超額年化（百分點）／最大回撤（%）"}</small></div>
 <div className="st-scroll"><table><thead><tr><th>組合</th><th>操縱變因</th>{job.instruments.map(s=><th key={s}>{name(s)}</th>)}</tr></thead>
 <tbody>{rows.slice(offset,offset+40).map(([i,row])=>{
 const values=Array.from(row.values())[0].values
 return <tr key={i}><td><button aria-pressed={i===ref} onClick={()=>setRef(i===ref?undefined:i)}>#{i+1} 對照</button></td>
 <td><details><summary>{values?.map(v=>labels[v]??v).join(" · ")||"固定"}</summary>{job.axes.map((a,j)=><p key={j}>{label(a.path)}　{values?.[j]}</p>)}</details></td>
 {job.instruments.map(s=>{
  const p=row.get(s),b=ref===undefined?undefined:data.get(ref)?.get(s)
  if(!p||p.error||ref!==undefined&&(!b||b.error))return <td key={s} className="st-warning">{p?.error||(!p?"未算":"缺對照")}</td>
  if(b&&(b.start_time_ms!==p.start_time_ms||b.end_time_ms!==p.end_time_ms))return <td key={s}>期間不同</td>
  const excess=p.excess-(b?.excess??0),risk=p.drawdown-(b?.drawdown??0)
  const active=selected?.index===i&&selected.instrument===s
  const content=<>
  {p.pareto&&"◆ "}{pct(excess,"")} / {pct(risk,"")}
  {[excess,-risk].map((n,j)=><span key={j}><i style={{width:Math.min(50,Math.abs(n)*100)+"%",background:j?"#ff9786":"#56e3d9",left:n<0?"auto":"50%",right:n<0?"50%":"auto"}}/></span>)}
  </>
  return <td key={s}>{href?<Link className="st-point" to={href(p)} aria-current={active?"true":undefined}
   onClick={event=>{
    if(event.button===0&&!event.ctrlKey&&!event.metaKey&&!event.shiftKey&&!event.altKey){
     event.preventDefault();choose(p)
    }
   }}>{content}</Link>:<button className="st-point" onClick={()=>choose(p)} aria-pressed={active}>{content}</button>}</td>
 })}</tr>})}</tbody></table></div>
 {!rows.length&&<p>沒有符合目前條件的點</p>}
 <div className="st-row"><button disabled={!offset} onClick={()=>go(offset/40-1)}>上頁</button>{offset+1}–{Math.min(offset+40,rows.length)} / {rows.length}<button disabled={offset+40>=rows.length} onClick={()=>go(offset/40+1)}>下頁</button></div>
 </>
}
export function Terrain({job,batch,point,choose}:{job:Job,batch:Batch,point:Sample,choose:(s:Sample)=>void}){
 const [x,setX]=useState(0),[y,setY]=useState(1)
 const options=Object.fromEntries(job.axes.map((a,i)=>[i,label(a.path)]))
 const grid=batch.points.filter(p=>p.instrument===point.instrument&&p.values?.every((v,i)=>i===x||i===y||v===point.values[i]))
 const keys=(axis:number)=>Array.from(new Set(grid.map(p=>p.values[axis]))).sort((a,b)=>Number(a)-Number(b))
 const xs=keys(x),ys=keys(y)
 const cells=new Map(grid.map(p=>[JSON.stringify([p.values[x],p.values[y]]),p]))
 if(!job.axes.length)return null
 return <details><summary>參數地形 · 其他變因固定在選點</summary><div className="st-row">
 {pick("橫軸",String(x),options,k=>{if(+k===y)setY(x);setX(+k)})}
 {job.axes.length>1&&pick("縱軸",String(y),options,k=>{if(+k===x)setX(y);setY(+k)})}</div>
 {xs.length*ys.length>10000?<p>切面過大，請換軸</p>:<div className="st-scroll"><table><thead><tr><th>{job.holdout||job.joint?.cutoff?"訓練期":"全期"}超額年化（百分點）／回撤</th>{xs.map(v=><th key={v}>{v}</th>)}</tr></thead>
 <tbody>{ys.map((v,j)=><tr key={j}><th>{v}</th>{xs.map(u=>{
 const p=cells.get(JSON.stringify([u,v]))
 return <td key={u}>{p&&!p.error?<button style={{background:p.excess>0?"#164c50":"#592f3d"}} aria-pressed={p.index===point.index} onClick={()=>choose(p)}>{pct(p.excess,"")} / {pct(p.drawdown)}</button>:p?.error||"未算"}</td>
 })}</tr>)}</tbody></table></div>}</details>
}
export function matchesScore(p:Sample,s:Sample){
 return (["index","instrument","error","start_time_ms","end_time_ms","annual","excess","drawdown","wealth","trades"] as const).every(k=>p[k]===s[k])
}
export function fixedJob(q:Job,plan:Job["plan"],market_hash?:string,warm?:number):Job{
 return {...q,...(q.joint?{joint:{...q.joint,warm:warm??q.joint.warm}}:{}),plan,mode:"backtest",axes:[],market_hash,max_drawdown:undefined}
}
export function Performance({point:p,result:r,fold,split}:{point:Sample,result:Result,fold?:Forward,split:boolean}){
 const first=r.points[0],last=r.points.at(-1)!
 return <div className="st-scroll"><table>
 <thead><tr><th>計分期間</th><th>起點</th><th>終點</th><th>超額年化（百分點）</th><th>最大回撤</th></tr></thead>
 <tbody>{split&&<>
 <tr><th>訓練期</th><td>{date(p.start_time_ms)}</td><td>{date(p.end_time_ms)}</td><td>{pct(p.excess,"")}</td><td>{pct(p.drawdown)}</td></tr>
 <tr><th>測驗期（續持）</th><td>{date(p.end_time_ms)}</td><td>{date(last.time)}</td>{fold?<><td>{pct(fold.test,"")}</td><td>{pct(fold.drawdown)}</td></>:<td colSpan={2}>無法計分</td>}</tr></>}
 <tr><th>全期</th><td>{date(first.time)}</td><td>{date(last.time)}</td><td>{pct(r.excess,"")}</td><td>{pct(r.maxDrawdown)}</td></tr>
 </tbody></table></div>
}
export function Track({r,initial}:{r:Result,initial:number}){
 const [t,set]=useState<number>()
 let peak=initial
 const rows=(r.points??[]).map(p=>{peak=Math.max(peak,p.equity);return {...p,date:date(p.time),drawdown:peak?100*(1-p.equity/peak):0}})
 return <>
 <div className="st-row"><strong>全期曲線</strong>　策略年化 {pct(r.annual)}　基準年化 {pct(r.benchmark)}　累積 {pct(r.total)}　成交 {r.trades}</div>
 <ResponsiveContainer width="100%" height={286}><LineChart data={rows} onClick={e=>{const i=e?.activeTooltipIndex;if(i!=null)set(rows[i]?.time)}}>
 <XAxis dataKey="date" minTickGap={40}/><YAxis width={64} domain={["auto","auto"]}/><YAxis yAxisId="dd" orientation="right" unit="%" domain={[0,"auto"]}/>
 <Tooltip contentStyle={{background:"#102039"}}/>
 <Line dataKey="equity" name="資產" stroke="#ffe18c" dot={false} isAnimationActive={false}/>
 <Line dataKey="benchmark" name="基準" stroke="#74c8ff" dot={false} isAnimationActive={false}/>
 <Line dataKey="drawdown" name="回撤 %" yAxisId="dd" stroke="#ff8989" dot={false} isAnimationActive={false}/>
 </LineChart></ResponsiveContainer>
 <div className="st-row">全期成交紀錄 {t&&<button onClick={()=>set(undefined)}>{date(t)}　顯示全部</button>}</div>
 <div className="st-scroll"><table><thead><tr>{["日期","原因","價格","原曝險","新曝險","費用","成交前資產","成交後資產"].map(h=><th key={h}>{h}</th>)}</tr></thead><tbody>
 {(r.events??[]).filter(e=>!t||e.time===t).map((e,i)=><tr key={i}><td>{date(e.time)}</td><td>{({signal:"訊號",liquidate:"期末平倉",settle:"結算",exhausted:"耗盡"} as Record<string,string>)[e.reason]??labels[e.reason]??e.reason}</td><td>{e.price}</td><td>{pct(e.from)}</td><td>{pct(e.to)}</td><td>{e.fee}</td><td>{e.equityBefore}</td><td>{e.equityAfter}</td></tr>)}
 </tbody></table></div>
 {!!r.changes?.length&&<details><summary>事件序列</summary><div className="st-scroll">{r.changes.map((c,i)=><p key={i}>{date(c.time)}　模型 {c.model+1}　引擎 {c.engine+1}　規則 {c.rule+1}　{c.from} → {c.to}</p>)}</div></details>}</>
}
