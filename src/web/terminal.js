'use strict';
// The agent can request package installs and backend launches. Only the
// terminal form below forwards user-entered text to PowerShell.
function setupTerminal({current,prepare,changed,show,hide,serverLog,crashed,enabled,taskID}){
 const field=$('command'),view=$('termLog'),online=$('online');
 const wait=ms=>new Promise(r=>setTimeout(r,ms));
 const jobs={server:null,terminal:null};
 let grant='',history=[],pos=0,pending=false,active=null,lines='';
 function sync(){
  const job=jobs.terminal,stdin=job?.kind==='shell';
  $('termTab').classList.toggle('live',!!job);
  $('termStop').disabled=!job;
  $('termSend').textContent=stdin?'Gửi':'Chạy lệnh';
  field.disabled=$('termSend').disabled=!current()||pending||(!stdin&&(!enabled()||!!job));
  $('prompt').textContent=stdin?'stdin ›':'PS ›';
  field.placeholder=!current()?'Mở hoặc tạo dự án trước khi chạy lệnh':stdin?'Nhập dữ liệu cho tiến trình…':'Nhập lệnh PowerShell rồi nhấn Enter';
  online.disabled=pending||!!job||!enabled();
  $('serverBar').hidden=!active;
 }
 function render(){
  const text=(lines+(jobs.terminal?.log||'')).slice(-65536);
  if(view.textContent===text)return;
  const bottom=view.scrollHeight-view.scrollTop-view.clientHeight<35;
  view.textContent=text;
  if(bottom)view.scrollTop=view.scrollHeight;
 }
 function append(text){
  lines=(lines+text).slice(-65536);render();
 }
 function panel(term,expand=true){
  $('console').classList.toggle('folded',!expand);
  $('console').classList.toggle('term',term);
  $('outputTab').classList.toggle('selected',!term);
  $('termTab').classList.toggle('selected',term);
  $('terminal').hidden=$('termActions').hidden=!term;
  if(term){sync();field.focus();view.scrollTop=view.scrollHeight}
 }
 function network(){
  $('localMode').lastChild.textContent=online.checked?'Cho tải gói':'Ngoại tuyến';
  $('localMode').classList.toggle('online',online.checked);
 }
 function reset(){
  history=[];pos=0;lines='';field.value='';online.checked=false;network();
  append('PowerShell · '+(current()?.folder||'Hãy chọn một workspace')+'\nMỗi lệnh mở một phiên mới. Dùng cd để đổi thư mục, ↑ ↓ để xem lại lệnh.\n');
  sync();panel(false,false);
 }
 async function api(action,args={}){
  const p=current();
  let value;
  const task=action==='start'&&args.kind!=='shell'?taskID():'';
  await post('native',{action,name:p.name,rev:p.rev,grant,...args},(k,v)=>{if(k==='native')value=v},undefined,task);
  return value;
 }
 async function trust(){
  if(grant)return;
  if(!confirm('Tin cậy workspace này trong phiên làm việc?\n\n'+current().folder+
      '\n\nLệnh PowerShell, gói, backend và mã do AI tạo hoặc tự sửa sẽ chạy bằng quyền Windows của bạn. Chúng có thể thay đổi tệp ngoài thư mục và truy cập mạng. Chỉ tiếp tục khi bạn tin cậy mã nguồn.'))throw Error('Chưa cho phép chạy mã trên máy.');
  grant=await api('trust');
 }
 function clearPreview(job){
  if(!job||job!==active)return;
  if(job.url)hide();
  active=null;$('serverLink').hidden=true;sync();
 }
 async function release(){
  const prior=grant;
  grant='';jobs.server=jobs.terminal=null;clearPreview(active);
  if(prior)await api('release',{grant:prior}).catch(()=>{});
 }
 window.addEventListener('pagehide',()=>{
  if(taskID())fetch('/task',{method:'POST',headers:{'X-Session':key,'Content-Type':'application/json'},keepalive:true,
    body:JSON.stringify({action:'cancel',id:taskID()})}).catch(()=>{});
  if(!grant)return;
  fetch('/native',{method:'POST',headers:{'X-Session':key,'Content-Type':'application/json'},keepalive:true,
    body:JSON.stringify({action:'release',name:current().name,grant})}).catch(()=>{});
 });
 async function stop(job){
  if(!job||jobs[job.slot]!==job)return;
  job.stopping=true;
  const st=await api('stop',{id:job.id,slot:job.slot});
  if(jobs[job.slot]===job){
   clearPreview(job);
   if(job.slot==='server'){jobs.server=null;serverLog(st.log.replaceAll('\r',''))}
   sync();
  }
 }
 function update(job,st){
  job.log=st.log.replaceAll('\r','');
  if(job.slot==='terminal')render();
  else serverLog(job.log);
  if(job.stopping||st.finished||job.url)return;
  if(job.slot==='server'&&!st.url){
   active=job;$('serverState').textContent=st.phase+'…';sync();return;
  }
  if(st.url&&(job.slot==='server'||!active)){
   active=job;job.url=st.url;
   $('serverLink').hidden=false;
   $('serverLink').textContent=$('serverLink').href=job.url+'/';
   $('serverState').textContent='HTTP '+st.http;
   show(job.url);sync();
  }
 }
 async function watch(job){
  try{
   while(jobs.server===job&&!job.stopping){
    await wait(document.hidden?3000:1100);
    if(jobs.server!==job||job.stopping)return;
    const st=await api('status',{slot:job.slot,id:job.id});
    if(jobs.server!==job||job.stopping)return;
    update(job,st);
    if(st.finished)throw Error(job.log.slice(-1400)||'Server đã thoát.');
   }
  }catch(e){
   if(jobs.server===job&&!job.stopping){
    jobs.server=null;clearPreview(job);crashed(problem(e));
   }
  }
 }
 async function launch(slot,kind,details,signal,opts={}){
  if(jobs[slot])throw Error('Hãy dừng tiến trình đang chạy trước.');
  await trust();
  signal?.throwIfAborted();
  const allowOnline=opts.online!==undefined?!!opts.online:online.checked;
  let st=await api('start',{slot,kind,online:allowOnline,...details});
  const job=jobs[slot]={slot,kind,id:st.id,log:''};
  if(kind==='shell')pending=false;
  const cancel=()=>stop(job).catch(()=>{});
  signal?.addEventListener('abort',cancel);
  if(signal?.aborted)cancel();
  let serving=false;
  try{
   sync();
   if(!opts.quiet&&slot==='terminal'&&!field.disabled)field.focus();
   while(jobs[slot]===job){
    update(job,st);
    if(opts.onOutput)opts.onOutput(job.log);
    if(st.finished)break;
    if(slot==='server'&&st.url&&!job.stopping){
     if(st.http>=500){await stop(job);return 'HTTP '+st.http+'\n'+job.log.slice(-1600)}
     serving=true;watch(job);
     return '';
    }
    await wait(st.url?900:240);
    if(jobs[slot]!==job)break;
    st=await api('status',{id:job.id,slot});
   }
   if(jobs[slot]!==job||job.stopping||signal?.aborted)throw new DOMException('Đã dừng','AbortError');
   if(!st.finished||st.code!==0)return job.log.slice(-1800)||'Tiến trình trả mã '+st.code;
   return '';
  }finally{
   signal?.removeEventListener('abort',cancel);
   if(!serving&&jobs[slot]===job){
    if(!st.finished&&!job.stopping)await stop(job).catch(()=>{});
    clearPreview(job);jobs[slot]=null;
    if(slot==='terminal'){
     append(job.log+'\n'+(job.stopping?'Đã dừng':'Mã thoát '+st.code)+'\n');
     await changed(kind!=='shell');
    }
    sync();
   }
  }
 }
 async function install(kind,command,signal,forceOnline=false){
  if(forceOnline&&!online.checked){online.checked=true;network()}
  panel(true);
  append('› '+kind+' install '+command+(forceOnline?' (online)':'')+'\n');
  const error=await launch('terminal',kind,{command},signal,{online:forceOnline||online.checked});
  if(error)throw Error(error);
 }
 async function runPython(entry,stdin,signal){
  let outText='';
  append('\n› python '+entry+'\n');
  const error=await launch('terminal','python',{entry,text:stdin||''},signal,{
   quiet:true,
   onOutput:s=>{outText=s}
  });
  return {error,output:outText};
 }
 $('termForm').onsubmit=async e=>{
  e.preventDefault();
  const command=field.value;
  if(field.disabled)return;
  if(jobs.terminal){
   const {slot,id}=jobs.terminal;
   try{await api('input',{slot,id,text:command});field.value=''}catch(err){toast(problem(err))}
   return;
  }
  if(!command.trim())return;
  field.value='';
  pending=true;sync();
  try{
   await prepare();
   await trust();
   history.push(command);history=history.slice(-80);pos=history.length;
   append('\nPS › '+command+'\n');
   await launch('terminal','shell',{command});
  }catch(err){
   if(err.name!=='AbortError')append(problem(err)+'\n');
  }finally{pending=false;sync();if(!$('terminal').hidden)field.focus()}
 };
 field.onkeydown=e=>{
  if(jobs.terminal||!['ArrowUp','ArrowDown'].includes(e.key))return;
  e.preventDefault();
  pos=Math.min(history.length,Math.max(0,pos+(e.key==='ArrowUp'?-1:1)));
  field.value=history[pos]||'';
 };
 $('outputTab').onclick=()=>panel(false);
 $('foldConsole').onclick=()=>panel(false,false);
 $('termTab').onclick=()=>panel(true);
 $('termClear').onclick=()=>{lines='';render();field.focus()};
 online.onchange=network;
 $('termStop').onclick=()=>stop(jobs.terminal).catch(e=>toast(problem(e)));
 $('stopServer').onclick=()=>stop(active).catch(e=>toast(problem(e)));
 document.addEventListener('keydown',e=>{
  if(!document.body.classList.contains('agent')||!e.ctrlKey)return;
  if(e.code==='Backquote'){e.preventDefault();panel($('terminal').hidden)}
  if(e.key==='c'&&e.target===field&&field.selectionStart===field.selectionEnd&&jobs.terminal){
   e.preventDefault();$('termStop').click();
  }
 });
 async function runCommand(command,signal){
  panel(true);
  await prepare();
  append('\nPS › '+command+'\n');
  let captured='';
  const before=lines.length;
  const error=await launch('terminal','shell',{command},signal);
  captured=lines.slice(before).trim();
  return {error,output:captured.slice(-2500)};
 }
 reset();
 return {sync,install,runPython,runCommand,reset,release,panel,stop:()=>stop(jobs.server),
  check:path=>api('check',{slot:'server',id:jobs.server?.id,text:path}),
  start:(kind,entry,signal)=>launch('server',kind,{entry},signal)};
}
