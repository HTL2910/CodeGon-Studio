'use strict';
// Agentic tool schemas, safe execution wrappers, and bounded multi-step loop.
window.gonTools=(()=>{
 const READ_TOOLS=[
  {type:'function',function:{
   name:'list_files',
   description:'List files and folders in the open project.',
   parameters:{type:'object',properties:{},required:[]}
  }},
  {type:'function',function:{
   name:'read_file',
   description:'Read lines from a project file (max 120 lines per call).',
   parameters:{
    type:'object',
    properties:{
     path:{type:'string',description:'Relative file path'},
     start_line:{type:'integer',description:'1-based start line'},
     end_line:{type:'integer',description:'1-based end line'}
    },
    required:['path']
   }
  }},
  {type:'function',function:{
   name:'search_code',
   description:'Case-insensitive text search across project files.',
   parameters:{
    type:'object',
    properties:{
     query:{type:'string',description:'Search text'},
     path:{type:'string',description:'Optional path prefix'}
    },
    required:['query']
   }
  }}
 ];

 const AGENT_TOOLS=[
  ...READ_TOOLS,
  {type:'function',function:{
   name:'edit_file',
   description:'Replace one exact unique text snippet in a project file.',
   parameters:{
    type:'object',
    properties:{
     path:{type:'string',description:'Relative file path'},
     old_text:{type:'string',description:'Exact existing text to replace'},
     new_text:{type:'string',description:'Replacement text'}
    },
    required:['path','old_text','new_text']
   }
  }},
  {type:'function',function:{
   name:'write_file',
   description:'Create or overwrite a project file with full UTF-8 text.',
   parameters:{
    type:'object',
    properties:{
     path:{type:'string',description:'Relative file path'},
     content:{type:'string',description:'Full file content'}
    },
    required:['path','content']
   }
  }},
  {type:'function',function:{
   name:'delete_file',
   description:'Delete an existing file from the project (supports Undo).',
   parameters:{
    type:'object',
    properties:{
     path:{type:'string',description:'Relative file path to delete'}
    },
    required:['path']
   }
  }},
  {type:'function',function:{
   name:'mkdir',
   description:'Create a new directory inside the project.',
   parameters:{
    type:'object',
    properties:{
     path:{type:'string',description:'Relative folder path to create'}
    },
    required:['path']
   }
  }},
  {type:'function',function:{
   name:'run_project',
   description:'Run the project or a Python/HTML/Flask/Node file and inspect output. Use runtime="native" for third-party Python packages.',
   parameters:{
    type:'object',
    properties:{
     file:{type:'string',description:'Optional entry file path'},
     runtime:{type:'string',enum:['auto','pyodide','native'],description:'Python runtime: auto, pyodide, or native Python 3.13'}
    },
    required:[]
   }
  }},
  {type:'function',function:{
   name:'install_package',
   description:'Install Python (pip) or Node.js (npm) packages into the project (requires user confirmation).',
   parameters:{
    type:'object',
    properties:{
     manager:{type:'string',enum:['pip','npm'],description:'Package manager'},
     packages:{type:'string',description:'Space-separated package names (e.g. "moviepy pillow")'},
     online:{type:'boolean',description:'Allow downloading packages from PyPI or npm'}
    },
    required:['manager','packages']
   }
  }},
  {type:'function',function:{
   name:'run_command',
   description:'Run a PowerShell command in the project folder (requires user confirmation).',
   parameters:{
    type:'object',
    properties:{
     command:{type:'string',description:'PowerShell command to execute'}
    },
    required:['command']
   }
  }}
 ];

 const PY_STDLIB=new Set([
  'abc','aifc','argparse','array','ast','asyncio','atexit','audioop','base64','bdb','binascii','bisect','builtins',
  'bz2','calendar','cgi','cgitb','chunk','cmath','cmd','code','codecs','codeop','collections','colorsys','compileall',
  'concurrent','configparser','contextlib','contextvars','copy','copyreg','cProfile','csv','dataclasses','datetime',
  'dbm','decimal','difflib','dis','doctest','email','encodings','enum','errno','faulthandler','filecmp','fileinput',
  'fnmatch','fractions','ftplib','functools','gc','getopt','getpass','gettext','glob','graphlib','gzip','hashlib',
  'heapq','hmac','html','http','idlelib','imaplib','importlib','inspect','io','ipaddress','itertools','json','keyword',
  'lib2to3','linecache','locale','logging','lzma','mailbox','marshal','math','mimetypes','mmap','modulefinder','msvcrt',
  'netrc','numbers','operator','optparse','os','pathlib','pdb','pickle','pickletools','pkgutil','platform','plistlib',
  'poplib','posixpath','pprint','profile','pstats','pty','py_compile','pyclbr','pydoc','queue','quopri','random','re',
  'reprlib','rlcompleter','runpy','sched','secrets','select','selectors','shelve','shlex','shutil','signal','site',
  'smtplib','socketserver','sqlite3','stat','statistics','string','stringprep','struct','symtable','sys','sysconfig',
  'tabnanny','tarfile','telnetlib','tempfile','test','textwrap','threading','time','timeit','token','tokenize','tomllib',
  'trace','traceback','tracemalloc','tty','turtle','turtledemo','types','typing','unicodedata','unittest','urllib','uu',
  'uuid','venv','warnings','wave','weakref','webbrowser','winreg','winsound','wsgiref','xml','xmlrpc','zipapp',
  'zipfile','zipimport','zlib','zoneinfo','_thread','__future__'
 ]);
 const PY_NATIVE_STDLIB=new Set(['subprocess','socket','multiprocessing','tkinter','ctypes','ssl']);
 const PYPI_MAP={
  PIL:'Pillow',cv2:'opencv-python',sklearn:'scikit-learn',yaml:'PyYAML',bs4:'beautifulsoup4',
  dotenv:'python-dotenv',Crypto:'pycryptodome',fitz:'PyMuPDF',skimage:'scikit-image',dateutil:'python-dateutil'
 };

 function mapPyPackage(mod){
  const top=String(mod||'').split('.')[0].trim();
  return PYPI_MAP[top]||top;
 }

 function needsNativePython(files,entryFile=''){
  const all=files||{};
  const locals=new Set();
  for(const name of Object.keys(all)){
   const parts=name.split('/');
   if(parts.length>1)locals.add(parts[0]);
   if(name.toLowerCase().endsWith('.py'))locals.add(parts[0].replace(/\.py$/i,''));
  }
  const req=String(all['requirements.txt']||'').split('\n').map(l=>l.trim()).filter(l=>l&&!l.startsWith('#'));
  let native=req.length>0;
  const pkgs=new Set();
  const targets=entryFile&&all[entryFile]?[entryFile,...Object.keys(all).filter(n=>n!==entryFile&&n.toLowerCase().endsWith('.py'))]:Object.keys(all).filter(n=>n.toLowerCase().endsWith('.py'));
  for(const name of targets){
   const src=String(all[name]||'');
   for(const line of src.split('\n')){
    const clean=line.replace(/#.*$/,'').trim();
    if(!clean)continue;
    let m=clean.match(/^from\s+([A-Za-z_][\w.]*)\s+import\b/);
    if(m){
     const top=m[1].split('.')[0];
     if(PY_NATIVE_STDLIB.has(top))native=true;
     else if(!PY_STDLIB.has(top)&&!locals.has(top)){native=true;pkgs.add(mapPyPackage(top))}
     continue;
    }
    m=clean.match(/^import\s+(.+)$/);
    if(m){
     for(const item of m[1].split(',')){
      const top=item.trim().split(/\s+/)[0].split('.')[0];
      if(!top||!/^[A-Za-z_]\w*$/.test(top))continue;
      if(PY_NATIVE_STDLIB.has(top))native=true;
      else if(!PY_STDLIB.has(top)&&!locals.has(top)){native=true;pkgs.add(mapPyPackage(top))}
     }
    }
   }
  }
  return {native,packages:[...pkgs]};
 }

 function diagnoseError(err,mode='',ctx={}){
  const text=String(err||'').trim();
  if(!text)return null;
  if(/No matching distribution found|Could not find a version|\b(?:ENOTCACHED|EAI_AGAIN|ENOTFOUND)\b/i.test(text)){
   const isNpm=/ENOTCACHED|npm ERR!/i.test(text)||mode==='node';
   return {
    kind:'env_limit',
    manager:isNpm?'npm':'pip',
    title:'Chưa thể tải gói vì đang ngoại tuyến hoặc không tìm thấy bản phân phối',
    summary:'Workspace đang chặn tải gói online hoặc thiếu kết nối mạng. Bạn có thể cho phép cài lại có mạng (online) hoặc kiểm tra tên gói.',
    actions:[
     {id:'install_online',label:'Thử cài lại có mạng (online)',manager:isNpm?'npm':'pip',pkg:ctx.pkg||''},
     {id:'agent_fix',label:'Cho Agent tự xử lý'}
    ]
   };
  }
  const pyMod=text.match(/(?:ModuleNotFoundError|ImportError):\s*No module named ['"]([^'"]+)['"]/i);
  if(pyMod){
   const rawMod=pyMod[1].trim();
   const pkg=mapPyPackage(rawMod);
   const actions=[];
   if(rawMod==='moviepy.editor'&&ctx.runtime==='native'){
    actions.push({id:'agent_fix',label:'Cho Agent sửa sang MoviePy v2'});
    actions.push({id:'install_and_run',label:'Cài moviepy & chạy Python 3.13',manager:'pip',pkg:'moviepy'});
    if(ctx.canUndo)actions.push({id:'undo',label:'Hoàn tác'});
    return {
     kind:'missing_package',pkg:'moviepy',manager:'pip',
     title:'Không tìm thấy module moviepy.editor',
     summary:'MoviePy v2 đã bỏ nhánh `moviepy.editor` (chuyển sang `from moviepy import ...`), hoặc gói `moviepy` chưa được cài trong Python 3.13. Chọn một thao tác bên dưới để xử lý ngay.',
     actions
    };
   }
   actions.push({id:'install_and_run',label:'Cài '+pkg+' & chạy Python 3.13',manager:'pip',pkg});
   if(ctx.runtime!=='native')actions.push({id:'run_native',label:'Chạy trên Python 3.13 thật'});
   actions.push({id:'agent_fix',label:'Cho Agent tự xử lý'});
   if(ctx.canUndo)actions.push({id:'undo',label:'Hoàn tác'});
   return {
    kind:'missing_package',pkg,manager:'pip',
    title:'Thiếu thư viện Python: '+pkg,
    summary:ctx.runtime==='native'
     ?'Thư viện `'+pkg+'` chưa được cài trong môi trường Python 3.13 của dự án này. Bấm nút bên dưới để cài trực tiếp và chạy lại.'
     :'Môi trường Pyodide trong trình duyệt chỉ hỗ trợ thư viện chuẩn. Hãy cài `'+pkg+'` và chạy bằng Python 3.13 thật trên máy.',
    actions
   };
  }
  const nodeMod=text.match(/Cannot find module ['"]([^./'"][^'"]*)['"]/i);
  if(nodeMod){
   const pkg=nodeMod[1].startsWith('@')?nodeMod[1].split('/').slice(0,2).join('/'):nodeMod[1].split('/')[0];
   const actions=[
    {id:'install_and_run',label:'Cài '+pkg+' & chạy lại',manager:'npm',pkg},
    {id:'agent_fix',label:'Cho Agent tự xử lý'}
   ];
   if(ctx.canUndo)actions.push({id:'undo',label:'Hoàn tác'});
   return {
    kind:'missing_package',pkg,manager:'npm',
    title:'Thiếu gói Node.js: '+pkg,
    summary:'Dự án Node.js đang cần gói `'+pkg+'` nhưng chưa có trong `node_modules`. Bấm bên dưới để chạy `npm install '+pkg+'` và chạy lại.',
    actions
   };
  }
  const asset=text.match(/FileNotFoundError:[^'\n]*['"]([^'"]+)['"]|No such file or directory:\s*['"]([^'"]+)['"]|ENOENT:[^'\n]*open ['"]([^'"]+)['"]|MoviePy error: the file ([^\s]+) could not be found/i);
  if(asset){
   const file=asset[1]||asset[2]||asset[3]||asset[4]||'';
   const actions=[
    {id:'agent_asset',label:'Cho Agent tạo tệp mẫu / sửa đường dẫn',file},
    {id:'agent_fix',label:'Cho Agent tự xử lý'}
   ];
   if(ctx.canUndo)actions.push({id:'undo',label:'Hoàn tác'});
   return {
    kind:'missing_asset',file,
    title:'Thiếu tệp đầu vào: '+file,
    summary:'Chương trình cần đọc tệp `'+file+'` trong thư mục dự án nhưng tệp chưa tồn tại. Đây là thiếu dữ liệu đầu vào, không phải lỗi cú pháp mã.',
    actions
   };
  }
  if(/để giữ RAM|hết 10 phút|giới hạn tiến trình Windows/i.test(text)){
   return {
    kind:'env_limit',
    title:'Tiến trình chạm giới hạn tài nguyên Windows',
    summary:'Gọn đã tự dừng tiến trình để bảo vệ RAM và độ ổn định của máy. Hãy rút gọn dữ liệu xử lý hoặc nhờ Agent tối ưu nhẹ hơn.',
    actions:[{id:'agent_fix',label:'Cho Agent tối ưu nhẹ hơn'}]
   };
  }
  return null;
 }

 function cleanPath(p){
  let s=String(p||'').trim().replaceAll('\\','/').replace(/^\.\//,'');
  if(!s||s.includes('..'))return s.replace(/^\/+/,'');
  const proj=window.gonAgent?.getProject?.();
  if(proj?.folder){
   const folder=proj.folder.replaceAll('\\','/').replace(/\/+$/,'');
   const sLow=s.toLowerCase(),fLow=folder.toLowerCase();
   if(sLow===fLow)return '';
   if(sLow.startsWith(fLow+'/'))s=s.slice(folder.length+1);
   else{
    const folderName=folder.split('/').pop()||'';
    const fnLow=folderName.toLowerCase();
    const files=proj.files||{},dirs=proj.dirs||[];
    if(fnLow&&!Object.hasOwn(files,s)&&!dirs.includes(s)){
     if(sLow===fnLow||sLow.endsWith('/'+fnLow))return '';
     const marker='/'+fnLow+'/';
     const idx=sLow.lastIndexOf(marker);
     if(idx>=0){
      const rel=s.slice(idx+marker.length);
      if(Object.hasOwn(files,rel)||dirs.includes(rel)||/^[a-zA-Z]:\/|^\/|\/projects\//i.test(s))s=rel;
     }else if(sLow.startsWith(fnLow+'/')){
      const rel=s.slice(fnLow.length+1);
      if(Object.hasOwn(files,rel)||dirs.includes(rel))s=rel;
     }
    }
   }
  }
  return s.replace(/^\/+/,'');
 }

 function parseArgs(raw){
  if(raw&&typeof raw==='object')return raw;
  const s=String(raw||'').trim();
  if(!s)return {};
  return JSON.parse(s);
 }

 function buildDiff(oldText,newText){
  const a=String(oldText||'').replace(/\r\n/g,'\n').split('\n');
  const b=String(newText||'').replace(/\r\n/g,'\n').split('\n');
  let head=0;
  while(head<a.length&&head<b.length&&a[head]===b[head])head++;
  let tail=0;
  while(tail<a.length-head&&tail<b.length-head&&a[a.length-1-tail]===b[b.length-1-tail])tail++;
  const lines=[];
  if(head>0)lines.push('  '+a[head-1]);
  for(let i=head;i<a.length-tail;i++)lines.push('- '+a[i]);
  for(let i=head;i<b.length-tail;i++)lines.push('+ '+b[i]);
  if(tail>0)lines.push('  '+a[a.length-tail]);
  const joined=lines.join('\n');
  return joined.length>2400?joined.slice(0,2400)+'\n…':joined;
 }

 function describeCall(name,args){
  const p=cleanPath(args?.path||args?.file||'');
  if(name==='list_files')return {label:'Liệt kê tệp dự án',target:''};
  if(name==='read_file'){
   const s=Number(args?.start_line)||0,e=Number(args?.end_line)||0;
   const span=s&&e?':'+s+'–'+e:s?':'+s+'+':'';
   return {label:'Đọc '+(p||'tệp')+span,target:p};
  }
  if(name==='search_code'){
   const q=String(args?.query||'').slice(0,48);
   return {label:'Tìm “'+q+'”'+(p?' trong '+p:''),target:q};
  }
  if(name==='edit_file')return {label:'Sửa '+(p||'tệp'),target:p};
  if(name==='write_file')return {label:'Ghi '+(p||'tệp'),target:p};
  if(name==='delete_file')return {label:'Xóa '+(p||'tệp'),target:p};
  if(name==='mkdir')return {label:'Tạo thư mục '+(p||''),target:p};
  if(name==='run_project')return {label:'Chạy '+(p||'dự án')+(args?.runtime==='native'?' (Python 3.13)':''),target:p};
  if(name==='install_package')return {label:'Cài gói '+String(args?.manager||'pip')+': '+String(args?.packages||'').slice(0,48),target:String(args?.packages||'')};
  if(name==='run_command'){
   const cmd=String(args?.command||'').trim().slice(0,60);
   return {label:'Lệnh: '+cmd,target:cmd};
  }
  return {label:name||'Công cụ',target:''};
 }

 function formatArgsPreview(name,args){
  if(!args||typeof args!=='object')return '';
  if(name==='list_files')return '';
  if(name==='read_file'){
   const bits=[args.path];
   if(args.start_line||args.end_line)bits.push('dòng '+(args.start_line||1)+'–'+(args.end_line||'…'));
   return bits.filter(Boolean).join(' · ');
  }
  if(name==='search_code')return 'query='+(args.query||'')+(args.path?' · path='+args.path:'');
  if(name==='edit_file'||name==='write_file'||name==='delete_file'||name==='mkdir')return cleanPath(args.path||'');
  if(name==='run_project')return (cleanPath(args.file||'')||'tệp mặc định')+(args.runtime?' · '+args.runtime:'');
  if(name==='install_package')return (args.manager||'pip')+' install '+(args.packages||'')+(args.online?' (online)':'');
  if(name==='run_command')return String(args.command||'').trim();
  return JSON.stringify(args).slice(0,200);
 }

 async function executeTool(name,rawArgs,ctx){
  const agent=window.gonAgent;
  if(!agent||!agent.getProject()){
   return {output:'Chưa có dự án nào đang mở.',error:true,badge:'Chưa mở'};
  }
  let args;
  try{args=parseArgs(rawArgs)}
  catch{
   const hint=name==='write_file'||name==='edit_file'
    ?'Tham số JSON bị cắt hoặc không hợp lệ (có thể do nội dung quá dài). Hãy tách thành các tệp ngắn gọn hơn (ví dụ index.html, style.css, app.js dưới 100 dòng mỗi tệp) và gọi lại '+name+'.'
    :'Tham số JSON không hợp lệ cho công cụ '+name+'. Hãy kiểm tra lại định dạng JSON và gọi lại.';
   return {output:hint,detail:hint,error:true,badge:'Lỗi JSON'};
  }
  const desc=describeCall(name,args);
  try{
   if(name==='list_files'){
    const res=await agent.projectApi('list_files');
    const folder=res?.folder||agent.getProject()?.folder||'';
    const files=res?.files||[];
    const dirs=res?.dirs||[];
    const dirtyPath=agent.isDirty()?agent.getSelected():'';
    const lines=[];
    if(folder)lines.push('Thư mục dự án (fullpath): '+folder);
    if(dirs.length)lines.push('Thư mục con: '+dirs.join(', '));
    for(const f of files){
     const mark=f.path===dirtyPath?' (chưa lưu)':'';
     lines.push(f.path+' ('+f.lines+' dòng)'+mark);
    }
    if(!files.length&&!dirs.length)lines.push('(Thư mục dự án đang trống)');
    const out=lines.join('\n').slice(0,2000);
    return {label:desc.label,output:out,detail:out,badge:files.length+' tệp'};
   }

   if(name==='read_file'){
    const p=cleanPath(args.path);
    if(!p)return {label:desc.label,output:'Thiếu tham số path.',error:true,badge:'Lỗi'};
    const startReq=Number.isFinite(Number(args.start_line))?Math.trunc(Number(args.start_line)):0;
    const endReq=Number.isFinite(Number(args.end_line))?Math.trunc(Number(args.end_line)):0;
    const projFolder=agent.getProject()?.folder||'';
    const fallbackFull=projFolder?projFolder.replace(/[\\/]+$/,'')+'\\'+p.replaceAll('/','\\'):p;
    if(p===agent.getSelected()&&agent.isDirty()){
     const all=agent.getEditorSource().replace(/\r\n/g,'\n').split('\n');
     const total=all.length;
     const s=Math.max(1,startReq||1);
     const e=Math.min(total,Math.max(s,Math.min(endReq||s+119,s+119)));
     const numbered=[];
     for(let i=s;i<=e;i++)numbered.push('L'+i+': '+all[i-1]);
     const truncated=e<total;
     let out=fallbackFull+' (chưa lưu trong trình soạn thảo, dòng '+s+'–'+e+'/'+total+')\n'+numbered.join('\n');
     if(out.length>4000)out=out.slice(0,4000)+'\n… (đã rút gọn)';
     else if(truncated)out+='\n… (còn '+(total-e)+' dòng, gọi read_file với start_line='+(e+1)+' để đọc tiếp)';
     return {label:'Đọc '+p+':'+s+'–'+e,output:out,detail:out,badge:(e-s+1)+' dòng'};
    }
    const res=await agent.projectApi('read_file',{path:p,startLine:startReq,endLine:endReq});
    const fullPath=res?.fullPath||fallbackFull;
    const total=res?.totalLines||0;
    if(!total){
     const out=fullPath+' (tệp trống)';
     return {label:'Đọc '+p,output:out,detail:out,badge:'0 dòng'};
    }
    const rawLines=String(res?.content||'').replace(/\r\n/g,'\n').split('\n');
    const s=res?.startLine||1,e=res?.endLine||s+rawLines.length-1;
    const numbered=rawLines.map((line,idx)=>'L'+(s+idx)+': '+line);
    let out=fullPath+' (dòng '+s+'–'+e+'/'+total+')\n'+numbered.join('\n');
    if(out.length>4000)out=out.slice(0,4000)+'\n… (đã rút gọn)';
    else if(res?.truncated)out+='\n… (còn '+(total-e)+' dòng, gọi read_file với start_line='+(e+1)+' để đọc tiếp)';
    return {label:'Đọc '+p+':'+s+'–'+e,output:out,detail:out,badge:(e-s+1)+' dòng'};
   }

   if(name==='search_code'){
    const q=String(args.query||'').trim();
    const prefix=cleanPath(args.path||'');
    if(!q)return {label:desc.label,output:'Thiếu từ khóa tìm kiếm query.',error:true,badge:'Lỗi'};
    const res=await agent.projectApi('search',{query:q,path:prefix});
    const folder=res?.folder||agent.getProject()?.folder||'';
    const matches=(res?.matches||[]).slice(0,30);
    if(!matches.length){
     const msg=(folder?'Thư mục dự án (fullpath): '+folder+'\n':'')+'Không tìm thấy “'+q+'”'+(prefix?' trong '+prefix:'')+'.';
     return {label:desc.label,output:msg,detail:msg,badge:'0 kết quả'};
    }
    const lines=folder?['Thư mục dự án (fullpath): '+folder]:[];
    for(const m of matches)lines.push(m.path+':'+m.line+': '+m.text);
    if(res?.truncated||res?.totalMatches>matches.length){
     lines.push('… (hiển thị '+matches.length+'/'+res.totalMatches+' kết quả)');
    }
    const out=lines.join('\n').slice(0,3000);
    return {label:desc.label,output:out,detail:out,badge:(res?.totalMatches||matches.length)+' kết quả'};
   }

   if(name==='edit_file'){
    const p=cleanPath(args.path);
    if(!p)return {label:desc.label,output:'Thiếu tham số path.',error:true,badge:'Lỗi'};
    if(p.toLowerCase()==='gon.tests.json')return {label:desc.label,output:'Không được sửa gon.tests.json.',error:true,badge:'Bị chặn'};
    if(typeof args.old_text!=='string'||!args.old_text)return {label:desc.label,output:'Thiếu old_text không rỗng.',error:true,badge:'Lỗi'};
    if(typeof args.new_text!=='string')return {label:desc.label,output:'Thiếu new_text dạng chuỗi.',error:true,badge:'Lỗi'};
    await agent.ensureSaved(ctx.batch||'');
    const updated=await agent.projectApi('patch',{
     path:p,oldText:args.old_text,newText:args.new_text,batch:ctx.batch||''
    });
    agent.applyProject(updated,p);
    if(ctx.touched)ctx.touched.add(p);
    const diff=buildDiff(args.old_text,args.new_text);
    return {label:desc.label,output:'Đã sửa '+p+'.',detail:diff||'Đã áp dụng thay đổi.',isDiff:true,badge:'Đã sửa',file:p,op:'edit'};
   }

   if(name==='write_file'){
    const p=cleanPath(args.path);
    if(!p)return {label:desc.label,output:'Thiếu tham số path.',error:true,badge:'Lỗi'};
    if(p.toLowerCase()==='gon.tests.json')return {label:desc.label,output:'Không được ghi đè gon.tests.json.',error:true,badge:'Bị chặn'};
    if(typeof args.content!=='string')return {label:desc.label,output:'Thiếu nội dung content.',error:true,badge:'Lỗi'};
    await agent.ensureSaved(ctx.batch||'');
    const prev=agent.getProject()?.files?.[p];
    const updated=await agent.projectApi('write',{files:{[p]:args.content},batch:ctx.batch||''});
    agent.applyProject(updated,p);
    if(ctx.touched)ctx.touched.add(p);
    const isDiff=typeof prev==='string';
    const detail=isDiff?buildDiff(prev,args.content):args.content.slice(0,1600);
    return {label:desc.label,output:'Đã lưu '+p+'.',detail,isDiff,badge:isDiff?'Đã cập nhật':'Đã tạo',file:p,op:isDiff?'edit':'add'};
   }

   if(name==='delete_file'){
    const p=cleanPath(args.path);
    if(!p)return {label:desc.label,output:'Thiếu tham số path.',error:true,badge:'Lỗi'};
    if(p.toLowerCase()==='gon.tests.json')return {label:desc.label,output:'Không được xóa gon.tests.json.',error:true,badge:'Bị chặn'};
    await agent.ensureSaved(ctx.batch||'');
    const updated=await agent.projectApi('delete_file',{path:p,batch:ctx.batch||''});
    agent.applyProject(updated,'');
    return {label:desc.label,output:'Đã xóa '+p+'.',detail:'Đã xóa tệp '+p+' (có thể Hoàn tác trong tùy chọn chạy).',badge:'Đã xóa',file:p,op:'del'};
   }

   if(name==='mkdir'){
    const p=cleanPath(args.path);
    if(!p)return {label:desc.label,output:'Thiếu tham số path.',error:true,badge:'Lỗi'};
    await agent.ensureSaved(ctx.batch||'');
    const updated=await agent.projectApi('mkdir',{path:p,batch:ctx.batch||''});
    agent.applyProject(updated,'');
    return {label:desc.label,output:'Đã tạo thư mục '+p+'.',detail:'Đã tạo thư mục '+p,badge:'Đã tạo'};
   }

   if(name==='run_project'){
    const target=cleanPath(args.file||'');
    const rt=['auto','pyodide','native'].includes(args.runtime)?args.runtime:'auto';
    const res=await agent.runToolFile(target,ctx.signal,rt);
    const body=(res.output||'').slice(-2500);
    const text=res.error?'Lỗi khi chạy '+(res.file||target||'dự án')+':\n'+res.error+(body&&!res.error.includes(body.slice(0,80))?'\nĐầu ra:\n'+body:''):
      'Chạy '+(res.file||target||'dự án')+' thành công.'+(body?'\nĐầu ra:\n'+body:'');
    const out=text.slice(0,2500);
    return {label:'Chạy '+(res.file||target||'dự án')+(res.runtime==='native'?' (Python 3.13)':''),output:out,detail:out,error:!!res.error,badge:res.error?'Lỗi':'OK',file:res.file||target,mode:res.mode||'',runtime:res.runtime||''};
   }

   if(name==='install_package'){
    const mgr=String(args.manager||'').toLowerCase();
    const pkgs=String(args.packages||'').trim();
    const useOnline=args.online!==false;
    if(mgr!=='pip'&&mgr!=='npm')return {label:desc.label,output:'manager phải là pip hoặc npm.',error:true,badge:'Lỗi'};
    if(!pkgs||pkgs.length>200||!/^[a-zA-Z0-9@_./=~^<> -]+$/.test(pkgs)||(/(?:^|\s)-/.test(pkgs)&&!(mgr==='pip'&&pkgs==='-r requirements.txt'))){
     return {label:desc.label,output:'Danh sách gói không hợp lệ: '+pkgs,error:true,badge:'Lỗi'};
    }
    const ok=confirm('Gọn muốn cài gói cho dự án bằng '+mgr+(useOnline?' (cho phép tải gói online)':' (ngoại tuyến)')+':\n\n'+mgr+' install '+pkgs+'\n\nChỉ đồng ý nếu bạn tin cậy các gói này.');
    if(!ok){
     return {label:desc.label,output:'Người dùng từ chối cài gói '+pkgs+'.',detail:'Đã từ chối: '+mgr+' install '+pkgs,error:true,badge:'Từ chối'};
    }
    await agent.installToolPackages(mgr,pkgs,useOnline,ctx.signal);
    const out='Đã cài gói '+pkgs+' bằng '+mgr+(useOnline?' (online)':'')+'.';
    return {label:desc.label,output:out,detail:out,badge:'Đã cài'};
   }

   if(name==='run_command'){
    const cmd=String(args.command||'').trim();
    if(!cmd)return {label:desc.label,output:'Thiếu lệnh cần chạy.',error:true,badge:'Lỗi'};
    const ok=confirm('Gọn muốn chạy lệnh PowerShell trong thư mục dự án:\n\n'+cmd+'\n\nChỉ đồng ý nếu bạn tin cậy lệnh này.');
    if(!ok){
     return {label:desc.label,output:'Người dùng từ chối chạy lệnh này.',detail:'Người dùng đã từ chối lệnh: '+cmd,error:true,badge:'Từ chối'};
    }
    const res=await agent.runToolCommand(cmd,ctx.signal);
    const out=(res.error?'Lỗi:\n'+res.error+(res.output?'\n'+res.output:''):res.output||'Lệnh hoàn tất (mã thoát 0).').slice(0,2500);
    return {label:desc.label,output:out,detail:out,error:!!res.error,badge:res.error?'Lỗi':'OK'};
   }

   return {label:desc.label,output:'Công cụ không tồn tại: '+name,error:true,badge:'Lỗi'};
  }catch(e){
   if(e?.name==='AbortError'||ctx.signal?.aborted)throw e;
   let msg=problem(e);
   if((name==='read_file'||name==='edit_file')&&/Không tìm thấy tệp/i.test(msg)){
    const sample=Object.keys(agent.getProject()?.files||{}).slice(0,8);
    if(sample.length)msg+=' (Dùng đường dẫn tương đối như: '+sample.join(', ')+')';
   }
   return {label:desc.label,output:'Lỗi thực thi '+name+': '+msg,detail:msg,error:true,badge:'Lỗi'};
  }
 }

 function isRunnableMutation(p){
  return /\.(?:html|css|js|mjs|cjs|py)$/i.test(p)||p.toLowerCase()==='package.json';
 }

 async function runLoop({turn,messages,tools,mode='',signal,onUpdate=()=>{},batch='',taskId='',limit=512,skipped=0}){
  const maxSteps=mode==='agent'?10:5;
  const conv=messages.map(m=>({...m}));
  const touched=new Set();
  const mutated=new Map();
  if(!Array.isArray(turn.tools))turn.tools=[];
  let lastSig='',forceFinal=false,didFinalNoTools=false,needsVerify=false,autoVerified=false;
  for(let step=0;step<=maxSteps;step++){
   signal.throwIfAborted();
   const allowTools=!forceFinal&&step<maxSteps&&Array.isArray(tools)&&tools.length>0;
   if(!allowTools)didFinalNoTools=true;
   if(mode==='agent'){
    onUpdate('progress',{step:Math.min(step+1,maxSteps),max:maxSteps,label:step===0?'Đang lập kế hoạch…':'Đang xử lý…'});
   }
   const body={
    model:model.value,
    limit:Number(limit)||512,
    messages:conv,
    thinking:!!$('thinking')?.checked
   };
   if(mode)body.mode=mode;
   if(allowTools)body.tools=tools;
   let stepText='',stepThinking='',stepCalls=[],stepCut=false;
   const sepNeeded=!!turn.a;
   let insertedSep=false;
   await post('chat',body,(kind,v)=>{
    if(kind==='model'){turn.model=state.running=v;updateModel();onUpdate('model',v)}
    if(kind==='notice')notice(v);
    if(kind==='context'&&step===0){
     turn.dropped=skipped+v.dropped;
     if(!mode)chat.trim={model:turn.model,limit:$('limit').value,first:turn.dropped};
    }
    if(kind==='status')onUpdate('status',v);
    if(kind==='thinking'&&v){
     if(turn.thinking&&!stepThinking)turn.thinking+='\n';
     stepThinking+=v;turn.thinking=(turn.thinking||'')+v;
     onUpdate('thinking',v);
    }
    if(kind==='text'&&v){
     if(sepNeeded&&!insertedSep){
      insertedSep=true;turn.a+='\n\n';onUpdate('text','\n\n');
     }
     stepText+=v;turn.a+=v;
     onUpdate('text',v);
    }
    if(kind==='tool_calls'&&Array.isArray(v))stepCalls=v;
    if(kind==='timings')turn.rate=v.predicted_per_second;
    if(kind==='cut')stepCut=true;
   },signal,taskId);
   signal.throwIfAborted();
   if(!stepCalls.length||!allowTools){
    if(mode==='agent'&&!stepCalls.length&&needsVerify&&!autoVerified&&!signal.aborted&&step<maxSteps){
     autoVerified=true;needsVerify=false;
     conv.push({role:'assistant',content:stepText||'Đã cập nhật mã nguồn.'});
     onUpdate('progress',{step:Math.min(step+1,maxSteps),max:maxSteps,label:'Tự kiểm chứng dự án…'});
     const vCard={
      id:'autoverify_'+step,name:'run_project',args:'tự kiểm chứng',
      label:'Tự kiểm chứng dự án',status:'running',badge:'Đang chạy…',output:'',detail:'',isDiff:false
     };
     turn.tools.push(vCard);
     onUpdate('tool_start',vCard);
     const vRes=await executeTool('run_project','{}',{signal,batch,touched});
     vCard.label='Tự kiểm chứng '+(vRes.file||'dự án');
     vCard.status=vRes.error?'error':'done';
     vCard.badge=vRes.error?'Lỗi':'OK';
     vCard.output=vRes.output||'';
     vCard.detail=String(vRes.detail||vRes.output||'').slice(0,2600);
     if(vRes.file)turn.file=vRes.file;
     onUpdate('tool_done',vCard);
     if(!vRes.error){
      if(stepCut)turn.cut=true;
      break;
     }
     const diag=diagnoseError(vRes.output,vRes.mode||'',{runtime:vRes.runtime||'',canUndo:!!window.gonAgent?.getProject()?.undo});
     if(diag&&(diag.kind==='missing_package'||diag.kind==='missing_asset'||diag.kind==='env_limit')){
      turn.diagnosis=diag;
      break;
     }
     if(step<maxSteps-1){
      conv.push({
       role:'user',
       content:'Kiểm chứng tự động bằng run_project vừa báo lỗi:\n'+vRes.output.slice(-1600)+'\nHãy tự sửa lỗi trên bằng edit_file hoặc write_file rồi gọi run_project để kiểm chứng lại.'
      });
      forceFinal=false;
      continue;
     }
    }
    if(stepCut)turn.cut=true;
    break;
   }

   const batchCalls=stepCalls.slice(0,4);
   const sig=batchCalls.map(c=>(c?.function?.name||'')+':'+(c?.function?.arguments||'')).join('|');
   conv.push({role:'assistant',content:stepText||'',tool_calls:batchCalls});

   if(sig&&sig===lastSig){
    for(let i=0;i<batchCalls.length;i++){
     const c=batchCalls[i];
     conv.push({
      role:'tool',
      tool_call_id:c.id||('dup_'+step+'_'+i),
      name:c.function?.name||'',
      content:'Công cụ này vừa được gọi với cùng tham số. Hãy dùng kết quả đã có để trả lời người dùng.'
     });
    }
    forceFinal=true;
    continue;
   }
   lastSig=sig;

   for(let i=0;i<batchCalls.length;i++){
    signal.throwIfAborted();
    const c=batchCalls[i];
    const fnName=c?.function?.name||'';
    const fnArgs=c?.function?.arguments||'{}';
    let parsed={};
    try{parsed=parseArgs(fnArgs)}catch{}
    const desc=describeCall(fnName,parsed);
    const card={
     id:c.id||('call_'+step+'_'+i),
     name:fnName,
     args:formatArgsPreview(fnName,parsed),
     label:desc.label,
     status:'running',
     badge:'Đang chạy…',
     output:'',
     detail:'',
     isDiff:false
    };
    turn.tools.push(card);
    if(mode==='agent')onUpdate('progress',{step:Math.min(step+1,maxSteps),max:maxSteps,label:card.label});
    onUpdate('tool_start',card);
    const res=await executeTool(fnName,fnArgs,{signal,batch,touched});
    card.status=res.error?'error':'done';
    card.badge=res.badge||(res.error?'Lỗi':'OK');
    card.output=res.output||'';
    card.detail=String(res.detail||res.output||'').slice(0,2600);
    card.isDiff=!!res.isDiff;
    if(res.label)card.label=res.label;
    if(res.file&&res.op!=='del')turn.file=res.file;
    if(!res.error){
     if(fnName==='edit_file'||fnName==='write_file'){
      const p=res.file;
      if(p){
       if(!mutated.has(p)||mutated.get(p)==='del')mutated.set(p,res.op||'edit');
       if(isRunnableMutation(p))needsVerify=true;
      }
     }else if(fnName==='delete_file'&&res.file){
      mutated.set(res.file,'del');
     }else if(fnName==='run_project'){
      needsVerify=false;
     }
    }
    onUpdate('tool_done',card);
    conv.push({
     role:'tool',
     tool_call_id:card.id,
     name:fnName,
     content:card.output||'(không có đầu ra)'
    });
   }
   if(step===maxSteps-1)forceFinal=true;
  }
  if(!turn.a.trim()&&turn.tools.length&&!signal.aborted){
   if(!didFinalNoTools){
    const body={model:model.value,limit:Number(limit)||512,messages:conv,thinking:false};
    if(mode)body.mode=mode;
    await post('chat',body,(kind,v)=>{
     if(kind==='text'&&v){turn.a+=v;onUpdate('text',v)}
     if(kind==='timings')turn.rate=v.predicted_per_second;
    },signal,taskId).catch(()=>{});
   }
   if(!turn.a.trim()){
    const done=turn.tools.filter(c=>c.status==='done').map(c=>c.label);
    const errs=turn.tools.filter(c=>c.status==='error').map(c=>c.label);
    const lines=[];
    if(done.length)lines.push('Đã thực hiện: '+done.join(', ')+'.');
    if(errs.length)lines.push('Gặp lỗi ở bước: '+errs.join(', ')+'.');
    turn.a=lines.join('\n')||'Đã hoàn tất các bước xử lý.';
    onUpdate('text',turn.a);
   }
  }
  if(mutated.size){
   turn.changedFiles=[...mutated.entries()].map(([path,op])=>({path,op}));
  }
  return {touched:[...touched],changedFiles:turn.changedFiles||[]};
 }

 return {READ_TOOLS,AGENT_TOOLS,executeTool,runLoop,buildDiff,describeCall,needsNativePython,diagnoseError};
})();
