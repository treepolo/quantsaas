import {useState} from "react"
import {pick} from "./Editor"
import {date,pct,type Analysis,type Batch,type Sample} from "./types"
export function States({analysis:a}:{analysis:Analysis}){
 const [view,set]=useState("segment")
 const forward=a.forward??[]
 const pp=(v:number|null)=>v==null?"—":pct(v,"")
 return <>
 <h3>市場狀態</h3>
 <div className="st-row">{pick("歸因",view,{segment:"逐根",entry:"進場",exit:"出場"},set)}
 <small>超額年化以百分點表示 · 無法計算 {a.unavailable} 項</small></div>
 <div className="st-scroll"><table><thead><tr>
 {["狀態","分類","樣本","天數",view==="segment"?"按狀態天數折算超額年化":"按持有天數折算超額年化","按計分期天數折算超額年化","對數超額","本金貢獻","累積報酬","基準累積報酬","勝率","最不利","最有利","樣本分布"].map(t=><th key={t}>{t}</th>)}
 </tr></thead><tbody>{a.groups?.filter(g=>g.view===view).map(g=><tr key={g.state}>
 <td>{g.state}</td><td>{g.exclusive?"互斥":"重疊 · 勿加總"}</td><td>{g.count}</td><td>{g.days.toFixed(1)}</td><td>{pp(g.annual)}</td><td>{pp(g.fullAnnual)}</td>
 <td>{g.logExcess?.toFixed(4)??"—"}</td><td>{pct(g.contribution)}</td><td>{pct(g.returns)}</td><td>{pct(g.benchmark)}</td><td>{pct(g.winRate)}</td><td>{pct(g.mae)}</td><td>{pct(g.mfe)}</td>
 <td>{g.distribution?.length?<details><summary>檢視</summary>{g.distribution.map((v,i)=><span key={i}>{pct(v)} </span>)}</details>:"—"}</td></tr>)}</tbody></table></div>
 {!!forward.length&&<><h3>相鄰窗口驗證</h3><div className="st-scroll"><table><thead><tr>
 {["資料","起始","分界","結束","前期超額年化（百分點）","後期超額年化（百分點）","差異（百分點）","後期最大回撤"].map(t=><th key={t}>{t}</th>)}
 </tr></thead><tbody>{forward.map((f,i)=><tr key={i}><td>前推</td><td>{date(f.start)}</td><td>{date(f.cut)}</td><td>{date(f.end)}</td>
 <td>{pp(f.train)}</td><td>{pp(f.test)}</td><td>{pp(f.test-f.train)}</td><td>{pct(f.drawdown)}</td></tr>)}</tbody></table></div></>}
 </>
}
export function Drift({batch,point,on}:{batch:Batch,point:Sample,on:(s:Sample)=>void}){
 const [offset,move]=useState(0)
 const points=batch.points.filter(p=>p.instrument===point.instrument&&p.windows?.length&&!p.error)
 const rows=points.slice(offset,offset+30)
 const times=Array.from(new Set(rows.flatMap(p=>p.windows!.map(w=>w.time)))).sort((a,b)=>a-b)
 if(!times.length)return null
 return <details open><summary>時間地形 · 超額年化（百分點）／最大回撤</summary>
 <div className="st-scroll"><table><thead><tr><th>組合</th>{times.map(t=><th key={t}>{date(t)}</th>)}</tr></thead>
 <tbody>{rows.map(p=>{
 const values=new Map(p.windows!.map(w=>[w.time,w]))
 return <tr key={p.index}><td><button aria-pressed={point.index===p.index} onClick={()=>on(p)}>#{p.index+1}</button></td>
 {times.map(t=>{const v=values.get(t);return <td key={t} style={{background:v?(v.excess<0?"#632e3c":"#14605d"):""}}>{v?pct(v.excess,"")+" / "+pct(v.drawdown):"—"}</td>})}</tr>
 })}</tbody></table></div>
 <div className="st-row"><button disabled={!offset} onClick={()=>move(offset-30)}>上一組</button>
 <button disabled={offset+30>=points.length} onClick={()=>move(offset+30)}>下一組</button></div></details>
}
