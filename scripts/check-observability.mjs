const prometheus=process.env.PROMETHEUS_URL??'http://127.0.0.1:9090'
const grafana=process.env.GRAFANA_URL??'http://127.0.0.1:3000'
const password=process.env.GRAFANA_ADMIN_PASSWORD
if(!password)throw Error('Set GRAFANA_ADMIN_PASSWORD')
const headers={Authorization:'Basic '+Buffer.from('admin:'+password).toString('base64')}
async function json(url,authenticated=false){const response=await fetch(url,{headers:authenticated?headers:{},signal:AbortSignal.timeout(10000)});if(!response.ok)throw Error(`Monitoring HTTP ${response.status}`);return response.json()}
async function until(check,label){let last;for(let attempt=0;attempt<24;attempt++){try{const result=await check();if(result){console.log(label+': OK');return result}}catch(e){last=e}await new Promise(r=>setTimeout(r,5000))}throw Error(label+' failed'+(last?': '+last.message:''))}
await until(async()=>{const r=await json(prometheus+'/api/v1/targets');return ['app','node'].every(job=>r.data.activeTargets.some(t=>t.labels.job===job&&t.health==='up'))},'Prometheus app/node targets')
await until(async()=>{const r=await json(prometheus+'/api/v1/query?query='+encodeURIComponent('markdown_notes_database_up'));return r.data.result.some(r=>r.value[1]==='1')},'Database availability metric')
await until(async()=>{const r=await json(grafana+'/api/search?type=dash-db',true);return r.some(d=>d.uid==='markdown-notes-operations')},'Provisioned Grafana dashboard')
await until(async()=>{const query=encodeURIComponent('{service="app"}');const r=await json(grafana+'/api/datasources/proxy/uid/loki/loki/api/v1/query_range?query='+query+'&limit=5',true);return r.status==='success'&&r.data.result.length>0},'Centralized application logs in Loki')
