import {Link,useLocation,useNavigate} from "react-router-dom"
import {useRouteTabScroll} from "../../shared/lib/keepAlive"
import {studioUrl,readStudioUrl,slot,type RecordRef} from "./navigation"
import {useEffect,useState,useRef} from "react"
import {useQuery} from "@tanstack/react-query"
import {apiFetch} from "../../shared/services/client"
import {resonanceApi} from "../../shared/services/resonance"
import {marketDataApi} from "../../shared/services/marketData"
import {ResearchGroupBar} from "../resonance/ResearchGroupBar"
import {create,date,kinds,label,pct,type Batch,type Detail,type Job,type Kind,type Product,type Sample} from "./types"
import {Export} from "./Export"
import {Contributions,type Breakdown} from "./Contributions"
import {Assemble} from "./Assemble"
import {States,Drift} from "./Analysis"
import {Editor,num,pick} from "./Editor"
import {Ledgers} from "./Sleeves"
import {Matrix,Terrain,Track,Performance,fixedJob,matchesScore} from "./Results"
import {Galaxy} from "./Galaxy"
import {loadResults,type JobPage} from "./jobResults"
import {Environments,Estimate,Ranking,type Preview} from "./Joint"
import "./studio.css"

type Work={preview?:Preview,source?:RecordRef,origin?:string,resultOrigin?:string,limit?:string,draft:Job,request?:Job,batch?:Batch,selected?:Sample,detail?:Detail}
const api="/lab/research/"
const post=<T,>(path:string,payload:unknown,signal?:AbortSignal)=>apiFetch<T>(api+path,{method:"POST",body:JSON.stringify(payload),signal})
const tabs=["操作","成果","覆蓋度","成品庫","研究紀錄"]
const statuses={queued:"排隊中",running:"執行中",paused:"已暫停",completed:"範圍完成",failed:"失敗",batch_done:"單批結束",budget:"已達預算",interrupted:"中斷",sample_limit:"已達取樣上限"}
const active=(t:Task)=>t.status==="running"||t.status==="queued"
type Task={target:number,policy:string,restarts:number,failures:number,updated_at:string,total_exact?:string,id:number,digest:string,request:Job,status:keyof typeof statuses,done:number,total:number,error?:string}
export function Studio(){
 const location=useLocation(),navigate=useNavigate()
 const {kind,tab,testing,source,point}=readStudioUrl(location.search)
 const key=slot(kind,testing)
 const [works,save]=useState<Partial<Record<string,Work>>>({})
 const initial=create(kind)
 const work:Work=works[key]??{draft:testing?fixedJob(initial,initial.plan):initial}
 function go(next:number,target=kind,test=testing){
  const saved=works[slot(target,test)]
  navigate(studioUrl(target,next,test,next===1||next===2?saved?.source:undefined,saved?.selected))
 }
 useRouteTabScroll("/studio",tab===4?"records":key+"-"+tab)
 const {draft:j,request,batch,selected,detail}=work
 const [busy,wait]=useState(false),[msg,notify]=useState(""),[group,selectGroup]=useState(0),[title,setTitle]=useState("")
 const limit=work.limit??""
 const stop=useRef<AbortController>()
 const sources=useQuery({queryKey:["market-chart-sources"],queryFn:marketDataApi.chartSources})
 const groups=useQuery({queryKey:["research-groups"],queryFn:resonanceApi.listResearchGroups})
 const tasks=useQuery({queryKey:["studio-tasks"],enabled:tab===4,queryFn:()=>apiFetch<Task[]>(api+"jobs"),refetchInterval:q=>q.state.data?.some(active)?2500:false})
 const legacy=useQuery({queryKey:["research-legacy"],enabled:tab===3,queryFn:()=>apiFetch<{id:number,name:string,instrument:string,asset:string,plan?:Job["plan"],error?:string}[]>(api+"legacy")})
 const products=useQuery({queryKey:["research-products"],queryFn:()=>apiFetch<Product[]>(api+"products")})
 const markets=new Map(sources.data?.items?.filter(s=>s.interval==="1d"&&s.can_backtest&&!s.version_id).map(s=>[s.instrument.id,s]))
 const name=(id:string)=>markets.get(id)?.display_name??id
 const set=(partial:Partial<Work>)=>save(prev=>({...prev,[key]:{...work,...partial}}))
 function edit(draft:Job){
 if(draft.joint&&draft.instruments!==j.instruments)draft={...draft,joint:{...draft.joint,markets:Object.fromEntries(Object.entries(draft.joint.markets??{}).filter(([k])=>draft.instruments.includes(k)))}}
 set({preview:undefined,draft:draft.start_time_ms===j.start_time_ms?draft:{...draft,plan:{...draft.plan,start:undefined}}})
 }
 function transfer(target:Kind,source?:Job,origin?:string){
  const draft=source?{...source,axes:source.axes??[],kind:target,window:target==="dynamic"?source.window||252:undefined,independent:target==="dynamic"?source.independent:undefined}:{...create(target),instruments:j.instruments}
  const test=draft.mode==="backtest",dest=slot(target,test)
  save(prev=>({...prev,[dest]:{...prev[dest],draft,origin,preview:undefined}}))
  go(0,target,test);notify("")
 }
 async function perform(fn:(s:AbortSignal)=>Promise<void>){
  if(busy)return
  const ac=new AbortController()
  stop.current=ac;wait(true);notify("")
  try{await fn(ac.signal)}catch(e){if(stop.current===ac)notify(ac.signal.aborted?"已停止等待，背景工作請至清單確認。":e instanceof TypeError&&e.message==="Failed to fetch"?"資料傳輸中斷，請確認服務狀態後重新載入。":String(e))}
  finally{if(stop.current===ac){wait(false);stop.current=undefined}}
 }
 const run=(q:Job)=>perform(async signal=>{
  const req=q.mode==="backtest"?{...q,axes:[]}:q
  const result=await post<Batch>("run",{...req,compact:true},signal)
  if(signal.aborted)return
  result.points??=[]
  set({source:undefined,resultOrigin:work.origin,batch:result,selected:undefined,detail:undefined,request:req});navigate(studioUrl(kind,1,testing))
 })
 function queue(q:Job){
  return perform(async signal=>{
   const target=q.mode==="backtest"?"":limit
   if(work.preview){
    if(!target&&work.preview.total>1&&!confirm("未設上限，將持續計算 "+(work.preview.exact||work.preview.total)+" 組。確定執行？"))return
    q={...q,market_hash:work.preview.market_hash}
   }
   if(target&&(!Number.isSafeInteger(+target)||+target<1))throw Error("累計預算請填正整數")
   await post<Task>("jobs?policy=continuous"+(target?"&target="+Number(target):""),q.mode==="backtest"?{...q,axes:[]}:q,signal)
   await tasks.refetch();go(4)
  })
 }
 function control(t:Task,path:string){
  return perform(async signal=>{await post("jobs/"+t.id+"/"+path,{},signal);await tasks.refetch()})
 }
 async function loadPoint(request:Job,batch:Batch,p:Sample,signal:AbortSignal){
  const result=await post<Detail>("point",{...request,index:p.index,digest:batch?.id},signal)
  const score=result.results.find(v=>v.instrument===p.instrument)?.score
  if(result.id!==batch?.id||!score||!matchesScore(p,score))throw Error("保存的績效與重算不符，請核對原始批次")
  return result
 }
 const inspect=(p:Sample)=>perform(async signal=>{
  if(!request||!batch)return
  const detail=await loadPoint(request,batch,p,signal)
  if(signal.aborted)return
  set({detail,selected:p})
  if(work.source)navigate(studioUrl(kind,1,testing,work.source,p),{replace:true})
 })
 const sameRecord=source&&work.source&&source.id===work.source.id&&source.until===work.source.until
 const needsLoad=source&&(!sameRecord||point&&(point.index!==selected?.index||point.instrument!==selected?.instrument))
 const [issue,fail]=useState("")
 useEffect(()=>{
  if(location.pathname!=="/studio")return
  fail("")
  if(!source||!needsLoad)return
  const ac=new AbortController(),signal=ac.signal
  stop.current=ac;wait(true);notify("")
  async function openRecord(ref:RecordRef){
   const path=api+"jobs/"+ref.id
   const t=await apiFetch<Task>(path,{signal})
   if(t.id!==ref.id||t.request.kind!==kind||(t.request.mode==="backtest")!==testing||t.done<ref.until)throw Error("研究紀錄與連結不符")
   const req={...t.request,axes:t.request.axes??[]}
   const result=sameRecord&&batch?batch:await loadResults(t.digest,ref.until,req.instruments.length,
    cursor=>apiFetch<JobPage>(path+"/results?cursor="+cursor+"&until="+ref.until,{signal}),
    cursor=>{if(!signal.aborted)notify("載入成果 "+cursor+" / "+ref.until)})
   const sample=point&&result.points.find(p=>p.index===point.index&&p.instrument===point.instrument&&!p.error)
   if(point&&!sample)throw Error("查無此選點")
   const detail=sample?await loadPoint(req,result,sample,signal):undefined
   if(!signal.aborted)save(prev=>({...prev,[key]:{...prev[key],draft:prev[key]?.draft??req,source:ref,batch:result,request:req,selected:sample,detail}}))
  }
  openRecord(source).catch(e=>{if(stop.current===ac)fail(signal.aborted?"已停止載入":String(e))})
   .finally(()=>{if(stop.current===ac){stop.current=undefined;wait(false);notify("")}})
  return ()=>{if(stop.current===ac){stop.current=undefined;ac.abort();wait(false)}}
 },[location.key,location.pathname])
 const pointUrl=work.source?(p:Sample)=>studioUrl(kind,1,testing,work.source,p):undefined
 const sourceName=work.source?"研究紀錄 #"+work.source.id+" · "+work.source.until+" 組":testing?"前景回測"+(work.resultOrigin?" · 來自 "+work.resultOrigin:""):"前景單批"
 const backtest=()=>selected&&detail&&batch&&request&&(tab===1||tab===2)
  ?transfer(kind,fixedJob(request,detail.plan,batch.market_hash,detail.warm),sourceName+" · "+name(selected.instrument)+" #"+(selected.index+1))
  :request&&batch&&(tab===1||tab===2)
   ?transfer(kind,fixedJob(request,request.plan,batch.market_hash),sourceName)
   :transfer(kind,fixedJob(j,j.plan,j.market_hash),work.origin)

 const instrument=selected?.instrument??""
 const evaluation=detail?.results?.find(v=>v.instrument===instrument)
 const r=evaluation?.result
 const valid=batch?.points.filter(p=>!p.error)??[]
 const activeGroup=groups.data?.items?.find(g=>g.id===group)??groups.data?.items?.find(g=>g.is_default)??groups.data?.items?.[0]
 return <div className="studio">
 <Galaxy data={tab===1&&!needsLoad?detail:undefined} name={name} instrument={instrument}/>
 <div className="st-row"><h1>操縱變因搜尋系統</h1>
 {(Object.keys(kinds) as Kind[]).map(k=><button key={k} disabled={busy} aria-pressed={!testing&&kind===k} onClick={()=>{if(!works[k])transfer(k);else go(works[k]?.batch?1:0,k,false)}}>{kinds[k]}研究</button>)}</div>
 <div className="st-row">{tabs.map((s,i)=>i===4&&!busy?<Link key={s} to={studioUrl(kind,4,testing)} aria-current={tab===4?"page":undefined}>{s}</Link>:<button disabled={busy} key={s} aria-pressed={tab===i} onClick={()=>go(i)}>{s}</button>)}
 {!testing?<button className="st-primary" disabled={busy||!!needsLoad} onClick={backtest}>{(tab===1||tab===2)&&selected?"回測選點":"固定回測"}</button>:
 <button disabled={busy} onClick={()=>go(works[kind]?.batch?1:0,kind,false)}>返回{kinds[kind]}研究</button>}
 {busy&&<button onClick={()=>stop.current?.abort()}>處理中　停止等待</button>}</div>
 <div role="status" className="st-warning">{msg||String(sources.error??groups.error??products.error??"")}</div>
 {needsLoad?<div role="status">{issue||"正在載入研究紀錄…"}{issue&&<button onClick={()=>navigate(location.search,{replace:true})}>重試</button>}</div>:<fieldset disabled={busy} className="st-panel">
 {tab<3&&<div className="st-row">
 {testing&&<strong>{kinds[kind]}固定回測</strong>}
 {tab===0?work.origin&&<span>來自 {work.origin}</span>:batch&&<strong>{sourceName} · {request?.instruments.map(name).join("、")}</strong>}
 </div>}
 {tab===0&&<>
 <div className="st-row">{pick("用途",j.mode,{research:"研究",optimize:"尋優",backtest:"固定回測"},s=>{
  if(s==="backtest")return backtest()
  const base=testing?works[kind]?.draft??{...create(kind),instruments:j.instruments}:j
  transfer(kind,{...base,mode:s as Job["mode"],max_drawdown:undefined})
 })}
 {kind==="dynamic"&&pick("帶入來源","",{"":"選取草稿",...Object.fromEntries(Object.entries(kinds).slice(0,5))},s=>{if(s)transfer(kind,works[s as Kind]?.draft??{...create(s as Kind),instruments:j.instruments})})}
 <button onClick={()=>{const fresh=create(kind);transfer(kind,testing?{...fixedJob(fresh,fresh.plan),instruments:j.instruments}:undefined)}}>重設此草稿</button></div>
 <ResearchGroupBar sources={Array.from(markets.values())} activeGroupId={group} onSelectGroup={selectGroup}/>
 <div className="st-row">
 {activeGroup&&<button onClick={()=>edit({...j,instruments:activeGroup.items?.map(v=>v.instrument_id)??[]})}>套用 {activeGroup.name}</button>}
 {pick("加入市場","",{"":"選取日線",...Object.fromEntries(Array.from(markets.keys()).filter(s=>!j.instruments.includes(s)).map(s=>[s,name(s)]))},s=>s&&edit({...j,instruments:[...j.instruments,s]}))}
 {j.instruments.map(s=><button key={s} onClick={()=>edit({...j,instruments:j.instruments.filter(i=>i!==s)})}>{name(s)} ×</button>)}</div>
 <div className="st-row">{(["start_time_ms","end_time_ms"] as const).map(k=><label key={k}>{k==="start_time_ms"?"起":"迄"}<input type="date" value={j[k]?date(j[k]!):""} onChange={e=>edit({...j,[k]:e.target.value?Date.parse(e.target.value)+(k==="end_time_ms"?86399999:0):undefined})}/></label>)}
 {kind==="dynamic"&&<>{num("窗口根數",j.window??252,window=>edit({...j,window}),2,"1")}
 {pick("窗口",j.independent?"independent":"chain",{chain:"連續切片",independent:"獨立啟動"},s=>edit({...j,independent:s==="independent"}))}</>}
 {j.mode==="optimize"&&<>
 {num("回撤上限 %",(j.max_drawdown??1)*100,x=>edit({...j,max_drawdown:x/100}))}</>}
 {!j.joint&&num("保留根數",j.holdout??0,holdout=>edit({...j,holdout}),0,"1")}{j.market_hash&&<button onClick={()=>edit({...j,market_hash:undefined})}>解除行情鎖定 · {j.market_hash.slice(0,10)}</button>}</div>
 <Environments job={j} set={edit} name={name}/>
 <Assemble job={j} products={products.data??[]} set={edit}/>
 <Editor job={j} set={edit}/>
 {work.preview&&<Estimate job={j} limit={limit} data={work.preview}/>}
 <div className="st-row st-run">{j.mode!=="backtest"&&num("每批組合",j.budget,budget=>edit({...j,budget}),1,"1")}
 <small>{j.instruments.length} 個標的 · {j.mode==="backtest"?0:j.axes.length} 個變因</small>
 {j.mode!=="backtest"&&<label>背景累計上限 <input type="number" min="1" step="1" placeholder="全部" value={limit} onChange={e=>set({limit:e.target.value})}/></label>}
 <button disabled={!j.instruments.length} onClick={()=>perform(async signal=>{const preview=await post<Preview>("preview",j,signal);if(!signal.aborted)set({preview})})}>預估搜尋</button>
 <button disabled={!j.instruments.length||!!(j.joint||j.axes.some(a=>a.path.endsWith(".include")))&&!work.preview} onClick={()=>queue(j)}>背景持續執行</button><button className="st-primary" disabled={!j.instruments.length} onClick={()=>run(j)}>{j.mode==="backtest"?"執行回測":"前景單批（最多 1024 組）"}</button></div><Export job={j}/></>}
 {(tab===1||tab===2)&&(!batch||!request?<button onClick={()=>go(0)}>尚無成果　建立研究</button>:<>
 <div className="st-row"><strong>{batch.done} / {batch.total_exact??batch.total} 組合</strong>{!batch.total_exact&&<progress value={batch.done} max={batch.total}/>}
 {batch.historical&&<strong className="st-warning">歷史計分 · 可能含暖機或分界平倉，固定回測將依現行規則另算</strong>}
 {!batch.historical&&batch.done<batch.total&&<button onClick={()=>run({...request,market_hash:batch.market_hash})}>前景補一批</button>}
 <button onClick={()=>transfer(kind,request,sourceName)}>還原本次設定</button>
 <button onClick={()=>transfer(kind,{...request,mode:request.mode==="optimize"?"research":"optimize",max_drawdown:undefined})}>{request.mode==="optimize"?"帶入研究":"帶入尋優"}</button>
 {kind!=="dynamic"&&<button onClick={()=>transfer("dynamic",request)}>帶入動態</button>}</div>
 <Export job={request} batch={batch} selected={selected} detail={detail}/>
 {tab===2?<><p>有效點 {valid.length}（含零交易 {valid.filter(p=>!p.trades).length}）　邏輯無效 {batch.points.filter(p=>p.outcome==="invalid").length}　超出限制 {batch.points.filter(p=>p.outcome==="constraint").length}　計算失敗 {batch.points.filter(p=>p.outcome==="failed").length}　舊版未分類 {batch.points.filter(p=>p.outcome==="legacy_error").length}　待算組合 {batch.total_exact?(BigInt(batch.total_exact)-BigInt(batch.done)).toLocaleString():(batch.total-batch.done).toLocaleString()}</p>
 {batch.total_exact&&<p>可取樣上限 {batch.total.toLocaleString()}，未覆蓋區保留。</p>}
 <div className="st-scroll"><table><thead><tr><th>操縱變因</th><th>候選數</th><th>範圍</th><th>連動</th></tr></thead>
 <tbody>{batch.axes?.map(a=><tr key={a.path}><td>{label(a.path)}</td><td>{a.values.length}</td><td>{a.values.length>10?<details><summary>{a.values[0]} ～ {a.values.at(-1)}</summary>{a.values.join("、")}</details>:a.values.map(v=>typeof v==="number"?v:label(v)).join("、")}</td><td>{a.links?.map(label).join("、")}</td></tr>)}</tbody></table></div>
 {request.instruments.map(s=><p key={s}>{name(s)}　有效 {valid.filter(p=>p.instrument===s).length}　異常 {batch.points.filter(p=>p.instrument===s&&p.error).length}</p>)}
 {Array.from(new Set(batch.points.map(p=>p.error).filter(Boolean))).map(e=><p key={e}>{e}</p>)}
 <details><summary>工作識別與輸入</summary><pre>{batch.id}{"\n"}{JSON.stringify(request,null,2)}</pre></details></>:<>
 {request.joint&&<Ranking key={batch.id} points={batch.points} joint={request.joint} choose={inspect}/>}
 <Matrix key={batch.id} job={request} batch={batch} selected={selected} choose={inspect} href={pointUrl} name={name}/>
 {selected&&detail&&r&&<>
 <div className="st-row"><h3>{name(instrument)}　#{selected.index+1} · 日線 {batch.market_hash.slice(0,10)}</h3><button className="st-primary" onClick={backtest}>回測選點</button></div>
 {request.joint&&<div className="st-scroll"><table><thead><tr><th>市場</th><th>計分起迄</th><th>計分超額</th><th>相對同倍數持有</th><th>最大回撤</th><th>測驗超額</th><th>測驗回撤</th></tr></thead><tbody>
 {detail.results.map(v=><tr key={v.instrument}><td><button aria-pressed={v.instrument===instrument} onClick={()=>{const sample=batch.points.find(x=>x.index===selected.index&&x.instrument===v.instrument);if(sample)inspect(sample)}}>{name(v.instrument)}</button></td><td>{date(v.score.start_time_ms)} ～ {date(v.score.end_time_ms)}</td><td>{pct(v.score.excess,"")}</td><td>{v.score.leveraged==null?"—":pct(v.score.leveraged,"")}</td><td>{pct(v.score.drawdown)}</td><td>{v.analysis?.holdout?pct(v.analysis.holdout.test,""):"—"}</td><td>{v.analysis?.holdout?pct(v.analysis.holdout.drawdown):"—"}</td></tr>)}
 </tbody></table></div>}
 <Terrain key={batch.id} job={request} batch={batch} point={selected} choose={inspect}/>
 <Performance point={selected} result={r} fold={evaluation?.analysis?.holdout} split={!!(request.holdout||request.joint?.cutoff)}/>
 <Track key={batch.id+instrument+selected.index} r={r} initial={detail.plan.initial||100}/>
 <Ledgers key={batch.id+instrument+selected.index} result={r}/>
 <h3>{request.holdout||request.joint?.cutoff?"訓練期":"全期"}歸因與切窗</h3>
 <Contributions digest={batch.id} index={selected.index} instrument={instrument} load={signal=>post<Breakdown>("contributions",{...request,index:selected.index,digest:batch.id,instrument},signal)}/>
 <Drift key={batch.id+instrument} point={selected} batch={batch} on={inspect}/>
 {evaluation?.analysis&&<States analysis={evaluation.analysis}/>}
 {!!selected.windows?.length&&<div className="st-scroll"><table><thead><tr><th>{request.independent?"獨立啟動":"連續切片"} · 窗末</th><th>超額年化（百分點）</th><th>最大回撤</th></tr></thead>
 <tbody>{selected.windows.map(v=><tr key={v.time}><td>{date(v.time)}</td><td>{pct(v.excess,"")}</td><td>{pct(v.drawdown)}</td></tr>)}</tbody></table></div>}
 <div className="st-row">
 <input placeholder="成品名稱" value={title} onChange={e=>setTitle(e.target.value)}/>
 <button disabled={batch.historical||!title.trim()} onClick={()=>perform(async signal=>{await post("products",{request,index:selected.index,name:title.trim(),digest:batch.id},signal);await products.refetch();setTitle("");go(3)})}>另存成品</button></div>
 <details><summary>有效設定</summary><pre>{JSON.stringify(evaluation?.effective??detail.plan,null,2)}</pre></details></>}
 </>}</>)}
 {tab===4&&<>
 <div className="st-row"><button onClick={()=>tasks.refetch()}>更新</button></div>
 {tasks.error&&<p className="st-warning">{String(tasks.error)}</p>}
 {!tasks.isPending&&!tasks.data?.length&&<p>尚無背景工作</p>}
 {tasks.data?.map(t=><fieldset key={t.id}><div className="st-row">
 <strong>#{t.id} · {kinds[t.request.kind]}{t.request.mode==="backtest"?"回測":"研究"}</strong>{t.status==="paused"&&!t.policy?"舊版暫停（原因未記錄）":statuses[t.status]}　{t.done} / {t.total_exact||t.total}　剩餘 {(BigInt(t.total_exact||t.total)-BigInt(t.done)).toLocaleString()} 組
 {t.target>0&&<>　目標 {t.target}　<progress value={t.done} max={Math.max(t.done,t.target)}/></>}
 {t.restarts>0&&<>　重啟接續 {t.restarts} 次</>}
 {t.failures>0&&<strong className="st-warning">計算失敗 {t.failures} 筆</strong>}
 {new Date(t.updated_at).toLocaleString()}　每批 {t.request.budget||128} · {t.request.holdout?<>訓練期排名，保留 {t.request.holdout} 根</>:"全期"}
 {t.request.instruments.map(name).join("、")}
 {active(t)?<button onClick={()=>control(t,"pause")}>暫停</button>:t.done<t.total&&<>
 {t.target>t.done&&<button onClick={()=>control(t,"resume")}>繼續至 {t.target}</button>}
 <button onClick={()=>control(t,"resume?policy=continuous")}>跑完剩餘範圍</button>
 <button onClick={()=>control(t,"resume?policy=batch")}>補一批</button></>}
 <button onClick={()=>transfer(t.request.kind,{...t.request,axes:t.request.axes??[]},"研究紀錄 #"+t.id)}>還原設定</button>
 {t.done>0?<Link to={studioUrl(t.request.kind,1,t.request.mode==="backtest",{id:t.id,until:t.done})}>載入成果</Link>:<button disabled>載入成果</button>}
 </div>{t.error&&<p className="st-warning">{t.error}</p>}</fieldset>)}</>}
 {tab===3&&<>
 <details><summary>舊成品 · 載入當前設定</summary>
 {legacy.error&&<p>{String(legacy.error)}</p>}
 {legacy.data?.map(item=><div className="st-row" key={item.id}><strong>#{item.id} · {item.name}</strong>{name(item.instrument)}
 {item.plan?<button onClick={()=>{
 transfer("strategy",{...create("strategy"),mode:"backtest",instruments:[item.instrument],plan:item.plan!,axes:[]})
 notify("舊件 #"+item.id+" · "+(item.asset==="futures"?"僅載入期貨訊號來源。":"")+"將依目前行情重算，保留原件。")
 }}>帶入設定</button>:<small>{item.error}</small>}</div>)}</details>
 {!products.data?.length&&<p>尚未保存成品</p>}
 {products.data?.map(item=><div className="st-row" key={item.id}><strong>{item.name}</strong>{kinds[item.request.kind]}　#{item.index+1}　{item.created_at}
 <button onClick={()=>transfer(item.request.kind,{...item.request,axes:item.request.axes??[]})}>重載研究</button>
 <button onClick={()=>perform(async signal=>{
 const origin=await post<Detail>("point",{...item.request,index:item.index,digest:item.digest},signal)
 if(JSON.stringify(origin.plan)!==JSON.stringify(item.plan))throw Error("成品快照與原始選點不符")
 transfer(item.request.kind,fixedJob(item.request,item.plan,origin.market_hash,origin.warm),item.name)
 if(origin.historical)notify("原件採歷史計分，本次依現行規則另算，保留原分期。")
 })}>設定回測</button>
 <button onClick={()=>transfer(item.request.kind,fixedJob(item.request,item.plan,undefined,item.warm),item.name)}>用目前行情另算</button>
 <button onClick={()=>{if(confirm("從清單移出「"+item.name+"」？"))perform(async signal=>{await apiFetch(api+"products/"+item.id,{method:"DELETE",signal});await products.refetch()})}}>移出</button></div>)}</>}
 </fieldset>}</div>
}
