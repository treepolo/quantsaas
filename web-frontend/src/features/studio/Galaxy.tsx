import {useMemo,useState,useEffect} from "react"
import {date,type Detail} from "./types"

export function comparisons(data:Detail["results"],instrument:string,through?:string){
 const selected=data.find(d=>d.instrument===instrument)
 if(!selected?.result?.points?.length)return
 const group=[selected,...data.filter(d=>d!==selected&&d.result?.points?.length)].slice(0,3)
 const maps=group.map(d=>new Map(d.result.points.map(p=>[date(p.time),p])))
 const common=Array.from(maps[0].keys()).filter(t=>maps.every(m=>m.has(t)))
 if(common.length<2)return
 const start=common[0],end=common.filter(t=>!through||t.slice(0,4)<=through).at(-1)!
 if(!end||end===start)return
 const dates=common.filter((t,i)=>t<=end&&(t===start||t===end||t.slice(0,4)!==common[i+1]?.slice(0,4)))
 const base=maps.map(m=>dates.map(d=>m.get(d)!.benchmark))
 if(base.some(v=>v.some(x=>!(x>0))))return
 const value=100*maps[0].get(end)!.equity/(start===date(selected.result.points[0].time)?base[0][0]:maps[0].get(start)!.equity)
 if(!Number.isFinite(value))return
 const mixes:{weights:number[],wealth:number}[]=[]
 function generate(weights:number[],remaining:number){
  if(weights.length+1<group.length){
   for(let i=0;i<=remaining;i+=5)generate([...weights,i],remaining-i)
   return
  }
  const w=[...weights,remaining]
  let wealth=100
  for(let i=1;i<dates.length;i++)wealth*=w.reduce((sum,x,j)=>sum+x/100*base[j][i]/base[j][i-1],0)
  mixes.push({weights:w,wealth})
 }
 generate([],100)
 return {dates,start,end,value,mixes,names:group.map(d=>d.instrument),benchmarks:base.map(v=>100*v.at(-1)!/v[0])}
}
export function Galaxy({data,instrument,name}:{data?:Detail,instrument:string,name:(s:string)=>string}){
 const [through,until]=useState(""),[play,motion]=useState(false)
 const latest=useMemo(()=>comparisons(data?.results??[],instrument),[data,instrument])
 const years=latest?.dates.slice(1).map(t=>t.slice(0,4))??[]
 const a=useMemo(()=>through?comparisons(data?.results??[],instrument,through):latest,[latest,through])
 useEffect(()=>{
 if(!play)return
 const next=years[years.indexOf(through)+1]
 const id=window.setTimeout(()=>next?until(next):motion(false),1100)
 return ()=>window.clearTimeout(id)
 },[play,through,latest])
 useEffect(()=>{until("");motion(false)},[latest])
 const [open,toggle]=useState(true),[full,expand]=useState(false)
 const max=Math.max(100,a?.value??0,...a?.mixes.map(m=>m.wealth)??[])
 const radius=(v:number)=>45+148*Math.sqrt(Math.max(0,v/max))
 return <section className={"st-sky "+(full?"st-large":"")}>
 <div className="st-row"><strong>少數人的世界</strong><span style={{flex:1}}/>
 {open&&<button onClick={()=>expand(!full)}>{full?"縮小":"放大"}</button>}
 <button onClick={()=>{toggle(!open);expand(false)}}>{open?"收合":"展開"}</button></div>
 {open&&<div className="st-orbit"><div>
 {a?<><small>{a.start}　—　{a.end}　·　共同期間累積資產</small>
 <h2>{name(instrument)}<br/><em>領先 {a.mixes.filter(m=>m.wealth<a.value-1e-8).length} / {a.mixes.length} 組配置</em></h2>
 <strong>每 100 元 → {a.value.toFixed(2)}</strong>
 <p>{a.names.map((n,i)=><span key={n}>{name(n)}　{a.benchmarks[i].toFixed(2)}　</span>)}</p>
 <details><summary>配置依據</summary>以選中標的及同批其餘前兩個標的的 1 倍持有為基礎，在共同日期以 5% 級距組合，每年最後一個共同交易日再平衡，不另計換手成本。半徑愈大代表期末資產愈多。金色為目前選點，同期比較不代表實盤排名。</details>
 </>:<><h2>跨市場研究<br/><em>等待可比較的軌跡</em></h2><p>{data?"未取得同期間的有效資料":"選擇實測點後，顯示與同期持有配置的差異。"}</p></>}
 </div><svg viewBox="-280 -218 560 436" role="img" aria-label="同期配置的期末資產分布">
 <defs>
 <radialGradient id="st-blue"><stop stopColor="#85ccff" stopOpacity=".22"/><stop offset="1" stopColor="#008fff" stopOpacity="0"/></radialGradient>
 <radialGradient id="st-sun"><stop stopColor="#fff"/><stop offset=".24" stopColor="#ffdd85"/><stop offset="1" stopColor="#ffba51" stopOpacity="0"/></radialGradient></defs>
 <circle r={224} fill="url(#st-blue)"/>
 <g aria-hidden="true">{Array.from({length:160},(_,i)=><circle key={i} cx={274*Math.sin(i*135)} cy={210*Math.cos(i*11)} fill="#b4efff" opacity={.12+(i%5)*.09} r={i%21===0?1.5:.55}/>)}</g>
 {[40,64,88,112,136,160,184,208].map(r=><circle key={r} r={r} fill="none" stroke="#376586" strokeDasharray={r%16?"2 5":"none"} opacity=".55"/>)}
 <g aria-hidden="true" className="st-spin">
 {Array.from({length:24},(_,i)=><ellipse key={i} transform={"rotate("+i*7.5+")"} rx={39} ry={14} stroke="#ffda79" opacity=".55" fill="none" strokeWidth=".65"/>)}
 {Array.from({length:14},(_,i)=><ellipse key={i} rx={43+i*7} ry={24+i*4} transform={"rotate("+i*14+")"} stroke="#9edbff" opacity=".19" strokeDasharray="1 4" fill="none"/>)}
 </g><circle r="65" fill="url(#st-sun)"/>
 {a&&<circle r={radius(a.value)} fill="none" stroke="#f5d193" strokeWidth=".8" opacity=".65"/>}
 {a?.mixes.map((v,i)=><circle key={i} transform={"rotate("+i*137.508+")"} cx={radius(v.wealth)} r={v.weights.includes(100)?0:2.6} fill="#abebff" style={{filter:"drop-shadow(0 0 5px #26baff)"}}><title>{v.weights.map((w,j)=>name(a.names[j])+" "+w+"%").join(" · ")+" → "+v.wealth.toFixed(2)}</title></circle>)}
 {a?.benchmarks.map((v,i)=>{
 const theta=[.68,-.68,2.48][i],x=Math.cos(theta)*radius(v),y=Math.sin(theta)*radius(v),d=x<0?-1:1
 const labelX=262*d,labelY=y<0?-166:166
 return <g key={i}><path d={"M"+x+" "+y+" L"+labelX+" "+labelY} stroke="#6eaec3" strokeWidth=".8"/>
 <circle cx={x} cy={y} fill="#ccf3ff" r="4" style={{filter:"drop-shadow(0 0 7px #15acff)"}}/>
 <path d={"M"+(x-13)+" "+y+"h26 M"+x+" "+(y-13)+"v26"} stroke="#edfcff" strokeWidth="1"/>
 <text textAnchor={d===1?"end":"start"} x={labelX} y={labelY-9} fill="#94e9ff" fontSize="13">{name(a.names[i]).slice(0,14)}</text>
 <text textAnchor={d===1?"end":"start"} x={labelX} y={labelY+19} fill="#fff" fontSize="15">{v.toFixed(2)}</text></g>
 })}
 {a&&<g transform={"translate("+radius(a.value)*-.84+","+radius(a.value)*-.54+")"}><circle r="28" fill="url(#st-sun)"/><path d="M-30 0H30 M0 -30V30" stroke="#fff"/><text x="-5" y="-30" textAnchor="middle" fill="#ffe6a3" fontSize="18">{a.value.toFixed(2)}</text></g>}
 </svg></div>}
 {open&&years.length>1&&<div className="st-row st-timeline"><button onClick={()=>{if(!play&&through===years.at(-1))until("");motion(!play)}}>{play?"暫停":"逐年播放"}</button><select aria-label="回測至" value={through||years.at(-1)} onChange={e=>{motion(false);until(e.target.value)}}>{years.map(y=><option key={y}>{y}</option>)}</select></div>}
 </section>
}
