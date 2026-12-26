import {Sleeves} from "./Sleeves"
import {choices,expand,paired,axesFor,cond,engine,factor,label,labels,model,type Cond,type Input,type Job,type Plan} from "./types"
export function pick(title:string,value:string,options:Record<string,string>,on:(s:string)=>void){
 return <label>{title}<select value={value} onChange={e=>on(e.target.value)}>{Object.entries(options).map(([v,s])=><option key={v} value={v}>{s}</option>)}</select></label>
}
export function num(title:string,n:number,on:(n:number)=>void,min=0,step="any"){
 return <label>{title}<input type="number" step={step} min={min} value={n} onChange={e=>on(+e.target.value)}/></label>
}
const series={box:"箱體",efficiency:"效率",close:"收盤",open:"開盤",high:"最高",low:"最低",volume:"成交量",ibs:"IBS",value:"常數",ema:"EMA",sma:"SMA",rsi:"RSI",roc:"ROC",atr:"ATR",volatility:"波動率",downside:"下行波動",highest:"區間高",lowest:"區間低"}
function field(x:Input,set:(i:Input)=>void){
 return <span className="st-inline">{pick("指標",x.kind,series,kind=>set({kind,...(kind==="value"?{value:0}:!["open","high","low","close","volume","ibs"].includes(kind)?{period:20}:{})}))}
 {x.kind==="value"?num("值",x.value??0,value=>set({...x,value}),-1e12):<>
 {x.period!==undefined&&num("週期",x.period,period=>set({...x,period}),1,"1")}
 {num("倍率",x.scale??1,scale=>set({...x,scale}),-1e12)}
 {num("延遲",x.lag??0,lag=>set({...x,lag}),0,"1")}</>}</span>
}
function rule(c:Cond,set:(v:Cond)=>void):React.ReactNode{
 const children=c.all??c.any
 if(!children)return <div className="st-row">{field(c.left!,left=>set({...c,left}))}
 {pick("關係",c.op!,{">":">","<":"<",">=":"≥","<=":"≤","==":"=","!=":"≠",crossUp:"上穿",crossDown:"下穿"},op=>set({...c,op}))}
 {field(c.right!,right=>set({...c,right}))}
 {num("連續",c.consecutive??1,consecutive=>set({...c,consecutive}),1,"1")}
 <label><input type="checkbox" checked={!!c.first} onChange={e=>set({...c,first:e.target.checked})}/>首次成立</label>
 <button onClick={()=>set({all:[c,cond()]})}>＋條件</button></div>
 const replace=(items:Cond[],weights=c.weights)=>set(items.length===1?items[0]:c.all?{all:items}:{any:items,weights,threshold:c.threshold})
 return <fieldset><div className="st-row">{pick("組合",c.all?"all":c.weights?"score":"any",{all:"且",any:"或",score:"加權"},k=>set(k==="score"?{any:children,weights:children.map(()=>1),threshold:1}:{[k]:children}))}
 {c.weights&&num("門檻",c.threshold!,threshold=>set({...c,threshold}))}
 <button onClick={()=>replace([...children,cond()],c.weights&&[...c.weights,1])}>＋條件</button></div>
 {children.map((item,i)=><div className="st-row" key={i}>{rule(item,v=>replace(children.map((old,j)=>i===j?v:old)))}
 {c.weights&&num("權重",c.weights[i],w=>set({...c,weights:c.weights!.map((old,j)=>i===j?w:old)}))}
 <button onClick={()=>replace(children.filter((_,j)=>i!==j),c.weights?.filter((_,j)=>i!==j))}>移除</button></div>)}</fieldset>
}
export function Editor({job,set}:{job:Job,set:(value:Job)=>void}){
 const p=structuredClone(job.plan),b=p.behavior
 const scope=job.kind==="dynamic"||job.kind==="behavior"?"strategy":job.kind
 const paths=axesFor(p).map(a=>a.path)
 const update=(change:()=>void)=>{
  change()
  const legal=[...axesFor(p),...choices(p)].map(a=>a.path)
  const axes:Job["axes"]=job.axes.filter(a=>legal.includes(a.path)).map(a=>({...a,links:a.links?.filter(l=>legal.includes(l))}))
  for(const path of legal)if(!paths.includes(path)&&axesFor(p).some(a=>a.path===path)&&job.mode!=="backtest")axes.push({path,values:[]})
  set({...job,plan:p,axes})
 }
 const combo={and:"且",or:"或"}
 return <>
 <h3>邏輯</h3>
 {p.models.map((m,i)=><fieldset key={i}>
 <div className="st-row"><strong>模型 {i+1}</strong>
 {m.engines.length>1&&pick("協作",m.mode,{...combo,equal:"等權分配",majority:"多數決",fixed:"固定分配",dynamic:"動態分配"},s=>update(()=>m.mode=s))}
 {scope==="strategy"&&<button onClick={()=>update(()=>{m.when=m.when?undefined:cond();p.gap??="flat"})}>{m.when?"移除調度":"＋調度條件"}</button>}
 {p.models.length>1&&<button disabled={!!p.sleeves?.length} onClick={()=>update(()=>{p.models.splice(i,1);p.sizing?.splice(i,1)})}>移除模型</button>}</div>
 {p.overlap==="weighted"&&num("模型權重",m.weight??0,v=>update(()=>m.weight=v))}{m.when&&rule(m.when,c=>update(()=>m.when=c))}
 {m.engines.length>1&&<details><summary>引擎分組與否決</summary>
 {(["veto","exempt"] as const).map(k=><div key={k} className="st-row">{k==="veto"?"否決":"豁免"}
 {m.engines.map((_,j)=><label key={j}><input type="checkbox" checked={!!m[k]?.includes(j)} onChange={ev=>update(()=>m[k]=ev.target.checked?[...m[k]??[],j]:m[k]?.filter(n=>n!==j))}/>引擎 {j+1}</label>)}</div>)}
 {m.groups?.map((group,n)=><div key={n} className="st-row">第 {n+1} 組
 {m.engines.map((_,j)=><label key={j}><input type="checkbox" checked={group.includes(j)} onChange={ev=>update(()=>m.groups![n]=ev.target.checked?[...group,j]:group.filter(x=>x!==j))}/>引擎 {j+1}</label>)}
 <button onClick={()=>update(()=>m.groups!.splice(n,1))}>移除群組</button></div>)}
 {m.mode==="equal"&&!p.sizing&&<button onClick={()=>update(()=>m.groups=[...m.groups??[],[]])}>＋等權群組</button>}</details>}
 {m.engines.map((e,j)=><fieldset key={j}>
 <div className="st-row"><strong>引擎 {j+1}</strong>
 {!e.scores&&scope!=="factor"&&<button onClick={()=>update(()=>{
 if(!confirm("替換此引擎的全部進退規則？"))return
 if(e.transitions?.length)Object.assign(e,engine(),{transitions:undefined})
 else Object.assign(e,{entryMode:"",exitMode:"",factors:[],transitions:[{from:0,to:1,when:cond()},{from:1,to:0,when:cond("<")}]})
 })}>{e.transitions?.length?"改用因子":"改用事件序列"}</button>}
 {e.scores&&<details open><summary>加權訊號與解除規則</summary><div className="st-row">
 {Object.entries(e.scores).map(([k,v])=><span key={k}>{scoreControl(k,v,value=>update(()=>{e.scores![k]=value}))}</span>)}</div></details>}
 {e.factors?.length>1&&<>{pick("進場",e.entryMode,combo,s=>update(()=>e.entryMode=s))}{pick("出場",e.exitMode,combo,s=>update(()=>e.exitMode=s))}</>}
 {m.engines.length>1&&<>{["fixed","dynamic"].includes(m.mode)&&num("權重",e.weight??0,n=>update(()=>e.weight=n))}
 {m.engines.slice(0,j).map((_,k)=><label key={k}><input type="checkbox" checked={!!e.blockedBy?.includes(k)} onChange={event=>update(()=>e.blockedBy=event.target.checked?[...e.blockedBy??[],k]:e.blockedBy?.filter(n=>n!==k))}/>引擎 {k+1} 啟用時停用</label>)}
 <button disabled={!!(p.sleeves?.length||m.groups?.length||m.veto?.length||m.exempt?.length)} onClick={()=>update(()=>{m.engines.splice(j,1);p.sizing?.[i].splice(j,1);m.engines.forEach(x=>x.blockedBy=x.blockedBy?.filter(n=>n!==j).map(n=>n>j?n-1:n))})}>移除引擎</button></>}</div>
 {e.transitions?.map((tr,n)=><div key={n} className="st-factor">
 <div className="st-row">事件 {n+1}　{num("起始狀態",tr.from,x=>update(()=>tr.from=x),0,"1")}{num("目標狀態",tr.to,x=>update(()=>tr.to=x),0,"1")}
 {num("最少根數",tr.minBars??0,x=>update(()=>tr.minBars=x),0,"1")}{num("冷卻",tr.cooldown??0,x=>update(()=>tr.cooldown=x),0,"1")}
 <label><input type="checkbox" checked={!!tr.continue} onChange={ev=>update(()=>tr.continue=ev.target.checked)}/>同根繼續</label>
 <button onClick={()=>update(()=>tr.reset=tr.reset?undefined:cond())}>{tr.reset?"移除重設":"＋重設條件"}</button>
 {e.transitions!.length>1&&<button onClick={()=>update(()=>e.transitions!.splice(n,1))}>移除</button>}</div>
 {rule(tr.when,c=>update(()=>tr.when=c))}
 {tr.reset&&<>重設 {rule(tr.reset,c=>update(()=>tr.reset=c))}</>}</div>)}
 {!!e.transitions?.length&&<button onClick={()=>update(()=>e.transitions!.push({from:0,to:1,when:cond()}))}>＋事件</button>}
 {e.factors?.map((f,k)=><div key={k} className="st-factor">
 <div className="st-row">因子 {k+1}　進場 {rule(f.entry,c=>update(()=>f.entry=c))}</div>
 <div className="st-row">因子 {k+1}　出場 {rule(f.exit,c=>update(()=>f.exit=c))}
 {e.factors?.length>1&&<button onClick={()=>update(()=>e.factors.splice(k,1))}>移除因子</button>}</div></div>)}
 {scope!=="factor"&&!e.transitions?.length&&!e.scores&&<button onClick={()=>update(()=>e.factors.push(factor()))}>＋因子</button>}</fieldset>)}
 {["strategy","model"].includes(scope)&&<button onClick={()=>update(()=>{m.engines.push(engine());p.sizing?.[i].push({allocation:1})})}>＋引擎</button>}</fieldset>)}
 <div className="st-row">{scope==="strategy"&&<button onClick={()=>update(()=>{p.models.push({...model(),when:cond()});p.sizing?.push([{allocation:1}]);p.gap??="flat";p.overlap??="first"})}>＋模型</button>}
 {(p.models.length>1||p.models[0].when)&&<>{pick("缺口",p.gap!,{flat:"空手",hold:"維持"},s=>update(()=>p.gap=s))}
 {pick("重疊",p.overlap!,{first:"順序優先",equal:"共同分配",weighted:"權重分配"},s=>update(()=>p.overlap=s))}</>}</div>
 <h3>行為</h3>
 <Sleeves p={p} update={update}/>
 {!p.sleeves?.length&&<>
 {p.full&&<div className="st-row"><strong>全額成交</strong>
 {Object.entries(p.full).map(([k,v])=><span key={k}>{num(scoreNames[k]??k,v,n=>update(()=>{p.full![k]=n}))}</span>)}</div>}<div className="st-row">
 {pick("方向",b.direction??"long",{long:"做多",short:"做空"},s=>update(()=>b.direction=s))}
 {num("每日倍數",b.leverage,n=>update(()=>b.leverage=n))}
 {num("倉位 %",b.allocation*100,n=>update(()=>b.allocation=n/100))}
 {!p.full&&(["stopLoss","takeProfit","trailing"] as const).map(k=><span key={k}><label><input type="checkbox" checked={!!b[k]} onChange={e=>update(()=>{b[k]=e.target.checked?.1:undefined;b.cooldown??=1;b.resume??="event";b.path??="conservative"})}/>{labels[k]}</label>
 {!!b[k]&&num("%",b[k]!*100,n=>update(()=>b[k]=n/100))}</span>)}
 {!!(b.stopLoss||b.takeProfit||b.trailing)&&<>
 {num("冷卻根數",b.cooldown??1,n=>update(()=>b.cooldown=n),1,"1")}
 {pick("恢復",b.resume!,{event:"下次訊號",state:"當前狀態"},s=>update(()=>b.resume=s))}
 {pick("同根觸發",b.path!,{conservative:"保守",optimistic:"樂觀"},s=>update(()=>b.path=s))}</>}</div>
 </>}
 <details><summary>分組倉位與共同限制</summary>
 <div className="st-row"><button onClick={()=>update(()=>p.sizing=p.sizing?undefined:p.models.map(m=>m.engines.map(()=>({allocation:1}))))}>{p.sizing?"取消分組":"分組設定"}</button>
 <label><input type="checkbox" checked={p.commonCap!=null} onChange={ev=>update(()=>p.commonCap=ev.target.checked?1:undefined)}/>共同上限</label>
 {p.commonCap!=null&&num("%",100*p.commonCap,n=>update(()=>p.commonCap=n/100))}</div>
 {p.sizing?.map((row,i)=>row.map((s,j)=><div key={i+"."+j} className="st-row">模型 {i+1} · 引擎 {j+1}
 {num("倉位 %",100*s.allocation,n=>update(()=>s.allocation=n/100))}
 <label><input type="checkbox" checked={s.cap!=null} onChange={ev=>update(()=>s.cap=ev.target.checked?1:undefined)}/>上限</label>
 {s.cap!=null&&num("%",100*s.cap,n=>update(()=>s.cap=n/100))}</div>))}</details>
 <details><summary>每日重設商品與再平衡</summary>
 <div className="st-row"><label><input type="checkbox" checked={!!p.product} onChange={ev=>update(()=>p.product=ev.target.checked?{floor:0.01,base:100,dividend:0,drag:0}:undefined)}/>指定淨值下限</label>
 {p.product&&(["base","floor","dividend","drag"] as const).map((k,i)=><span key={k}>{num(["起始淨值","下限","年度股息率","年度耗損率"][i],p.product![k],n=>update(()=>p.product![k]=n))}</span>)}</div>
 <div className="st-row"><label><input type="checkbox" checked={!!p.balance} onChange={ev=>update(()=>p.balance=ev.target.checked?{deadband:0,volWindow:20,volTarget:0,volGate:0,minCap:0}:undefined)}/>再平衡設定</label>
 {p.balance&&(["deadband","volWindow","volTarget","volGate","minCap"] as const).map((k,i)=><span key={k}>{num(["容許偏離","波動窗口","波動目標","波動門檻","最低配置"][i],p.balance![k],n=>update(()=>p.balance![k]=n))}</span>)}</div></details>
 <h3>環境</h3><div className="st-row">
 {num("暖機根數",p.warmup??0,n=>update(()=>p.warmup=n),0,"1")}
 <label><input type="checkbox" checked={!!p.trace} onChange={ev=>update(()=>p.trace=ev.target.checked)}/>保留狀態轉移</label>
 {num("本金",p.initial??100,n=>update(()=>p.initial=n))}
 {num("費率 %",(p.feeRate??0)*100,n=>update(()=>p.feeRate=n/100))}
 {num("滑價 %",(p.slippage??0)*100,n=>update(()=>p.slippage=n/100))}
 {pick("期末",p.end??"mark",{mark:"按市值",settle:"結算",liquidate:"平倉"},s=>update(()=>p.end=s))}
 {pick("成交",p.execution??"nextOpen",{nextOpen:"次日開盤",close:"當日收盤"},s=>update(()=>p.execution=s))}</div>
 {job.kind==="dynamic"&&<><h3>市場狀態</h3>
 {p.observers?.map((o,i)=><fieldset key={i}>狀態 {i+1} {rule(o,c=>update(()=>p.observers![i]=c))}
 <button onClick={()=>update(()=>p.observers!.splice(i,1))}>移除狀態</button></fieldset>)}
 <button onClick={()=>update(()=>p.observers=[...p.observers??[],cond()])}>＋觀察條件</button></>}
 {job.mode!=="backtest"&&<><h3>操縱變因</h3>
 <details><summary>跨層共同搜尋</summary>
 <div className="st-row"><button onClick={()=>set(expand(job))}>開放全部適用變因</button>
 <button onClick={()=>set(paired(job))}>重設為進出指標與週期連動</button>
 <button onClick={()=>set({...job,axes:[]})}>全部固定</button></div>
 {choices(p).map(a=>{
 const current=job.axes.find(x=>x.path===a.path)
 const linked=job.axes.find(x=>x.links?.includes(a.path))
 if(linked)return <div key={a.path}>{label(a.path)} · 連動 {label(linked.path)} <button onClick={()=>set({...job,axes:job.axes.map(x=>x===linked?{...x,links:x.links?.filter(p=>p!==a.path)}:x)})}>解除</button></div>
 const change=(values:typeof a.values)=>set({...job,axes:[...job.axes.filter(x=>x.path!==a.path),...values.length?[{...current??a,values}]:[]]})
 return <div key={a.path} className="st-row"><label><input type="checkbox" checked={!!current} onChange={()=>change(current?[]:a.values)}/>{label(a.path)}</label>
 {current&&!a.path.endsWith(".include")&&a.values.map(v=><label key={v}><input type="checkbox" checked={current.values.includes(v)} onChange={e=>change(e.target.checked?[...current.values,v]:current.values.filter(x=>x!==v))}/>{labels[v]??v}</label>)}</div>
 })}
 </details>
 {paths.map(path=>{
 const axis=job.axes.find(a=>a.path===path),linked=job.axes.find(a=>a.links?.includes(path))
 const options:Record<string,string>={auto:"自動搜尋",fixed:"固定",custom:"自訂搜尋"}
 for(const a of job.axes)if(a.path!==path&&a.path.split(".").at(-1)===path.split(".").at(-1))options[a.path]="連動 "+label(a.path)
 return <div key={path} className="st-row">
 {pick(label(path),linked?.path??(axis?axis.values.length?"custom":"auto":"fixed"),options,key=>{
 const axes:Job["axes"]=job.axes.filter(a=>a!==axis).map(a=>({...a,links:a.links?.filter(l=>l!==path)}))
 if(key==="auto"||key==="custom")axes.push({path,values:key==="custom"?[path.split(".").reduce((obj,k)=>obj[k],p as any)]:[]})
 else if(key!=="fixed"){const target=axes.find(a=>a.path===key)!;target.links=[...target.links??[],path]}
 set({...job,axes})
 })}
 {!!axis?.values.length&&<label>逗號分隔<input key={axis.values.join(",")} defaultValue={axis.values.join(",")} onBlur={e=>set({...job,axes:job.axes.map(a=>a===axis?{...a,values:e.target.value.split(/[,，]/).map(x=>x.trim()).filter(Boolean).map(x=>isNaN(+x)?x:+x)}:a)})}/></label>}
 </div>})}</>}
 </>
}

const scoreNames:Record<string,string>={
 reversal:"反轉",trend:"趨勢",short:"允許放空",filter:"長線過濾",fast:"快線",mid:"中線",slow:"慢線",rsiPeriod:"RSI 週期",rsiLow:"RSI 超賣",rsiHigh:"RSI 超買",macdFast:"MACD 快線",macdSlow:"MACD 慢線",signal:"訊號線",stochastic:"KDJ 週期",kLow:"K 低",kHigh:"K 高",band:"通道週期",width:"通道寬度",bias:"乖離門檻",divergence:"背離回看",maWeight:"均線權重",rsiWeight:"RSI 權重",bandWeight:"通道權重",kWeight:"KDJ 權重",macdWeight:"MACD 權重",divWeight:"背離權重",reversalMin:"反轉門檻",trendMin:"趨勢門檻",interval:"訊號冷卻",slope:"斜率",lag:"斜率回看",confirm:"確認根數",exit:"多方出場",cover:"空方回補",atrPeriod:"ATR 週期",atrMultiple:"ATR 倍數",stopLoss:"停損比例",takeProfit:"停利比例",trailing:"移動停損比例"
}
function scoreControl(k:string,v:number|string|boolean,set:(value:number|string|boolean)=>void){
 const title=scoreNames[k]??k
 if(typeof v==="number")return num(title,v,set)
 if(typeof v==="boolean")return <label><input type="checkbox" checked={v} onChange={ev=>set(ev.target.checked)}/>{title}</label>
 if(k==="slope")return pick(title,v,{none:"不限制",fast:"快線",mid:"中線",slow:"慢線",fast_slow:"快慢線"},set)
 return pick(title,v,{fast_mid:"快中線",fast_slow:"快慢線",mid_slow:"中慢線",close_slow:"收盤與慢線"},set)
}
