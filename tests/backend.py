from agent import isolated, sync_playwright, ui, make, ROOT
from chat import opener
from time import sleep, monotonic
import json

FLASK="""from flask import Flask
app=Flask(__name__)
@app.get("/")
def index(): return "<h1>Flask OK</h1>"
@app.get("/api")
def api(): return {"value": 42}
"""
NODE="""const express=require("express"),app=express()
app.get("/",(req,res)=>res.send('<h1>Express OK</h1><button onclick="fetch(\\'/api\\').then(r=>r.json()).then(d=>document.querySelector(\\'h1\\').textContent=d.value)">API</button>'))
app.get("/api",(req,res)=>res.json({value:42}))
app.listen(process.env.PORT || 3000,'127.0.0.1')
"""
MANIFEST=json.dumps(dict(name="demo",private=True,dependencies={"express":"^5.3.0"},scripts={"start":"node server.js"}))

def smoke(post):
    name='Test backend'
    def project(action,**kw):
        return dict(post('project',dict(action=action,name=name,**kw)))['project']
    p=project('create')
    p=project('write',rev=p['rev'],files={'app.py':FLASK,'requirements.txt':'Flask>=3.1,<4\n','server.js':NODE,'package.json':MANIFEST})
    def native(action,slot="terminal",**kw):
        return dict(post('native',dict(action=action,slot=slot,name=name,rev=p['rev'],grant=grant,**kw)))['native']
    grant=''
    try:
        native('start',kind='shell',command='Get-Location')
        raise AssertionError("Untrusted shell")
    except RuntimeError as e:
        assert 'quyền' in str(e)
    grant=native('trust')
    def start(kind,command='',entry=''):
        slot='server' if entry else 'terminal'
        st=native('start',slot,kind=kind,command=command,entry=entry)
        start=monotonic()
        while not st['finished'] and not st['url']:
            assert monotonic()-start<50,st
            sleep(0.2)
            st=native('status',slot,id=st['id'])
        print(kind,round(monotonic()-start,2),st['log'][-950:])
        if entry:
            assert st['url'] and st['http']==200,st
            with opener.open(st['url']+'/api',timeout=4) as resp:
                assert json.load(resp)=={'value':42}
            assert native('stop',slot,id=st['id'])['finished']
            try:
                opener.open(st['url']+'/',timeout=1)
                raise AssertionError('server still running')
            except OSError:
                pass
        else:
            assert st['code']==0,st
        return st['log']
    assert 'v24.' in start('shell','node --version; npm --version; python --version; pip --version')
    for mode,file in [('flask','app.py'),('node','server.js'),('node','package.json')]:
        a=start(mode,entry=file)
        assert 'install' not in start(mode,entry=file)
    start('pip','flask')
    start('npm','express')
    native('release')

if __name__=='__main__':
    with isolated(native=True) as (root,proc,url,post):
        smoke(post)
