import { useQuery } from "@tanstack/react-query"
import { pct } from "./types"

export type Breakdown = {
  differences: { name:string, excess:number, risk:number, trades:number, error?:string }[]
  overlap: { name:string, valid:number, both:number, left:number, right:number }[]
}

export function ContributionTables({ data }: { data:Breakdown }) {
  if (!data.differences.length && !data.overlap.length) {
    return <p>此選點沒有可單獨停用的因子或引擎。</p>
  }
  return <>
    {!!data.differences.length && <>
      <small>原方案減去停用後的結果，不含保留期。正回撤差表示原方案回撤更大。</small>
      <div className="st-scroll"><table>
        <thead><tr><th>停用項目</th><th>超額年化差（百分點）</th><th>最大回撤差（百分點）</th><th>成交筆數差</th></tr></thead>
        <tbody>{data.differences.map(d=><tr key={d.name}>
          <td>{d.name}</td>
          {d.error ? <td className="st-warning" colSpan={3}>{d.error}</td> :
            <><td>{pct(d.excess,"")}</td><td>{pct(d.risk,"")}</td><td>{d.trades}</td></>}
        </tr>)}</tbody>
      </table></div>
    </>}
    {!!data.overlap.length && <div className="st-scroll"><table>
      <thead><tr><th>因子對與方向</th><th>共同有效根數</th><th>同時成立</th><th>僅左</th><th>僅右</th><th>皆未成立</th><th>同時成立占比</th></tr></thead>
      <tbody>{data.overlap.map(o=><tr key={o.name}>
        <td>{o.name}</td><td>{o.valid}</td><td>{o.both}</td><td>{o.left}</td><td>{o.right}</td>
        <td>{o.valid-o.both-o.left-o.right}</td><td>{o.valid?pct(o.both/o.valid):"—"}</td>
      </tr>)}</tbody>
    </table></div>}
  </>
}

export function Contributions({ digest,index,instrument,load }: {
  digest:string,index:number,instrument:string,load:(signal:AbortSignal)=>Promise<Breakdown>
}) {
  const query=useQuery({
    queryKey:["studio-contributions",digest,index,instrument],
    queryFn:({signal})=>load(signal),enabled:false,retry:false
  })
  return <>
    <div className="st-row">
      <button disabled={query.isFetching} onClick={()=>query.refetch()}>
        {query.isFetching ? "計算中…" : "計算個別貢獻與重疊"}
      </button>
      {query.error && <span role="alert" className="st-warning">{String(query.error)}</span>}
    </div>
    {query.data && !query.error && <ContributionTables data={query.data}/>}
  </>
}
