import type {Batch,Detail,Job,Sample} from "./types"

export function csv(rows:unknown[][]){
 return "\uFEFF"+rows.map(row=>row.map(value=>{
  const raw=String(value??"")
  const safe=typeof value==="string"&&/^\s*[=+@-]/.test(raw)?"'"+raw:raw
  return '"'+safe.replaceAll('"','""')+'"'
 }).join(",")).join("\r\n")
}
export function download(name:string,content:string){
 const file=new Blob([content],{type:name.endsWith(".csv")?"text/csv;charset=utf-8":"application/json"})
 const url=URL.createObjectURL(file)
 const link=document.createElement("a")
 link.href=url;link.download=name;link.click()
 setTimeout(()=>URL.revokeObjectURL(url),1000)
}
export function Export({job,batch,selected,detail}:{job:Job,batch?:Batch,selected?:Sample,detail?:Detail}){
 const base="研究-"+(batch?.id?.slice(0,12)??job.kind)
 return <div className="st-row">
 <button onClick={()=>download(base+"-設定.json",JSON.stringify(job,null,2))}>設定 JSON</button>
 {batch&&<>
 <button onClick={()=>download(base+"-成果.json",JSON.stringify({request:job,batch}))}>成果 JSON</button>
 <button onClick={()=>download(base+"-成果.csv",csv([
 ["研究識別","行情識別","計分版本","組合索引","標的","起始毫秒","結束毫秒",job.holdout||job.joint?.cutoff?"訓練期超額年化比率":"全期超額年化比率","策略年化比率","最大回撤比率","期末財富","前緣","錯誤",...(job.joint?["同倍數持有超額","另一期間超額","另一期間回撤","另一期間錯誤"]:[]),...job.axes.map(a=>a.path)],
 ...batch.points.map(p=>[batch.id,batch.market_hash,batch.historical?"歷史":"排除暖機",p.index,p.instrument,p.start_time_ms,p.end_time_ms,...(p.error?[null,null,null,null,null]:[p.excess,p.annual,p.drawdown,p.wealth,p.pareto]),p.error,...(job.joint?[p.leveraged,p.other?.error?null:p.other?.excess,p.other?.error?null:p.other?.drawdown,p.other?.error]:[]),...p.values??[]])
 ]))}>成果 CSV</button></>}
 {detail&&selected&&<>
 <button onClick={()=>download(base+"-選點.json",JSON.stringify({request:job,digest:batch?.id,selected,detail}))}>選點 JSON</button>
 <button onClick={()=>download(base+"-選點.csv",csv([
 ["標的","時間秒","全期資產","全期基準","曝險","事件","價格","費用","原曝險","新曝險"],
 ...detail.results.flatMap(d=>{
  const groups=new Map<number,typeof d.result.events>()
  for(const e of d.result.events??[])groups.set(e.time,[...groups.get(e.time)??[],e])
  return d.result.points.flatMap(p=>(groups.get(p.time)??[undefined]).map(e=>[d.instrument,p.time,p.equity,p.benchmark,p.exposure,e?.reason,e?.price,e?.fee,e?.from,e?.to]))
 })
 ]))}>選點 CSV</button></>}
 </div>
}
