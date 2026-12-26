import {buildSync} from "esbuild"
import {createServer} from "node:http"
import {spawn} from "node:child_process"
import {existsSync} from "node:fs"
import {resolve} from "node:path"

// Run from web-frontend. The isolated browser only sees a fixture server and mock responses.
const build=buildSync({stdin:{resolveDir:process.cwd(),loader:"jsx",contents:`
import {createRoot} from "react-dom/client"
import {BrowserRouter,Routes,Route} from "react-router-dom"
import {QueryClient,QueryClientProvider} from "@tanstack/react-query"
import {Studio} from "./src/features/studio/Studio"
import {create} from "./src/features/studio/types"
import {AppShell} from "./src/app/AppShell"
import {AuthProvider} from "./src/app/AuthProvider"
import {I18nProvider} from "./src/i18n/I18nProvider"
let failure=""
window.addEventListener("error",event=>{failure=event.message})
window.addEventListener("unhandledrejection",event=>{failure=String(event.reason)})
const request={...create("factor"),instruments:["ABC"]}
const jobs=Array.from({length:80},(_,i)=>({id:i+1,status:"completed",done:1,total:1,request,digest:"saved"}))
const score={index:0,values:[1],instrument:"ABC",drawdown:0,annual:0,excess:0,trades:0,wealth:1}
const saved={id:"saved",done:1,next:1,total:1,market_hash:"original",points:[score]}
let runs=0
window.fetch=async(path,options)=>{
 let data={items:[]}
 if(path.endsWith("/jobs"))data=jobs
 if(path.endsWith("/jobs/58"))data=jobs[57]
 if(path.includes("/58/results?cursor=0&until=1"))data=saved
 if(path.endsWith("/products"))data=[]
 if(path.endsWith("/point"))data={id:saved.id,plan:request.plan,results:[{instrument:"ABC",score,result:{points:[{time:1600000000,equity:100,benchmark:100}],events:[],trades:0}}]}
 if(path.endsWith("/run")){
  const q=JSON.parse(options.body)
  if(q.mode==="backtest"&&!q.axes.length&&q.market_hash==="original")runs++
  data={...saved,id:"new"}
 }
 return Response.json(data)
}
createRoot(document.querySelector("#app")).render(<QueryClientProvider client={new QueryClient()}><I18nProvider><BrowserRouter><AuthProvider><Routes>
 <Route path="/" element={<AppShell/>}><Route path="studio" element={<Studio/>}/></Route>
</Routes></AuthProvider></BrowserRouter></I18nProvider></QueryClientProvider>)
const find=s=>document.querySelector(s)
const action=name=>[...document.querySelectorAll(".studio button,.studio a")].find(el=>el.textContent===name&&!el.disabled)
const pause=()=>new Promise(r=>setTimeout(r,40))
async function check(label,fn){
 for(let i=0;i<50;i++){if(failure)throw Error(label+" "+failure);if(fn())return;await pause()}
 throw Error(label+" "+location.search+" "+(find("main")?.innerText.slice(-180)??"missing shell"))
}
async function test(){
 const link='a[href*="job=58&"]'
 await check("list",()=>find(link))
 const main=find("main")
 main.scrollTop=find(link).offsetTop-160
 main.dispatchEvent(new Event("scroll"))
 const pos=main.scrollTop
 if(pos<500)throw Error("short list")
 find(link).click()
 await check("record",()=>find("a.st-point")&&main.textContent.includes("研究紀錄 #58"))
 find("a.st-point").click()
 await check("point",()=>action("回測選點")&&location.search.includes("point=1"))
 action("回測選點").click()
 await check("settings",()=>action("執行回測"))
 if(runs)throw Error("unexpected execution")
 action("執行回測").click()
 await check("run",()=>runs===1&&main.textContent.includes("前景回測"))
 action("返回因子研究").click()
 await check("restore",()=>find('a.st-point[aria-current]')&&main.textContent.includes("研究紀錄 #58"))
 action("研究紀錄").click()
 await check("scroll",()=>find(link)&&main.scrollTop===pos)
 find(link).click()
 await check("reopen",()=>find("a.st-point"))
 history.back()
 await check("history",()=>find(link)&&main.scrollTop===pos)
 return "PASS"
}
test().catch(e=>"FAIL "+e.message).then(s=>document.title=s)
`},bundle:true,write:false,outdir:"out",jsx:"automatic",define:{"process.env.NODE_ENV":'"production"'}})
const js=build.outputFiles.find(f=>f.path.endsWith(".js")).text
const css=build.outputFiles.find(f=>f.path.endsWith(".css")).text
const server=createServer((req,res)=>{
 res.setHeader("Content-Type","text/html; charset=utf-8")
 res.end('<!doctype html><title>incomplete</title><style>'+css+' main{height:550px;overflow:auto}</style><div id="app"></div><script>'+js.replaceAll("</script","<\\/script")+'</script>')
})
server.listen(0,"127.0.0.1",()=>{
 const browser=[process.env.CHROME_PATH,"C:/Program Files/Google/Chrome/Application/chrome.exe","C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"].find(p=>p&&existsSync(p))
 const child=spawn(browser,["--headless","--disable-background-networking","--no-first-run","--no-default-browser-check","--user-data-dir="+resolve("../.cache/studio-navigation/browser"),"--dump-dom","--virtual-time-budget=18000","http://127.0.0.1:"+server.address().port+"/studio?tab=4"],{windowsHide:true,timeout:60000})
 let html=""
 child.stdout.setEncoding("utf8").on("data",chunk=>html+=chunk)
 child.stderr.pipe(process.stderr)
 child.on("close",code=>{
  server.close()
  const result=html.match(/<title>(.*?)<\/title>/)?.[1]
  console.log(result)
  if(code!==0||result!=="PASS")process.exitCode=1
 })
})
