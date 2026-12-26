import {useMemo,useState} from "react"
import {num,pick} from "./Editor"
import {csv,download} from "./Export"
import {date,pct,type Job,type Joint,type Market,type Metrics,type Sample} from "./types"

const titles={mean:"平均超額",worst:"最低超額",deviation:"超額標準差",risk:"最差回撤",wins:"勝過基準比例",score:"加權分數"}
const keys=Object.keys(titles) as (keyof Metrics)[]
const names={common:"共同期間",full:"各市最大期間"}
const fields={dividend:"年股息 %",drag:"年拖累 %",leverage:"每日倍數",fee:"單邊費率 %",slip:"滑價 %"}
const defaults=[1,0,0,0,0]
type Span={start:number,end:number,train:number,test:number}
export type Preview={total:number,exact?:string,market_hash:string,spans?:Record<string,Span>,other?:Record<string,Span>}
export function Environments({job,set,name}:{job:Job,set:(j:Job)=>void,name:(s:string)=>string}){
 const j=job.joint
 function change(part:Partial<Joint>){
  set({...job,holdout:undefined,joint:{period:"common",...j,...part}})
 }
 return <fieldset><legend><label><input type="checkbox" checked={!!j} onChange={()=>j?set({...job,joint:undefined}):change({})}/>多行情聯合研究</label></legend>
 {j&&<>
 <div className="st-row">{pick("計分期間",j.period,names,v=>change({period:v as Joint["period"]}))}
 <label>訓練截至<input type="date" value={j.cutoff?date(j.cutoff):""} onChange={e=>change({cutoff:e.target.value?Date.parse(e.target.value)+86399999:undefined})}/></label>
 {!j.cutoff&&<span>全期計分，未保留測驗</span>}
 </div>
 <div className="st-scroll"><table><thead><tr><th>市場</th>{Object.values(fields).map(t=><th key={t}>{t}</th>)}<th>買進持有基準</th></tr></thead>
 <tbody>{job.instruments.map(k=>{
 const m=j.markets?.[k]??{}
 const update=(part:Market)=>change({markets:{...j.markets,[k]:{...m,...part}}})
 return <tr key={k}><th>{name(k)}</th>{(Object.keys(fields) as (keyof typeof fields)[]).map(f=>{
 const scale=f==="leverage"?1:100
 return <td key={f}><input aria-label={name(k)+fields[f]} type="number" step="any" min="0" placeholder="沿用" value={m[f]===undefined?"":Number((m[f]!*scale).toPrecision(12))} onChange={e=>update({[f]:e.target.value===""?undefined:+e.target.value/scale})}/></td>
 })}<td>{pick("",m.benchmark??"",{"":"沿用",total:"含股息",price:"僅價格"},benchmark=>update({benchmark}))}</td></tr>
 })}</tbody></table></div>
 <details><summary>聯合評分權重</summary><div className="st-row">{keys.slice(0,5).map((k,i)=><span key={k}>{num((i===2||i===3?"− ":"＋ ")+titles[k],(j.weights??defaults)[i],x=>change({weights:(j.weights??defaults).map((w,n)=>n===i?x:w)}))}</span>)}</div></details>
 </>}
 </fieldset>
}
export function Estimate({job,limit,data}:{job:Job,limit:string,data:Preview}){
 const total=BigInt(data.exact||data.total)
 const amount=limit&&Number.isSafeInteger(+limit)&&+limit>0?BigInt(+limit):total
 const n=amount<BigInt(data.total)?amount:BigInt(data.total)
 const runs=n*BigInt(job.instruments.length)*(data.other?2n:1n)
 const hours=(ms:number)=>Number(runs)*ms/3600000
 const format=(x:number)=>x<1/60?Math.ceil(x*3600)+" 秒":x<1?Math.ceil(x*60)+" 分":x.toLocaleString(undefined,{maximumFractionDigits:1})+" 小時"
 return <fieldset><legend>搜尋預估</legend>
 <div className="st-row"><b>{n.toLocaleString()} / {total.toLocaleString()} 組</b>
 <span>背景覆蓋 {n*10000n<total?"低於 0.01%":pct(Number(n*1000000n/total)/1000000)}</span><span>{runs.toLocaleString()} 次市場計算</span>
 <span>約 {format(hours(5))} ～ {format(hours(10))}（歷史每次 5～10 毫秒粗估，未扣快取）</span></div>
 {data.spans&&<div className="st-scroll"><table><thead><tr><th>行情</th><th>訓練起迄</th><th>計分根數</th><th>測驗根數</th><th>另一期間計分根數</th></tr></thead><tbody>
 {Object.entries(data.spans).map(([k,s])=><tr key={k}><td>{k}</td><td>{date(s.start)} ～ {date(s.end)}</td><td>{s.train}</td><td>{s.test}</td><td>{data.other?.[k]?.train??"無共同期間"}</td></tr>)}
 </tbody></table></div>}
 </fieldset>
}
const objectives=(m:Metrics)=>[m.mean,m.worst,-m.deviation,-m.risk,m.wins]
export function jointRows(points:Sample[],other=false){
 const list=points.flatMap(p=>{
 const row=other?p.other:p
 return row?.joint?[{point:p,m:row.joint,values:objectives(row.joint),front:false}]:[]
 })
 list.sort((a,b)=>{
 for(let i=0;i<5;i++)if(a.values[i]!==b.values[i])return b.values[i]-a.values[i]
 return 0
 })
 const front:typeof list=[]
 for(const row of list){
 const prev=front.at(-1)
 if(prev&&prev.values.every((v,i)=>v===row.values[i])){row.front=true;continue}
 if(!front.some(a=>a.values.every((v,i)=>v>=row.values[i]))){row.front=true;front.push(row)}
 }
 return list
}
export function Ranking({points,joint,choose}:{points:Sample[],joint:Joint,choose:(s:Sample)=>void}){
 const [order,sort]=useState<keyof Metrics>("score"),[only,filter]=useState(false),[other,toggle]=useState(false),[offset,page]=useState(0)
 const rows=useMemo(()=>jointRows(points,other),[points,other])
 const byIndex=useMemo(()=>{
 const groups=new Map<number,Sample[]>()
 for(const p of points){const v=other?p.other:p;if(v){if(!groups.has(p.index))groups.set(p.index,[]);groups.get(p.index)!.push(v)}}
 return groups
 },[points,other])
 const sign=order==="risk"||order==="deviation"?1:-1
 const list=rows.filter(x=>!only||x.front).sort((a,b)=>sign*(a.m[order]-b.m[order])||a.point.index-b.point.index)
 const alt=joint.period==="common"?"full":"common"
 const period=other?alt:joint.period
 return <fieldset><legend>聯合排名 · {joint.cutoff?"訓練期":"全期"}</legend>
 <div className="st-row">
 {pick("期間",period,{[joint.period]:names[joint.period],...points.some(p=>p.other)?{[alt]:names[alt]}:{}},s=>{toggle(s===alt);page(0)})}
 {pick("排序",order,titles,s=>{sort(s as keyof Metrics);page(0)})}
 <label><input type="checkbox" checked={only} onChange={()=>{filter(!only);page(0)}}/>只看帕累托前緣</label>
 <button onClick={()=>download(names[period]+".csv",csv([["候選","期間","前緣",...Object.values(titles)],...list.map(x=>[x.point.index+1,names[period],x.front,...keys.map(k=>x.m[k])])]))}>聯合排名 CSV</button>
 <span>{list.length} 組</span>
 <button disabled={!offset} onClick={()=>page(offset-40)}>上一頁</button><button disabled={offset+40>=list.length} onClick={()=>page(offset+40)}>下一頁</button></div>
 <div className="st-scroll"><table><thead><tr><th>順位</th><th>候選</th><th>市場比較</th>{keys.map(k=><th key={k}>{titles[k]}</th>)}<th>{names[other?joint.period:alt]}分數</th></tr></thead><tbody>
 {list.slice(offset,offset+40).map(({point:p,m,front},i)=>{
 const paired=other?p.joint:p.other?.joint
 return <tr key={p.index}><td>{offset+i+1} {front&&"◆"}</td><td><button disabled={!!p.error} onClick={()=>choose(p)}>#{p.index+1} · {names[joint.period]}明細</button></td>
 <td><details><summary>超額／回撤</summary>{byIndex.get(p.index)?.map(x=><div key={x.instrument}>{x.instrument} · {date(x.start_time_ms)} ～ {date(x.end_time_ms)} · {pct(x.excess,"")} / {pct(x.drawdown)}</div>)}</details></td>
 {keys.map(k=><td key={k}>{pct(m[k],k==="risk"||k==="wins"?"%":"")}</td>)}<td>{paired?pct(paired.score,""):"—"}</td></tr>
 })}</tbody></table></div>
 </fieldset>
}
