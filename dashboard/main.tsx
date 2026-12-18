import {useState,useEffect,useRef,type FormEvent} from 'react'
import {createRoot} from 'react-dom/client'
import {Layers,ArrowRight,Download,FilePenLine,RefreshCw,Activity,CheckCircle2,Clock,ShieldCheck,Folder,Inbox,ChevronRight,Plus,Terminal,Copy,TriangleAlert} from 'lucide-react'
import './style.css'

type Task={updates?:{at:number,text:string}[],session?:string,prompt?:string,source?:string,summary?:string,id:string,operation:string,project:string,path:string,find:string,replace:string,created:number,state:string,digest:string,expires:number,error:string,receipt:{before:string,sha256:string,size:number,line:number},events:{state:string,at:number}[]}
type Store={slack?:string,provider?:string,tasks:Task[],projects:Record<string,string>}
const token=location.hash.slice(1)||sessionStorage.getItem('local-v2')||''
if(location.hash){sessionStorage.setItem('local-v2',token);history.replaceState(null,'','/')}
async function api(path='',data?:unknown,download=false){
 const r=await fetch('/api/tasks'+path,{method:data?'POST':'GET',headers:{Authorization:'Bearer '+token,'Content-Type':'application/json'},body:data?JSON.stringify(data):undefined})
 if(!r.ok)throw Error(r.status===401?'Reopen the console with Open TaskForge.cmd.':(await r.json()).error)
 return download?r.blob():r.json()
}
const time=(n:number)=>new Date(n).toLocaleTimeString([],{hour:'2-digit',minute:'2-digit',second:'2-digit'})
const waiting=['queued','approved','running']
const state=(s:string)=>s==='review'?'Needs approval':s.charAt(0).toUpperCase()+s.slice(1)
function App(){
 const [store,setStore]=useState<Store>({tasks:[],projects:{}})
 const [project,setProject]=useState('alpha'),[op,setOp]=useState('GetFile'),[path,setPath]=useState('brief.txt')
 const [prompt,setPrompt]=useState('')
 const [find,setFind]=useState('Review design'),[replace,setReplace]=useState('Review approved design')
 const [selected,select]=useState(''),[filter,setFilter]=useState('all'),[err,error]=useState(''),[offline,connection]=useState('Connecting…'),[busy,setBusy]=useState(false)
 const seq=useRef(0)
 async function refresh(){const n=++seq.current;try{const data=await api();if(seq.current===n){setStore(data);connection('')}}catch(e){connection((e as Error).message)}}
 useEffect(()=>{void refresh();const t=setInterval(refresh,2200);return()=>clearInterval(t)},[])
 const jobs=store.tasks
 const rows=jobs.filter(j=>filter==='all'||(filter==='active'?waiting.includes(j.state):j.state===filter))
 const current=rows.find(j=>j.id===selected)||rows[0]
 async function action(url:string,data:unknown){
   setBusy(true);error('')
   try{const t=await api(url,data);setFilter('all');select(t.id);await refresh()}catch(e){error((e as Error).message)}finally{setBusy(false)}
 }
 function submit(event:FormEvent){event.preventDefault();void action('',(op==='Plan'||op==='Code')?{project,operation:op,prompt}:{project,path,operation:op,find:op==='EditFile'?find:'',replace:op==='EditFile'?replace:''})}
 async function download(t:Task){
   try{const url=URL.createObjectURL(await api('/'+t.id+'/artifact',undefined,true));const a=document.createElement('a');a.href=url;a.download=t.path.split('/').pop()!;a.click();setTimeout(()=>URL.revokeObjectURL(url),1000)}
   catch(e){error((e as Error).message)}
 }
 return <>
 <header><div className="wrap line"><div className="brand"><i><Layers size={20}/></i> TaskForge</div><div className="environment"><span className={offline?'dot off':'dot'}/>{offline?'Disconnected':'Local coordinator'}<b/> Slack {store.slack}</div></div></header>
 <main className="wrap">
 <div className="line intro"><div><h1>Task console</h1><p>Plan tasks, review changes and verify results on this PC.</p></div><button className="refresh" onClick={refresh}><RefreshCw size={16}/>Refresh</button></div>
 {(offline||err)&&<div className="warning" role="alert">{offline||err}</div>}
 <nav>{([
 ['all','Recent tasks',Layers,jobs.length],['active','In progress',Activity,jobs.filter(t=>waiting.includes(t.state)).length],['review','Needs approval',Clock,jobs.filter(t=>t.state==='review').length],['completed','Completed',CheckCircle2,jobs.filter(t=>t.state==='completed').length]
 ] as const).map(([key,label,Icon,count])=><button key={key} className={'metric '+key+(key===filter?' selected':'')} onClick={()=>{setFilter(key);select('')}}><Icon size={18}/>{label}<strong>{count}</strong></button>)}</nav>
 <div className="grid">
 <section className="panel composer">
 <h2><Plus size={19}/>New task</h2>
 <form onSubmit={submit}>
 <label>Project<select value={project} onChange={e=>setProject(e.target.value)}>{Object.keys(store.projects).sort().map(k=><option key={k} value={k}>Project {k[0].toUpperCase()+k.slice(1)}</option>)}</select></label>
 <div className="hint"><Folder size={14}/>{store.projects[project]||'Loading projects'}</div>
 <fieldset><legend>Operation</legend><div className="switch">{['GetFile','EditFile','Plan','Code'].map(k=><button key={k} type="button" aria-pressed={k===op} onClick={()=>setOp(k)}>{(k==='Plan'||k==='Code')?<Activity size={16}/>:k==='GetFile'?<Download size={16}/>:<FilePenLine size={16}/>}{k==='Code'?'Code':k==='Plan'?'AI plan':k==='GetFile'?'Get file':'Edit file'}</button>)}</div></fieldset>
 {(op==='Plan'||op==='Code')?<label>Ask {op==='Code'?'Codex':store.provider}<textarea required maxLength={4000} placeholder={op==='Code'?'Implement a change and run tests':'Get a snapshot of brief.txt'} value={prompt} onChange={e=>setPrompt(e.target.value)}/></label>:<label>Relative file path<input required maxLength={180} value={path} onChange={e=>setPath(e.target.value)}/></label>}
 {op==='EditFile'&&<><label>Find exact text<textarea required maxLength={2000} value={find} onChange={e=>setFind(e.target.value)}/></label><label>Replace with<textarea maxLength={2000} value={replace} onChange={e=>setReplace(e.target.value)}/></label></>}
 <button className="primary" disabled={busy||!!offline}>{op==='Code'?'Run Codex':op==='Plan'?'Plan task':op==='EditFile'?'Preview edit':'Create snapshot'}<ArrowRight size={17}/></button>
 <p className="note"><ShieldCheck size={18}/>{op==='Code'?'Codex can edit local files and run tests immediately. Dashboard turns share a session for this project.':op==='Plan'?'Your prompt goes to OpenAI. Snapshots run automatically. Edits require approval.':op==='EditFile'?'Review and approve the exact change before writing.':'A verified copy is saved locally. The source stays unchanged.'}</p>
 </form></section>
 <div className="stack">
 <section className="panel"><h2><Inbox size={19}/>Task history <small>Latest 100</small></h2>
 {!rows.length?<div className="empty"><Inbox size={30}/><strong>{filter==='all'?'No tasks yet':'No matching tasks'}</strong><p>{filter==='all'?'Create a snapshot to verify your first file.':'Select Recent tasks to see other activity.'}</p></div>:
 <div className="scroll">{rows.map(t=><button type="button" key={t.id} className={'row '+(t.id===current?.id?'chosen':'')} onClick={()=>select(t.id)}>
 <i>{t.operation==='GetFile'?<Download size={17}/>:<FilePenLine size={17}/>}</i><div><strong>{t.path||t.prompt}</strong><p>{t.project} · {t.operation} · {time(t.created)}</p></div>
 <span className={'badge '+t.state}>{state(t.state)}</span><ChevronRight size={16}/></button>)}</div>}</section>
 {current&&<section className="panel"><h2><Terminal size={19}/>Execution details <small>#{current.id.slice(0,8)}</small></h2>
 <div className="detail"><div className="timeline">{current.events.map((e,i)=><div key={i}><b/>{state(e.state)} <small>{time(e.at)}</small></div>)}</div>
 {current.prompt&&<p>{current.source} · {current.prompt}</p>}
  {current.session&&<p>Codex session · {current.session.slice(0,8)}</p>}
 {current.updates?.slice(-12).map((u,i)=><div className="agent-event" key={i}><small>{time(u.at)}</small> {u.text}</div>)}
 {current.summary&&<p className="agent-summary">{current.operation==='Code'?'Codex':'Plan'} · {current.summary}</p>}
 {current.error&&<div className="warning"><TriangleAlert size={16}/> {current.error}</div>}
 {current.digest&&<><p>Line {current.receipt.line} · Exact replacement</p><pre className="minus">− {current.find}</pre><pre className="plus">+ {current.replace}</pre></>}
 {current.receipt.sha256&&<div className="hash"><span>{current.state==='review'?'Proposed SHA-256':'SHA-256'} · {current.receipt.size} bytes</span><code>{current.receipt.sha256}</code></div>}
 {current.state==='review'&&<p>Approval expires at {time(current.expires)}.</p>}
 <div className="actions">
 {current.state==='review'&&<button disabled={busy} className="primary" onClick={()=>action('/'+current.id+'/approve',{digest:current.digest})}><CheckCircle2 size={16}/>Approve edit</button>}
 {( ['queued','review','approved'].includes(current.state)||(current.state==='running'&&current.operation==='Code'))&&<button disabled={busy} onClick={()=>action('/'+current.id+'/cancel',{})}>Cancel</button>}
 {current.state==='completed'&&current.operation==='GetFile'&&<button className="primary" onClick={()=>download(current)}><Download size={16}/>Download snapshot</button>}
 {current.state==='completed'&&current.operation==='EditFile'&&<p className="hint"><Copy size={15}/>Original backed up locally</p>}
 </div></div></section>}
 </div></div>
 <footer>Local Windows runner · {store.provider} · Slack {store.slack}</footer>
 </main></>
}
createRoot(document.getElementById('root')!).render(<App/>)
