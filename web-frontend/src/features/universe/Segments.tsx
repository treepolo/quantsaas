import { useState } from "react";
import { Link } from "react-router-dom";
import { link, pct, type Row } from "./model";

export type SegmentStats = {
  Stocks: number; WithRallies: number; WithPauses: number;
  Rallies: number; Groups: number; RawRallies: number; OpenCuts: number;
  GapRallies: number; Pauses: number; Highs: number;
  Checks: number; Reached: number; Stalled: number; Unknown: number;
  Observed: number; Absent: number; Unquoted: number;
  Available: number; Missing: number; Outside: number; Flags: number;
};
type Rally = {
  Start: number; Peak: number; Group: number; Missing: number;
  Cuts: { Drawdown: number; Levels: number; Confirmed: number }[];
};
type Pause = { First: number; Last: number; End: number; Peak: number; Days: number; Keys: number[] };
type High = { At: number; Levels: number[]; Windows: { Best: number; Observed: number }[] };
type Detail = {
  Symbol: string; Calendar: string[]; Close: number[]; Status: string; Source: string;
  Rallies: Rally[] | null; Pauses: Pause[] | null; Highs: High[] | null;
  Grid: { Rise: number[]; Drawdown: number[]; Days: number[]; Continuation: number[]; Offsets: number[] };
  Flags: { Day: string; Reason: string }[] | null;
};
const num = (n: number) => n.toLocaleString("zh-TW");

export function SegmentTable({ id, totals, members, rows, offset }: {
  id: number; totals: SegmentStats; members: Record<string, number>; rows: Row[]; offset: number;
}) {
  const [symbol, setSymbol] = useState("");
  const index = members[symbol.trim()];
  const total = totals;
  return <>
    <div className="uMetrics">
      <span>訓練期<strong>2013–2017</strong></span>
      <span>有大漲的股票<strong>{num(total.WithRallies)} / {num(total.Stocks)}</strong></span>
      <span>大漲區間<strong>{num(total.Rallies)}</strong></span>
      <span>重疊群組<strong>{num(total.Groups)}</strong></span>
      <span>合併停滯窗<strong>{num(total.Pauses)}</strong></span>
    </div>
    <details>
      <summary>覆蓋與缺口</summary>
      <p>新高 {num(total.Highs)} 個，逐組檢查 {num(total.Checks)} 次。突破 {num(total.Reached)}、停滯 {num(total.Stalled)}、觀察不足 {num(total.Unknown)}。</p>
      <p>可觀察 {num(total.Observed)} 股日，名冊內缺報 {num(total.Unquoted)} 股日。含缺口的大漲 {num(total.GapRallies)} 段，尚未確認結束的回撤條件 {num(total.OpenCuts)} 組。</p>
      <p>相對位置可用 {num(total.Available)} 個，無報價 {num(total.Missing)} 個，期間外 {num(total.Outside)} 個。</p>
    </details>
    <div className="uActions">
      <input aria-label="股票代號" placeholder="股票代號" value={symbol} onChange={e=>setSymbol(e.target.value)} />
      {symbol && (typeof index === "number" ? <Link to={link(id,index,Math.floor(index/25)*25)}>查看 {symbol} →</Link> : <small>沒有這個代號的結果</small>)}
    </div>
    <div className="uScroll"><table>
      <thead><tr>{["股票","有報價日","大漲區間","重疊群組","新高","合併停滯窗","缺報日","資料標記"].map(t=><th key={t}>{t}</th>)}</tr></thead>
      <tbody>{rows.map(({candidate,summary:s})=><tr key={candidate}>
        <td><Link to={link(id,candidate,offset)}>{s.Symbol}</Link></td>
        {[s.Observed,s.Rallies,s.Groups,s.Highs,s.Pauses,s.Unquoted,s.Flags].map((n,i)=><td key={i}>{num(n)}</td>)}
      </tr>)}</tbody>
    </table></div>
  </>;
}

export function SegmentDetail({ data: d }: {data: Detail}) {
  const [anchor, select] = useState<number>();
  const [tab, change] = useState("大漲");
  const [page, turn] = useState(0);
  const {Grid:g,Calendar:cal,Close:c} = d;
  const quote = (i:number) => cal[i] == null ? "期間外" : c[i] ? c[i].toFixed(4) : d.Status[i]==="X" ? "缺報" : "不在名冊";
  const day = (i:number) => <button onClick={()=>select(i)}>{cal[i]}</button>;
  const move = (i:number,j:number) => pct(c[j]/c[i]-1);
  const rule = (key:number) => {
    const r=Math.floor(key/g.Continuation.length);
    return [g.Rise[r%g.Rise.length],g.Drawdown[Math.floor(r/g.Rise.length)],g.Continuation[key%g.Continuation.length]].join(" / ");
  };
  const length = tab==="大漲" ? d.Rallies?.length : tab==="停滯" ? d.Pauses?.length : tab==="新高" ? d.Highs?.length : cal.length;
  const start=page*20, end=start+20;
  return <article>
    <header><h3>{d.Symbol}　{cal[0]} — {cal[cal.length-1]}</h3>
      <small>還原收盤 · 訓練期</small></header>
    <div className="uActions">{["大漲","停滯","新高","逐日對照"].map(t=>
      <button key={t} className={t===tab?"chosen":""} aria-pressed={t===tab} onClick={()=>{change(t);turn(0);select(undefined)}}>{t}</button>
    )}</div>
    {anchor!=null && <section>
      <header><strong>{cal[anchor]}　前後對照</strong><button onClick={()=>select(undefined)}>收起</button></header>
      <div className="uScroll"><table><tbody>
        <tr>{g.Offsets.map(x=><th key={x}>{x>0?"+":""}{x} 日</th>)}</tr>
        <tr>{g.Offsets.map(x=><td key={x}>{cal[anchor+x]??"—"}</td>)}</tr>
        <tr>{g.Offsets.map(x=><td key={x}>{quote(anchor+x)}</td>)}</tr>
      </tbody></table></div>
    </section>}
    {!length ? <p>無此類事件</p> : <>
      <div className="uScroll"><table>
        {tab==="大漲" && <>
          <thead><tr><th>群組</th><th>起點</th><th>峰值日</th><th>漲幅</th><th>缺報</th><th>回撤與確認日</th></tr></thead>
          <tbody>{d.Rallies?.slice(start,end).map(x=><tr key={x.Start+"-"+x.Peak}>
            <td>{x.Group}</td><td>{day(x.Start)}</td><td>{day(x.Peak)}</td><td>{move(x.Start,x.Peak)}</td><td>{x.Missing}</td>
            <td><details><summary>{x.Cuts.map(k=>k.Drawdown+"%").join("、")}</summary>
              {x.Cuts.map(k=><p key={k.Drawdown}>{k.Drawdown}%　{cal[k.Confirmed]??"尚未確認"}　漲幅門檻 {g.Rise.slice(0,k.Levels).join("、")}%</p>)}
            </details></td>
          </tr>)}</tbody>
        </>}
        {tab==="停滯" && <>
          <thead><tr><th>首日</th><th>最後起算日</th><th>觀察終點</th><th>區間高點</th><th>天數</th><th>漲幅 / 回撤 / 續漲（%）</th></tr></thead>
          <tbody>{d.Pauses?.slice(start,end).map(x=><tr key={[x.First,x.Last,x.Days].join("-")}>
            <td>{day(x.First)}</td><td>{cal[x.Last]}</td><td>{cal[x.End]}</td><td>{day(x.Peak)}</td><td>{x.Days}</td>
            <td><details><summary>{x.Keys.length} 組</summary>{x.Keys.map(k=><div key={k}>{rule(k)}</div>)}</details></td>
          </tr>)}</tbody>
        </>}
        {tab==="新高" && <>
          <thead><tr><th>新高日</th>{g.Days.map(n=><th key={n}>{n} 日內最高漲幅</th>)}</tr></thead>
          <tbody>{d.Highs?.slice(start,end).map(x=><tr key={x.At}><td>{day(x.At)}</td>
            {x.Windows.map((w,i)=><td key={i}>{w.Best<0?"—":move(x.At,w.Best)}{w.Observed<g.Days[i]&&<small>　僅 {w.Observed} 日</small>}</td>)}
          </tr>)}</tbody>
        </>}
        {tab==="逐日對照" && <>
          <thead><tr><th>日期</th><th>市場</th><th>還原收盤</th></tr></thead>
          <tbody>{cal.slice(start,end).map((v,j)=><tr key={v}><td>{day(start+j)}</td><td>{({S:"上市",O:"上櫃"} as Record<string,string>)[d.Status[start+j]]??"—"}</td><td>{quote(start+j)}</td></tr>)}</tbody>
        </>}
      </table></div>
      <div className="uActions">
        <button disabled={!page} onClick={()=>turn(page-1)}>上一頁</button>
        <span>{start+1}–{Math.min(end,length)} / {length}</span>
        <button disabled={end>=length} onClick={()=>turn(page+1)}>下一頁</button>
      </div>
    </>}
    {d.Flags?.map(f=><p key={f.Day+f.Reason}>{f.Day}　{f.Reason}</p>)}
    <small>資料版本 {d.Source}</small>
  </article>;
}
