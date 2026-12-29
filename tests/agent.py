"""Integration tests against a fresh portable directory on Windows."""
from pathlib import Path
from contextlib import contextmanager
import chat, os, shutil, tempfile, subprocess, time
from playwright.sync_api import sync_playwright
ROOT=chat.ROOT

@contextmanager
def isolated(models=False,native=False):
    with tempfile.TemporaryDirectory(dir=ROOT/'tests',prefix="gon-agent-") as tmp:
        target=Path(tmp)
        assert target.resolve().parent==ROOT/'tests'
        (target/'tests').mkdir()
        shutil.copy(ROOT/('Gon.update.exe' if os.getenv('GON_CANDIDATE')=='1' else 'Gon.exe'),target/'Gon.exe')
        if native:
            shutil.copytree(ROOT/'native',target/'native',ignore=shutil.ignore_patterns('_logs'))
        shutil.copytree(ROOT/'python',target/'python')
        if models:
            shutil.copytree(ROOT/'engine',target/'engine')
            (target/'models').mkdir()
            for f in (ROOT/'models').glob('Qwen3.5-*.gguf'):
                if '-2B-' in f.name or (models=='both' and '-4B-' in f.name):
                    shutil.copyfile(f,target/'models'/f.name)
        chat.ROOT=target
        try:
            with chat.launch() as parts:
                yield target,*parts
        finally:
            chat.ROOT=ROOT

def ui(play,url):
    b=play.chromium.launch(headless=True)
    p=b.new_page(viewport={'width':1440,'height':870})
    p.set_default_timeout(25000)
    errors=[]
    p.on('pageerror',lambda e:errors.append(str(e)))
    p.on('console',lambda e:print(e.type,e.text[:260]) if e.type=='error' else None)
    p.on('request',lambda r:errors.append(r.url) if not r.url.startswith(('http://127.0.0.1:', 'blob:')) else None)
    p.goto(url)
    p.click('#coding')
    return b,p,errors

def show_files(page):
    if not page.is_visible('#projectPanel'):page.click('#quickOpen')
    page.wait_for_selector('#projectPanel:visible')

def make(p,button,name):
    show_files(p)
    p.once('dialog',lambda dialog:dialog.accept(name))
    p.click(button)
    p.wait_for_selector('#createProject:enabled',state='attached')

def test_ui():
    with isolated() as (target,proc,url,post), sync_playwright() as play:
        b,p,errors=ui(play,url)
        p.screenshot(path=str(ROOT/'tests'/'agent.png'))
        make(p,'#createProject','Gon Demo')
        folder=target/'Projects'/'Gon Demo'
        print(p.inner_text('#agentStatus'))
        assert (folder/'.git'/'HEAD').read_text()=='ref: refs/heads/main\n'
        print('FOLDER',p.inner_text('#location'),folder)
        assert Path(p.inner_text('#location'))==folder
        make(p,'#addDir','src')
        make(p,'#addFile','src/greeting.py')
        p.fill('#source','def hi(name): return "Chào " + name')
        p.click('#saveFile')
        make(p,'#addFile','main.py')
        p.fill('#source','from src.greeting import hi\nfrom datetime import datetime\nprint(hi(input()),datetime.now().year+1)')
        p.click('#stdinToggle')
        p.fill('#stdin','Gọn')
        p.click('#runOptions')
        p.uncheck('#autoFix')
        p.click('#run')
        p.wait_for_selector('#run:enabled')
        print('Python:',p.inner_text('#output'),p.text_content('#activity'))
        from datetime import datetime
        assert 'Chào Gọn '+str(datetime.now().year+1) in p.inner_text('#output')
        p.screenshot(path=str(ROOT/'tests'/'python.png'))
        p.fill('#source','print(missing_variable)')
        p.click('#run')
        p.wait_for_selector('#run:enabled')
        assert 'NameError' in p.inner_text('#output')
        p.click('#runOptions')
        p.click('#undo')
        p.wait_for_selector('#run:enabled')
        assert 'datetime.now()' in p.input_value('#source')
        p.fill('#source','from pathlib import Path\nPath("index.html").write_text("<h1>Gọn Python</h1>",encoding="utf8")')
        p.click('#run')
        p.wait_for_selector('#run:enabled')
        assert p.frame_locator('#canvas iframe').locator('h1').inner_text()=='Gọn Python'
        p.click('#editTab')
        p.fill('#source','while True: pass')
        p.click('#run')
        p.wait_for_timeout(550)
        p.click('#send')
        p.wait_for_selector('#run:enabled')
        assert 'Đã dừng' in p.inner_text('#agentStatus')
        p.click('#runOptions')
        p.click('#undo')
        p.wait_for_selector('#run:enabled')
        make(p,'#addFile','assets/site.css')
        p.fill('#source','button{color:rgb(181, 20, 30)}')
        make(p,'#addFile','assets/site.js')
        p.fill('#source','document.querySelector("button").onclick=e=>{e.target.textContent="Đã bấm";console.log("click ok")}')
        make(p,'#addFile','index.html')
        p.fill('#source','<!doctype html><meta charset="utf-8"><link rel="stylesheet" href="assets/site.css"><button>Chạy</button><script src="assets/site.js"></script>')
        p.click('#run')
        p.wait_for_selector('#run:enabled')
        print('Preview:',p.inner_text('#output'),p.inner_text('#agentStatus'))
        button=p.frame_locator('#canvas iframe').locator('button')
        assert button.evaluate('(b)=>getComputedStyle(b).color')=='rgb(181, 20, 30)'
        button.click()
        assert button.inner_text()=='Đã bấm'
        assert p.locator('#console.folded').count()
        p.click('#outputTab')
        p.locator('#output',has_text='click ok').wait_for()
        p.click('#foldConsole')
        p.click('#editTab')
        p.fill('#source','<!doctype html><script>throw new Error("loi-thu")</script>')
        p.click('#run')
        p.wait_for_selector('#run:enabled')
        assert 'loi-thu' in p.inner_text('#output')
        p.click('#editTab')
        (folder/'index.html').write_text('external',encoding='utf-8')
        p.fill('#source','do not overwrite')
        p.click('#saveFile')
        p.locator('#agentStatus',has_text='trên đĩa').wait_for()
        assert (folder/'index.html').read_text()=='external'
        p.once('dialog',lambda d:d.accept())
        show_files(p)
        p.click('#reloadRepo')
        p.wait_for_selector('#run:enabled')
        git=subprocess.run(['git.exe','-C',str(folder),'status','--short','--branch'],capture_output=True,text=True,check=True)
        assert 'main' in git.stdout and 'main.py' in git.stdout
        assert errors==['loi-thu'],errors
        p.set_viewport_size(dict(width=930,height=720))
        p.screenshot(path=str(ROOT/'tests'/'agent-narrow.png'))
        show_files(p)
        p.wait_for_selector('#openFolder:visible')
        p.keyboard.press('Escape')
        p.wait_for_selector('#projectPanel',state='hidden')
        p.click('#talk')
        if not p.locator('#deviceButton').is_visible():p.click('#toggle')
        p.click('#deviceButton')
        p.click('#quit')
        proc.wait(5)
        b.close()

if __name__=='__main__':test_ui()
