import type {Batch,Sample} from "./types"

export type JobPage=Pick<Batch,"id"|"done"|"total"|"points">&Partial<Batch>&{next:number}

// A page-local frontier would incorrectly mark dominated candidates.
function rank(points:Sample[]){
 const groups=new Map<string,Sample[]>()
 for(const p of points){
  p.pareto=false
  if(p.error)continue
  const key=JSON.stringify([p.instrument,p.start_time_ms,p.end_time_ms])
  if(!groups.has(key))groups.set(key,[])
  groups.get(key)!.push(p)
 }
 for(const group of groups.values()){
  group.sort((a,b)=>a.drawdown-b.drawdown||b.excess-a.excess)
  let best=-Infinity,risk=Infinity
  for(const p of group){
   if(p.excess>best||(p.excess===best&&p.drawdown===risk)){
    p.pareto=true;best=p.excess;risk=p.drawdown
   }
  }
 }
}

export async function loadResults(digest:string,done:number,n:number,read:(cursor:number)=>Promise<JobPage>,progress:(cursor:number)=>void){
 let cursor=0,result:Batch|undefined
 while(cursor<done){
  const page=await read(cursor)
  if(page.id!==digest||page.done!==done||!Number.isSafeInteger(page.next)||page.next<=cursor||page.next>done||page.points?.length!==(page.next-cursor)*n)throw Error("成果進度不連續，請重新載入")
  if(!result){
   if(!page.market_hash)throw Error("成果缺少行情識別")
   result={...page,market_hash:page.market_hash,axes:page.axes??[],points:[]}
  }
  for(const p of page.points)result.points.push(p)
  cursor=page.next;progress(cursor)
 }
 if(!result)throw Error("尚無成果")
 rank(result.points)
 return result
}
