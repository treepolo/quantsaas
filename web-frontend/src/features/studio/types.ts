export const kinds={factor:"因子",engine:"引擎",model:"模型",strategy:"策略",behavior:"行為",dynamic:"動態"}
export type Kind=keyof typeof kinds
export type Input={scale?:number,kind:string,period?:number,value?:number,lag?:number}
export type Cond={consecutive?:number,first?:boolean,left?:Input,right?:Input,op?:string,all?:Cond[],any?:Cond[],weights?:number[],threshold?:number}
type Factor={entry:Cond,exit:Cond}
type Transition={from:number,to:number,when:Cond,minBars?:number,cooldown?:number,continue?:boolean,reset?:Cond}
type Engine={scores?:Record<string,string|boolean|number>,transitions?:Transition[],factors:Factor[],entryMode:string,exitMode:string,weight?:number,blockedBy?:number[]}
type Model={groups?:number[][],veto?:number[],exempt?:number[],engines:Engine[],mode:string,when?:Cond,weight?:number}
export type Plan={sleeves?:{model:number,engine?:number,weight:number,behavior:Plan["behavior"]}[],inverse?:unknown,capitalMode?:string,reserve?:number,handoff?:string,handoffBars?:number,handoffPower?:number,conflict?:string,full?:Record<string,number>,warmup?:number,product?:{base:number,floor:number,dividend:number,drag:number},balance?:{volWindow:number,volTarget:number,volGate:number,minCap:number,deadband:number},observers?:Cond[],sizing?:{allocation:number,cap?:number}[][],commonCap?:number,trace?:boolean,models:Model[],behavior:{direction?:string,leverage:number,allocation:number,stopLoss?:number,takeProfit?:number,trailing?:number,cooldown?:number,path?:string,resume?:string},execution?:string,feeRate?:number,slippage?:number,start?:number,initial?:number,gap?:string,overlap?:string,end?:string}
export type Axis={path:string,values:(string|number)[],links?:string[]}
export type Job={market_hash?:string,kind:Kind,mode:"research"|"optimize"|"backtest",plan:Plan,axes:Axis[],instruments:string[],budget:number,start_time_ms?:number,end_time_ms?:number,max_drawdown?:number,window?:number,holdout?:number,independent?:boolean}
export type Forward={start:number,cut:number,end:number,train:number,test:number,drawdown:number}
export type Analysis={unavailable:number,groups:{exclusive:boolean,state:string,view:"segment"|"entry"|"exit",count:number,days:number,returns:number,benchmark:number,excess:number,annual:number|null,fullAnnual:number|null,logExcess:number|null,winRate:number,mae:number,mfe:number,contribution:number,distribution?:number[]}[],forward:Forward[],holdout?:Forward}
export type Sample={outcome?:string,analysis?:Analysis,start_time_ms:number,end_time_ms:number,index:number,instrument:string,values:Axis["values"],excess:number,drawdown:number,annual:number,trades:number,wealth:number,error?:string,pareto?:boolean,windows?:{time:number,excess:number,drawdown:number}[]}
export type Batch={market_hash:string,historical?:boolean,total_exact?:string,axes:Axis[],id:string,total:number,done:number,points:Sample[]}
export type Product={digest:string,plan:Plan,id:number,name:string,request:Job,index:number,created_at:string}
export type Series={time:number,equity:number,benchmark:number,exposure:number}
export type Result={ledgers?:{time:number,sleeve:number,units:number,value:number,transfer:number,fee:number,cashFlow:number,cost:number,reference:number,peak:number,reason:string}[],changes?:{time:number,model:number,engine:number,rule:number,from:number,to:number}[],annual:number,benchmark:number,excess:number,maxDrawdown:number,total:number,trades:number,points:Series[],events:{equityBefore:number,equityAfter:number,time:number,price:number,fee:number,from:number,to:number,reason:string}[]}
export type Detail={id:string,market_hash:string,historical?:boolean,plan:Plan,results:{instrument:string,score:Sample,result:Result,analysis?:Analysis}[]}

export const cond=(op=">"):Cond=>({left:{kind:"close"},op,right:{kind:"ema",period:20}})
export const factor=()=>({entry:cond(),exit:cond("<")})
export const engine=():Engine=>({entryMode:"and",exitMode:"or",factors:[factor()]})
export const model=():Model=>({engines:[engine()],mode:"or"})
export const labels:Record<string,string>={sleeves:"行為組",models:"模型",engines:"引擎",factors:"因子",entry:"進",exit:"退",left:"左",right:"右",period:"週期",value:"常數",behavior:"行為",direction:"方向",leverage:"倍數",allocation:"倉位",stopLoss:"停損",takeProfit:"停利",trailing:"移動停損",mode:"協作",when:"調度",gap:"缺口",overlap:"重疊",entryMode:"進場組合",exitMode:"出場組合",all:"且",any:"或",flat:"空手",hold:"維持",first:"優先",equal:"分配",majority:"多數",and:"且",or:"或",long:"做多",short:"做空"}
export const label=(s:string)=>s.split(".").map(v=>labels[v]??(isNaN(+v)?v:String(+v+1))).join(" ")
export const pct=(n:number,u="%")=>Number.isFinite(n)?(n*100).toFixed(2)+u:"—"
export const date=(t:number)=>new Date(t<1e11?t*1000:t).toISOString().slice(0,10)

export function axesFor(plan:Plan){
 const axes:Axis[]=[]
 function walk(v:unknown,path:string){
  if(!v||typeof v!=="object")return
  Object.entries(v).forEach(([k,value])=>{
   if(k==='observers')return
   const p=path?path+"."+k:k
   if(plan.sleeves?.length&&p==="behavior.leverage")return
   if(["period","leverage","allocation","stopLoss","takeProfit","trailing"].includes(k)&&value>0 ||
     (k==="value"&&"kind" in v&&v.kind==="value")||
     (k==="mode"&&"engines" in v&&Array.isArray(v.engines)&&v.engines.length>1)||
     (["entryMode","exitMode"].includes(k)&&"factors" in v&&Array.isArray(v.factors)&&v.factors.length>1)||
     (["overlap","gap"].includes(k)&&plan.models.length>1))axes.push({path:p,values:[]})
   else walk(value,p)
  })
 }
 walk(plan,"")
 return axes
}
export function create(kind:Kind):Job{
 const plan:Plan={models:[model()],behavior:{direction:"long",leverage:1,allocation:1},initial:100,execution:"nextOpen",feeRate:0,slippage:0}
 if(kind==="engine")plan.models[0].engines[0].factors.push({entry:{...cond(),right:{kind:"sma",period:50}},exit:{...cond("<"),right:{kind:"sma",period:50}}})
 if(kind==="model")plan.models[0].engines.push({...engine(),factors:[{entry:{...cond(),right:{kind:"sma",period:50}},exit:{...cond("<"),right:{kind:"sma",period:50}}}]})
 if(kind==="strategy"){
  plan.models[0].when=cond(">=")
  plan.models.push({...model(),when:cond("<"),engines:[{...engine(),factors:[{entry:cond("<"),exit:cond(">")}]}]})
  plan.gap="flat";plan.overlap="first"
 }
 const axes=axesFor(plan).filter(a=>!a.path.endsWith("exit.right.period")&&(!["engine","model","strategy"].includes(kind)||!a.path.includes("factors.")))
 for(const a of axes)if(a.path.endsWith("entry.right.period"))a.links=[a.path.replace(".entry.",".exit.")]
 return {plan,kind,mode:"research",instruments:[],axes,budget:32,window:kind==="dynamic"?252:undefined}
}
