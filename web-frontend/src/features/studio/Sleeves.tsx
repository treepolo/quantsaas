import {useState} from "react"
import {date,type Plan,type Result} from "./types"
import {pick,num} from "./Editor"

export function Sleeves({p,update}:{p:Plan,update:(fn:()=>void)=>void}){
 if(p.full||p.inverse||p.models.some(m=>m.engines.some(e=>e.scores)))return null
 const groups=p.sleeves??[]
 function enable(){
  if(groups.length){
   const b=groups[0].behavior
   if(!confirm("回到單組行為，沿用第一組設定？"))return
   p.behavior={...b};delete p.sleeves;delete p.capitalMode;delete p.reserve;delete p.handoff;delete p.handoffPower;delete p.handoffBars;delete p.conflict
  }else{
   p.sleeves=p.models.map((_,model)=>({model,weight:1,behavior:{...p.behavior}}))
   p.behavior={direction:"long",leverage:1,allocation:1}
   p.capitalMode="dynamic";p.reserve=0;p.handoff="keep";p.handoffBars=0;p.handoffPower=0
  }
 }
 return <>
 <div className="st-row"><button aria-pressed={!!groups.length} disabled={!groups.length&&!!(p.sizing||p.balance||p.product)} onClick={()=>update(enable)}>{groups.length?"回到單組行為":"使用多組行為"}</button>
 {!!groups.length&&<>
 {pick("資金分配",p.capitalMode??"dynamic",{dynamic:"動態分配",fixed:"固定比例"},v=>update(()=>p.capitalMode=v))}
 {num("保留現金 %",(p.reserve??0)*100,n=>update(()=>p.reserve=n/100))}
 {pick("多空衝突",p.conflict??"",{"":"未指定",independent:"獨立持有",net:"抵銷",long:"做多優先",short:"做空優先",priority:"依組別順序",flat:"空手",hold:"維持"},v=>update(()=>p.conflict=v||undefined))}
 {pick("交接",p.handoff??"keep",{keep:"沿用參考點",reset:"重設參考點",untilExit:"直到退出"},v=>update(()=>{p.handoff=v;if(v==="untilExit"){p.handoffBars=0;p.handoffPower=0}}))}
 {p.handoff!=="untilExit"&&num("交接根數",p.handoffBars??0,n=>update(()=>{p.handoffBars=n;p.handoffPower=n?(p.handoffPower||1):0}),0,"1")}
 {!!p.handoffBars&&num("交接曲線指數",p.handoffPower??1,n=>update(()=>p.handoffPower=n))}
 {num("共同倉位 %",p.behavior.allocation*100,n=>update(()=>p.behavior.allocation=n/100))}
 {(["stopLoss","takeProfit","trailing"] as const).map((k,i)=><span key={k}>{num(["共同停損 %","共同停利 %","共同移動停損 %"][i],(p.behavior[k]??0)*100,n=>update(()=>{p.behavior[k]=n/100;p.behavior.cooldown??=1;p.behavior.resume??="event";p.behavior.path??="conservative"}))}</span>)}
 {!!(p.behavior.stopLoss||p.behavior.takeProfit||p.behavior.trailing)&&<>
 {num("共同冷卻根數",p.behavior.cooldown??1,n=>update(()=>p.behavior.cooldown=n),1,"1")}
 {pick("共同恢復",p.behavior.resume??"event",{state:"跟隨狀態",event:"等待新事件"},v=>update(()=>p.behavior.resume=v))}
 {pick("同根觸發",p.behavior.path??"conservative",{conservative:"保守",optimistic:"樂觀"},v=>update(()=>p.behavior.path=v))}
 </>}
 </>}</div>
 {groups.map((g,i)=>{
 const b=g.behavior
 return <fieldset key={i}><div className="st-row"><strong>行為 {i+1}</strong>
 {pick("模型",String(g.model),Object.fromEntries(p.models.map((_,j)=>[j,"模型 "+(j+1)])),v=>update(()=>{g.model=Number(v);delete g.engine}))}
 {pick("來源",g.engine==null?"":String(g.engine),{"":"整個模型",...Object.fromEntries(p.models[g.model]?.engines.map((_,j)=>[j,"引擎 "+(j+1)])??[])},v=>update(()=>g.engine=v===""?undefined:Number(v)))}
 {num(p.capitalMode==="fixed"?"資金比例 %":"相對權重",g.weight*(p.capitalMode==="fixed"?100:1),v=>update(()=>g.weight=v/(p.capitalMode==="fixed"?100:1)))}
 {pick("方向",b.direction??"long",{long:"做多",short:"做空"},v=>update(()=>b.direction=v))}
 {num("每日倍數",b.leverage,v=>update(()=>b.leverage=v))}
 {num("倉位 %",b.allocation*100,v=>update(()=>b.allocation=v/100))}
 {(["stopLoss","takeProfit","trailing"] as const).map((k,j)=><span key={k}>{num(["停損 %","停利 %","移動停損 %"][j],100*(b[k]??0),n=>update(()=>{b[k]=n/100;b.cooldown??=1;b.resume??="event";b.path??="conservative"}))}</span>)}
 {!!(b.stopLoss||b.takeProfit||b.trailing)&&<>
 {num("冷卻根數",b.cooldown??1,n=>update(()=>b.cooldown=n),1,"1")}
 {pick("恢復",b.resume??"event",{state:"跟隨狀態",event:"等待新事件"},v=>update(()=>b.resume=v))}
 {pick("同根觸發",b.path??"conservative",{conservative:"保守",optimistic:"樂觀"},v=>update(()=>b.path=v))}
 </>}
 <button onClick={()=>update(()=>groups.push(structuredClone(g)))}>複製行為</button>
 {groups.length>1&&<button onClick={()=>update(()=>groups.splice(i,1))}>移除</button>}
 </div></fieldset>
 })}
 </>
}

export function Ledgers({result}:{result:Result}){
 const [page,go]=useState(0)
 if(!result.ledgers?.length)return null
 const rows=result.ledgers
 return <details><summary>各組資金明細 · {rows.length} 筆</summary>
 <div className="st-row"><button disabled={!page} onClick={()=>go(page-1)}>上一頁</button>{page+1} / {Math.ceil(rows.length/80)}<button disabled={(page+1)*80>=rows.length} onClick={()=>go(page+1)}>下一頁</button></div>
 <div className="st-scroll"><table><thead><tr>{["日期","行為","數量","市值","移交","費用","現金流","成本","參考價","峰值","原因"].map(x=><th key={x}>{x}</th>)}</tr></thead><tbody>
 {rows.slice(page*80,(page+1)*80).map((x,i)=><tr key={i}><td>{date(x.time)}</td><td>{x.sleeve+1}</td>{[x.units,x.value,x.transfer,x.fee,x.cashFlow,x.cost,x.reference,x.peak].map((n,j)=><td key={j}>{n?.toFixed(5)??"—"}</td>)}<td>{x.reason}</td></tr>)}
 </tbody></table></div></details>
}
