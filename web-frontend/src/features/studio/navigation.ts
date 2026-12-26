import {kinds,type Kind,type Sample} from "./types"

export type RecordRef={id:number,until:number}
type PointRef=Pick<Sample,"index"|"instrument">
export const slot=(kind:Kind,testing:boolean)=>testing?"backtest-"+kind:kind

export function studioUrl(kind:Kind,tab:number,testing:boolean,source?:RecordRef,point?:PointRef){
 const params=new URLSearchParams({kind,tab:String(tab)})
 if(testing)params.set("mode","backtest")
 if(source){
  params.set("job",String(source.id))
  params.set("until",String(source.until))
  if(point){
   params.set("point",String(point.index+1))
   params.set("instrument",point.instrument)
  }
 }
 return "/studio?"+params
}

export function readStudioUrl(search:string){
 const params=new URLSearchParams(search)
 const raw=params.get("kind") as Kind
 const kind:Kind=Object.hasOwn(kinds,raw)?raw:"factor"
 const index=Number(params.get("tab"))
 const tab=Number.isInteger(index)&&index>=0&&index<=4?index:0
 const positive=(name:string)=>{
  const value=Number(params.get(name))
  return Number.isSafeInteger(value)&&value>0?value:0
 }
 const id=positive("job"),until=positive("until")
 const source=id&&until&&(tab===1||tab===2)?{id,until}:undefined
 const number=positive("point"),instrument=params.get("instrument")
 const point=source&&number&&instrument?{index:number-1,instrument}:undefined
 return {kind,tab,testing:params.get("mode")==="backtest",source,point}
}
