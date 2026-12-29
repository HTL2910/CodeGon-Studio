'use strict';
// Keep the model's view small. Only an exact, unique excerpt can be replaced.
const planning=(()=>{
 const id=/[A-Za-z_$][\w$]+/g;
 const words=s=>new Set(s.match(id)||[]);
 const identifier=/^\s*(?:(?:async\s+)?(?:def|function)|class|const|let|var)\s+([\w$]+)/;
 const ignored=new Set(['def','class','function','const','let','var','from','import','return','print','main','file','error','line','python','html','javascript','node','flask','express']);
 function route(files,target,q,mode,canUse4B){
  const names=Object.keys(files);
  const count=names.filter(n=>q.includes(n)).length;
  const complex=count>1||/nhiều (tệp|file)|refactor|kiến trúc|tái cấu trúc|multi[- ]file|toàn bộ dự án/i.test(q)
    ||(files[target]?.length||0)>4500||names.length>6;
  return canUse4B&&complex;
 }
 function pickRange(name,src,query,error){
  const lines=src.split('\n');
  const tokens=words(query+' '+error);
  const trace=error.split('\n').reverse().find(l=>l.includes(name)&&/line\s+\d+/.test(l));
  const row=trace?Number(trace.match(/line\s+(\d+)/)[1])-1:-1;
  let best=0,score=0;
  for(let i=0;i<lines.length;i++){
   const line=lines[i],sym=line.match(identifier)?.[1];
   let s=i===row?100:0;
   if(sym&&tokens.has(sym))s+=35;
   for(const w of words(line))if(!ignored.has(w)&&tokens.has(w))s+=1;
   if(s>score){score=s;best=i}
  }
  if(!score)throw Error('Chưa xác định được đoạn cần sửa trong '+name+'. Hãy nêu tên hàm hoặc biến.');
  // Prefer one whole top-level Python function or class. Comments, imports
  // and other definitions outside it will never be written by the model.
  if(name.endsWith('.py')){
   let start=best;
   while(start>0&&(/^\s/.test(lines[start])||!lines[start].trim()))start--;
   const symbol=lines[start].match(/^(?:async\s+)?(?:def|class)\s+(\w+)/)?.[1];
   if(symbol){
    let end=start+1;
    while(end<lines.length&&(!lines[end].trim()||/^\s/.test(lines[end])))end++;
    while(end>start+1&&!lines[end-1].trim())end--;
    if(lines.slice(start,end).join('\n').length<1800)return range(start,end,symbol);
   }
  }
  let start=Math.max(0,best-6),end=Math.min(lines.length,best+7);
  while(start<best&&/^\s*$/.test(lines[start]))start++;
  while(end>best+1&&/^\s*$/.test(lines[end-1]))end--;
  return range(start,end,'');
  function range(a,b,symbol){
   const part=lines.slice(a,b).join('\n');
   if(part.length>2400||!part.trim()||src.indexOf(part)!==src.lastIndexOf(part))
    throw Error('Đoạn mã trong '+name+' quá dài hoặc bị lặp. Chưa ghi thay đổi.');
   return {start:a,end:b,part,symbol};
  }
 }
 function context(files,target,selected,q,error,quality){
  const max=quality?12000:4900;
  const queryWords=words(q+' '+error),focus=new Set([target,selected].filter(Boolean));
  const order=Object.keys(files).filter(n=>files[n]).map(name=>{
   let rank=(name===target?40:0)+(name===selected?15:0);
   if(q.includes(name)||error.includes(name)){focus.add(name);rank+=100}
   const stem=name.split('/').pop().split('.')[0];
   if((files[target]||'').includes(stem))rank+=12;
   const matches=new Set();
   for(const w of words(files[name]))if(!ignored.has(w)&&queryWords.has(w))matches.add(w);
   return {name,rank:rank+Math.min(10,matches.size)};
  }).sort((a,b)=>b.rank-a.rank);
  const ranges=new Map(),used=[];
  let text='';
  for(const {name,rank} of order){
   const src=files[name];
   if(!rank&&used.length>=4)continue;
   let range=null;
   if(src.length>2500||src.length+text.length+60>max){
    if(!focus.has(name)&&rank<10)continue;
    try{range=pickRange(name,src,q,error)}
    catch(e){if(focus.has(name)&&!used.length)throw e;continue}
   }
   const code=range?range.part:src;
   const ext=name.split('.').pop();
   const lang={py:'python',js:'javascript',cjs:'javascript',mjs:'javascript'}[ext]||ext;
   const block='\n'+(range?'EXCERPT (return only this section, lines '+(range.start+1)+'–'+range.end+')\n':'')+
    '\x60\x60\x60'+lang+' '+name+'\n'+code.trimEnd()+'\n\x60\x60\x60\n';
   if(text.length+block.length<=max){
    text+=block;used.push(name);
    if(range)ranges.set(name,range);
   }
  }
  return {text,used,ranges};
 }
 function merge(src,range,replacement){
  const lines=src.split('\n'),current=lines.slice(range.start,range.end).join('\n');
  if(current!==range.part||src.indexOf(current)!==src.lastIndexOf(current))throw Error('Đoạn mã đã thay đổi.');
  const next=replacement.trimEnd().split('\n');
  if(range.symbol){
   if(next[0].match(identifier)?.[1]!==range.symbol||next.slice(1).some(s=>s.trim()&&!/^\s/.test(s)))
    throw Error('Bản sửa vượt phạm vi hàm '+range.symbol+'.');
  }else if(next[0].trimEnd()!==current.split('\n')[0].trimEnd()||next.at(-1).trimEnd()!==current.split('\n').at(-1).trimEnd()){
   throw Error('Bản sửa đã thay đổi dòng mốc của đoạn mã.');
  }
  return [...lines.slice(0,range.start),...next,...lines.slice(range.end)].join('\n');
 }
 function normalizedError(s){
  return s.replace(/\r/g,'').replace(/(?:line |:\d+:|127\.0\.0\.1:)\d+/gi,'#').split('\n')
   .filter(x=>x.trim()&&!/^(\s*File |Traceback|exit status|› |127\.0\.0\.1)/.test(x)).slice(-2).join(' ').slice(-260);
 }
 function editFile(files,q,error,target){
  const names=Object.keys(files);
  const mentioned=names.filter(n=>q.includes(n)).sort((a,b)=>q.indexOf(a)-q.indexOf(b));
  if(mentioned.length&&/(?:chỉ\s+(?:sửa|đổi|thay|cập nhật)|(?:edit|change|modify)\s+only)/i.test(q))return mentioned[0];
  if(mentioned.length===1&&names.length>1&&!error&&/(sửa|đổi|fix|edit|update)/i.test(q)&&!/thêm tệp|tạo|create|add /i.test(q))return mentioned[0];
  return '';
 }
 function matchesOwner(files,expected,code){
  const symbol=code.split('\n').map(s=>s.match(identifier)?.[1]).find(Boolean);
  if(!symbol)return false;
  const owners=Object.keys(files).filter(n=>files[n].split('\n').some(l=>l.match(identifier)?.[1]===symbol));
  return owners.length===1&&owners[0]===expected;
 }
 function preserveTests(src,next){
  const lines=next.split('\n'),saved=src.split('\n').filter(l=>/^\s*assert\s/.test(l));
  const normalize=s=>s.trimEnd().replace(/(["'])(?:\\.|(?!\1).)*\1| *([=<>!+\-*/%(),:]+) */g,(m,quote,op)=>quote?m:op);
  let offset=0;
  for(const line of saved){
   const found=lines.findIndex((s,i)=>i>=offset&&normalize(s)===normalize(line));
   if(found<0)throw Error('Bản sửa làm mất kiểm thử assert.');
   lines[found]=line;offset=found+1;
  }
  return lines.join('\n');
 }
 function suggestedCall(files,error){
  // Trust neither an arbitrary trace nor a fuzzy guess. Only change a
  // single call of a project function that CPython itself identified.
  const hint=error.trimEnd().match(/NameError: name '([A-Za-z_]\w*)' is not defined\. Did you mean: '([A-Za-z_]\w*)'\?$/);
  const trace=[...error.matchAll(/File "(?:\/work\/)?([^"]+\.py)", line (\d+)/g)].at(-1);
  if(!hint||!trace)return;
  const [,wrong,right]=hint,[,file,row]=trace;
  if(!Object.hasOwn(files,file)||!new RegExp('^def '+right+'\\s*\\(','m').test(files[file]))return;
  const lines=files[file].split('\n'),line=lines[Number(row)-1];
  if(!line||/["'#]|^\s*assert\b/.test(line))return;
  const calls=new RegExp('(?<![.\\w])'+wrong+'(?=\\s*\\()','g');
  if(line.match(calls)?.length!==1)return;
  lines[row-1]=line.replace(calls,right);
  return {[file]:lines.join('\n')};
 }
 function requestedIds(request){
  // Only explicit HTML identifiers from the user's request, never model output.
  const ids=new Set();
  for(const m of request.matchAll(/\bid(?:\s*[:=]\s*|\s+(?:là\s+)?)["'\x60]?([A-Za-z_][A-Za-z0-9_-]{0,70})(?![\p{L}\p{N}_-])/giu)){
   ids.add(m[1]);
  }
  return [...ids].slice(0,12);
 }
 return {route,context,merge,normalizedError,editFile,matchesOwner,preserveTests,suggestedCall,requestedIds};
})();
