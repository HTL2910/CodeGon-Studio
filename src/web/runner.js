'use strict';
// A fresh worker and virtual filesystem per run. No shell or native Python.
self.onmessage=async({data})=>{
  const reply=self.postMessage.bind(self);
  let stdout='',stderr='',started=false;
  const line=s=>String(s).slice(0,12000)+'\n';
  try{
    importScripts('/python/pyodide.js');
    const py=await loadPyodide({
      indexURL:location.origin+'/python/',
      stdout:s=>{if(stdout.length<24000)stdout+=line(s)},
      stderr:s=>{if(stderr.length<12000)stderr+=line(s)}
    });
    const fs=py.FS;
    fs.mkdir('/work');
    fs.chdir('/work');
    for(const folder of data.dirs)fs.mkdirTree('/work/'+folder);
    for(const [name,code] of Object.entries(data.files))fs.writeFile('/work/'+name,code);
    py.globals.set('_entry',data.entry);
    py.globals.set('_stdin',data.stdin||'');
    started=true;
    py.runPython("import sys, io, os, runpy\nsys.path.insert(0, os.path.abspath(os.path.dirname(_entry)))\nsys.path.insert(1, '/work')\nsys.argv=[_entry]\nsys.stdin=io.StringIO(_stdin)\ntry:\n runpy.run_path(_entry,run_name='__main__')\nexcept SystemExit as e:\n if e.code not in (0,None): raise RuntimeError('Exit: '+str(e.code))\nfinally:\n sys.stdout.flush()\n sys.stderr.flush()");
    let rendered='';
    if(fs.analyzePath('/work/index.html').exists&&fs.stat('/work/index.html').size<=98304){
      const content=fs.readFile('/work/index.html',{encoding:'utf8'});
      if(content!==data.files['index.html'])rendered=content;
    }
    reply({stdout,stderr,rendered,error:''});
  }catch(e){
    const msg=String(e).slice(-3600);
    reply({stdout,stderr,error:msg,infra:!started});
  }
};
