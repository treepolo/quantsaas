import {useState} from "react"
import {pick} from "./Editor"
import {type Product,type Plan,type Job} from "./types"

type Part={name:string,model:number,engine?:number,factor?:number}
export function Assemble({job,products,set}:{job:Job,products:Product[],set:(j:Job)=>void}){
 const [id,select]=useState(""),[part,choose]=useState("0"),[at,target]=useState("0")
 const source=products.find(p=>String(p.id)===id)
 const plan=source?.plan
 if(!products.length)return null
 const parts:Part[]=[]
 plan?.models.forEach((m,i)=>{
  const name="模型 "+(i+1)
  if(!["factor","engine","model"].includes(job.kind))parts.push({name,model:i})
  m.engines.forEach((e,j)=>{
   const engine=name+" · 引擎 "+(j+1)
   if(!["factor","engine"].includes(job.kind))parts.push({name:engine,model:i,engine:j})
   if(job.kind!=="factor")e.factors?.forEach((_,k)=>parts.push({name:engine+" · 因子 "+(k+1),model:i,engine:j,factor:k}))
  })
 })
 const selected=parts[+part]
 const slots=job.plan.models.flatMap((m,i)=>selected?.factor!==undefined?
  m.engines.flatMap((e,j)=>e.transitions?.length||e.scores?[]:[{name:"模型 "+(i+1)+" · 引擎 "+(j+1),model:i,engine:j}]):
  [{name:"模型 "+(i+1),model:i,engine:0}])
 function add(){
  if(!plan||!selected)return
  const p:Plan=structuredClone(job.plan),m=structuredClone(plan.models[selected.model]),s=slots[+at]
  if(selected.engine===undefined){
   delete m.when
   p.models.push(m);p.gap??="flat";p.overlap??="first"
   p.sizing?.push(m.engines.map(()=>({allocation:1})))
  }else{
   const e=m.engines[selected.engine]
   if(selected.factor===undefined){
    delete e.blockedBy
    p.models[s.model].engines.push(e)
    p.sizing?.[s.model].push({allocation:1})
   }else p.models[s.model].engines[s.engine].factors.push(e.factors[selected.factor])
  }
  set({...job,plan:p})
 }
 return <details><summary>從成品抽取邏輯或行為</summary><div className="st-row">
 {pick("來源",id,{"":"選擇成品",...Object.fromEntries(products.map(p=>[p.id,p.name+" · "+p.id]))},v=>{select(v);choose("0");target("0")})}
 {plan&&<>
 <button onClick={()=>set({...job,plan:{...job.plan,behavior:structuredClone(plan.behavior)},axes:job.axes.filter(a=>!a.path.startsWith("behavior."))})}>套用固定行為</button>
 {selected&&<>
 {pick("邏輯",part,Object.fromEntries(parts.map((p,i)=>[i,p.name])),v=>{choose(v);target("0")})}
 {selected.engine!==undefined&&pick("加入",at,Object.fromEntries(slots.map((s,i)=>[i,s.name])),target)}
 <button disabled={selected.engine!==undefined&&!slots[+at]} onClick={add}>加入固定邏輯</button>
 <small>保留元件內部規則，外層調度、跨引擎阻擋與行為另設。</small>
 </>}</>}
 </div></details>
}
