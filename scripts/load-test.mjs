import { randomBytes } from 'node:crypto'
import fs from 'node:fs'
const base=process.env.BASE_URL??'http://127.0.0.1:8080'
const phases=(process.env.LOAD_VUS??'1,5,20').split(',').map(Number)
const iterations=Number(process.env.LOAD_ITERATIONS??20)
const durationSeconds=Number(process.env.LOAD_DURATION_SECONDS??30)
const limit=Number(process.env.LATENCY_LIMIT_MS??500)
const password=randomBytes(24).toString('hex'),login='load'+randomBytes(8).toString('hex')
let token=''
const report={timestamp:new Date().toISOString(),base,phases:[],synthetic:true,thresholds:{p95Ms:limit,errorRate:.01}}
async function request(path,method='GET',body){
 const started=performance.now();const res=await fetch(base+'/api'+path,{method,signal:AbortSignal.timeout(15000),headers:{...(token?{Authorization:'Bearer '+token}:{}),...(body?{'Content-Type':'application/json'}:{})},body:body?JSON.stringify(body):undefined});const data=res.status===204?null:await res.json().catch(()=>null);return {status:res.status,data,ms:performance.now()-started}
}
try{
 if((await request('/auth/register','POST',{login,password})).status!==201)throw Error('Load account registration failed')
 token=(await request('/auth/login','POST',{login,password})).data.accessToken
 for(const users of phases){
  const latencies=[],statuses={},started=performance.now();let failures=0,total=0
  const duration=users===phases.at(-1)?durationSeconds:0
  await Promise.all(Array.from({length:users},async(_,index)=>{
   let note=(await request('/notes','POST',{title:`Synthetic VU ${users}-${index}`,markdown:'# Load scenario\n'.repeat(100),lifetimeDays:7})).data
   if(!note?.id)throw Error('Load setup failed: use a dedicated stack and raise RATE_LIMIT_PER_MINUTE for the controlled load exercise')
   const deadline=Date.now()+duration*1000
   for(let iteration=0;duration?Date.now()<deadline:iteration<iterations;iteration++){
    total++
    const write=iteration%4===0
    try {const r=await request('/notes/'+note.id,write?'PUT':'GET',write?{expectedRevision:note.revision,markdown:'# Load scenario\n'.repeat(100)+iteration}:undefined);latencies.push(r.ms);statuses[r.status]=(statuses[r.status]??0)+1;if(r.status!==200)failures++;else if(write)note=r.data}catch{failures++;statuses.network=(statuses.network??0)+1}
    if(duration)await new Promise(r=>setTimeout(r,100))
   }
  }))
  latencies.sort((a,b)=>a-b);const elapsed=(performance.now()-started)/1000
  const result={users,requests:total,elapsedSeconds:elapsed,requestedDurationSeconds:duration,requestsPerSecond:total/elapsed,p50Ms:latencies[Math.floor(latencies.length*.5)]??0,p95Ms:latencies[Math.min(latencies.length-1,Math.ceil(latencies.length*.95)-1)]??0,maxMs:latencies.at(-1)??0,errorRate:failures/total,statuses}
  report.phases.push(result);console.log(JSON.stringify(result))
 }
}finally{
 if(token){const cleanup=await request('/users/me','DELETE',{confirm:true,password});if(cleanup.status!==204)console.error('Load account cleanup failed:',cleanup.status)}
 const out=process.env.LOAD_REPORT??'.tools/load-results.json';fs.mkdirSync(out.replace(/[/\\][^/\\]+$/,'')||'.',{recursive:true});fs.writeFileSync(out,JSON.stringify(report,null,2)+'\n')
}
if(report.phases.some(p=>p.errorRate>.01||p.p95Ms>limit)){console.error('Load thresholds exceeded');process.exitCode=1}
