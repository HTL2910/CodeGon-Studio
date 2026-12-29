"""Offline, deterministic checks of validation, cancellation and workspace switching."""
from agent import *
from backend import NODE,MANIFEST
from chat import opener
import json

def run():
    with isolated(native=True) as (root,proc,url,post),sync_playwright() as play:
        b,p,errors=ui(play,url)
        p.set_default_timeout(45000)
        def project(name,files,tests):
            make(p,'#createProject',name)
            d=root/'Projects'/name
            for f,src in files.items():
                (d/f).write_text(src,encoding='utf8')
            (d/'gon.tests.json').write_text(json.dumps(tests),encoding='utf8')
            show_files(p)
            p.click('#reloadRepo')
            p.wait_for_selector('#createProject:enabled',state='attached')
            p.click('#runOptions')
            p.uncheck('#autoFix')
            return d
        def exercise(expect_error=None):
            p.click('#run')
            p.wait_for_selector('#createProject:enabled',state='attached')
            output=p.inner_text('#output')
            assert expect_error is None or expect_error in output,(expect_error,output,p.text_content('#activity'))
            assert bool(expect_error)==p.is_enabled('#fix'),(output,p.text_content('#activity'))
            if not expect_error:assert 'Đã chạy' in p.inner_text('#agentStatus'),p.text_content('#activity')
        try:
            project('Python tests',{'main.py':'print(9)'},{'python':[{'stdin':'3','stdout':'9'},{'stdin':'5','stdout':'25'}]})
            exercise('25')
            p.fill('#source','print(int(input())**2)')
            exercise()
            print('Python stdin assertions OK')
            project('DOM tests',{'index.html':'<button id="inc">1</button>'},{'web':[{'selector':'#inc','click':True},{'selector':'#inc','text':'2'}]})
            exercise('cần hiển thị')
            p.click('#editTab')
            p.fill('#source','<button id="inc" onclick="this.textContent=2">1</button>')
            exercise()
            print('Static HTML interaction OK')
            project('API tests',{'server.js':NODE,'package.json':MANIFEST},{'http':[{'path':'/api','json':{'value':51}}]})
            show_files(p)
            p.click('#tree button[title="server.js"]')
            p.once('dialog',lambda d:d.accept())
            exercise('expected value')
            p.fill('#source',NODE.replace('value:42','value:51'))
            exercise()
            addr=p.get_attribute('#serverLink','href')
            assert opener.open(addr+'api',timeout=2).status==200
            print('Express contract, server still live OK')
            p.click('#editTab')
            p.fill('#source',"setTimeout(()=>require('http').createServer((q,s)=>s.end('late')).listen(3000),5000)")
            p.click('#termTab')
            p.fill('#command','Start-Sleep -Seconds 25')
            p.press('#command','Enter')
            p.wait_for_selector('#termStop:enabled')
            p.click('#run')
            p.wait_for_function("()=>document.querySelector('#serverState').textContent.includes('server.js') && !document.querySelector('#serverBar').hidden && document.querySelector('#serverLink').hidden")
            p.click('#send')
            p.wait_for_selector('#createProject:enabled',state='attached')
            p.wait_for_selector('#serverBar',state='hidden')
            p.click('#termTab')
            assert p.is_enabled('#termStop')
            p.click('#termStop')
            p.wait_for_selector('#termStop:disabled')
            print('Cancelling server preserved unrelated terminal OK')
            assert not errors,errors
        finally:
            b.close()
if __name__=='__main__': run()
