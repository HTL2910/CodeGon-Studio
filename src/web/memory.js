'use strict';
// At most one project's conversations are resident. Switching scopes drains the
// pending write before replacing the thread list, even for a newly created repo.
const ledger=(()=>{
 let scope='',version='',ready=false,dirty=false,timer=0,writing=null,disabled=false;
 let recent=[],folders=new Map();
 const label=id=>(folders.get(id)||id).split(/[\\/]/).pop();
 async function request(action,options={}){
  let result;
  await post('history',{action,...options},(k,v)=>{if(k==='history')result=v});
  return result;
 }
 async function init(){
  const info=await request('init');
  recent=info.recent||[];
  folders=new Map(Object.entries(info.folders));
  const prefs=info.settings||{};
  model.value=prefs.model||'auto';
  limit.value=prefs.limit||'1024';
  if(!model.value)model.value='auto';
  if(!limit.value)limit.value='1024';
  $('readOnly').checked=!!prefs.readOnly;
  if($('thinking'))$('thinking').checked=!!prefs.thinking;
  if($('agentAuto'))$('agentAuto').checked=!!prefs.agentAuto;
  window.gonTheme?.set(prefs.theme==='dark'?'dark':'light');
  return {active:info.active||'',coding:!!prefs.coding};
 }
 function body(){
  return {action:'save',scope,version,
   settings:{model:model.value,limit:limit.value,coding:document.body.classList.contains('agent'),readOnly:$('readOnly').checked,thinking:!!$('thinking')?.checked,agentAuto:!!$('agentAuto')?.checked,theme:window.gonTheme?.get()||'light'},
   data:{id:chat.id,chats,workspace:window.gonAgent?.memo()}};
 }
 function warn(err){
  $('saveWarning').hidden=false;
  $('saveWarning').textContent='Chưa lưu lịch sử. '+problem(err);
 }
 async function flush(){
  clearTimeout(timer);
  if(!ready||disabled)return;
  while(writing)await writing;
  if(!dirty)return;
  dirty=false;
  writing=request('save',body()).then(v=>{
   version=v;$('saveWarning').hidden=true;
  }).catch(err=>{dirty=true;warn(err);throw err}).finally(()=>{writing=null});
  await writing;
  if(dirty)await flush();
 }
 function mark(delay=90){
  if(!ready||disabled||closed)return;
  dirty=true;clearTimeout(timer);
  timer=setTimeout(()=>flush().catch(()=>{}),delay);
 }
 function leave(){
  if(!ready||disabled||closed||!dirty||writing)return;
  clearTimeout(timer);
  const text=JSON.stringify(body());
  if(new Blob([text]).size<63000)fetch('/history',{method:'POST',keepalive:true,
   headers:{'X-Session':key,'Content-Type':'application/json'},body:text}).catch(()=>{});
 }
 async function enter(id,folder,carry){
  if(ready&&scope===id)return null;
  const record=await request('load',{scope:id});
  const data=record.data||{};
  const incoming=data.chats||[];
  if(!Array.isArray(incoming)||incoming.some(c=>typeof c.id!=='string'||!Array.isArray(c.turns)||c.turns.some(t=>typeof t.q!=='string'))){
   throw Error('Lịch sử dự án không hợp lệ. Gọn giữ nguyên tệp đã lưu.');
  }
  if(ready){
   const moving=carry&&chat.turns.at(-1)===carry;
   if(moving)chat.turns.pop();
   try{mark();await flush()}catch(e){if(moving)chat.turns.push(carry);throw e}
  }
  scope=id;version=record.version||'';ready=true;
  if(id){
   if(folder)folders.set(id,folder);
   recent=[id,...recent.filter(x=>x!==id)];
  }
  chats.splice(0,chats.length,...incoming);
  for(const c of chats){
   c.projectID=scope||undefined;
   for(const t of c.turns){
    if(t.live){
     t.live=false;t.stopped=true;
     if(t.tool)t.err='Tác vụ đã ngắt. Hãy kiểm tra tệp trước khi tiếp tục.';
    }
    if(Array.isArray(t.tools))for(const tc of t.tools)if(tc.status==='running'){tc.status='error';tc.badge='Đã ngắt'}
   }
  }
  if(!chats.length)chats.push(emptyChat(scope));
  chat=chats.find(c=>c.id===data.id)||chats[0];
  if(carry)chat.turns.push(carry);
  query.value=chat.draft||'';
  $('findChat').value='';pinned=true;
  return data.workspace||{};
 }
 function draw(){
  const active=!!scope;
  $('projectHeading').hidden=!active;
  $('historyTitle').textContent=active?label(scope):'';
  $('historyTitle').title=folders.get(scope)||'';
  $('recents').textContent=active?'Hội thoại trong dự án':'Gần đây';
  const items=$('recentProjects');
  items.replaceChildren();
  const names=recent.filter(id=>id!==scope);
  if(!names.length&&!active)return;
  if(active)items.append(control('chat','Chat chung',()=>window.gonAgent.visit(''),'jump',true));
  for(const id of names.slice(0,6)){
   const button=control('folder',folders.get(id)||label(id),()=>window.gonAgent.visit(id),'jump');
   const text=el('span','',label(id));
   if(recent.some(other=>other!==id&&label(other)===label(id)))text.textContent+=' · '+(folders.get(id)||'').split(/[\\/]/).at(-2);
   button.append(text);items.append(button);
  }
 }
 function disable(err){disabled=true;warn(err)}
 return {init,enter,draw,flush,mark,leave,disable,label,get ready(){return ready},
  get scope(){return scope},get recent(){return recent},get folders(){return folders}};
})();
