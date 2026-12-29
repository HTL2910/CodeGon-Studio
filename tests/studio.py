from agent import *
from backend import NODE,FLASK,MANIFEST
from chat import opener

def verify(play,url):
    b,p,errors=ui(play,url)
    try:
        make(p,'#createProject','Terminal demo')
        p.click('#termTab')
        def confirm():
            p.once('dialog',lambda d:d.accept() if d.type=='confirm' else d.dismiss())
        def command(cmd,expected=None):
            p.fill('#command',cmd)
            p.press('#command','Enter')
            if expected:
                p.wait_for_function('s=>document.getElementById("termLog").textContent.includes(s)',arg=expected)
                p.wait_for_selector('#termStop:disabled')
        p.once('dialog',lambda d:d.dismiss())
        command('Write-Output 123','Chưa cho phép')
        assert '123' not in p.inner_text('#termLog')
        confirm()
        command('node -v; npm -v; pip -V; python -V','Python 3.13')
        print(p.inner_text('#termLog'))
        command("python -c \"print('ready');print(input().upper())\"")
        p.wait_for_selector('#termStop:enabled')
        p.wait_for_function('()=>document.getElementById("termLog").textContent.includes("\\nready")')
        command("xin chào","XIN CHÀO")
        command("Start-Sleep -Seconds 60")
        p.wait_for_selector('#termStop:enabled')
        p.click('#termStop')
        p.wait_for_selector('#termStop:disabled')
        p.wait_for_function('()=>document.getElementById("termLog").textContent.includes("Đã dừng")')
        command("New-Item -ItemType Directory -Path src","Directory")
        p.wait_for_selector('#tree button',state='attached')
        command("cd src",'\\src')
        command("cd ..")
        p.wait_for_function('()=>document.getElementById("termLog").textContent.includes("PS › cd ..")')
        p.wait_for_selector('#command:enabled')
        for package in ('pip install flask','npm install express'):
            p.fill('#query',package)
            p.click('#send')
            p.wait_for_selector('#createProject:enabled',state='attached')
            assert 'Cài gói xong' in p.inner_text('#agentStatus')
        p.click('#outputTab')
        make(p,'#addFile','server.js')
        p.fill('#source',NODE)
        p.click('#runOptions')
        p.uncheck('#autoFix')
        p.click('#run')
        p.wait_for_selector('#serverLink')
        frame=p.frame_locator('iframe')
        assert frame.locator('h1').inner_text()=='Express OK'
        frame.locator('button').click()
        frame.locator('h1',has_text='42').wait_for()
        assert frame.locator('h1').inner_text()=='42'
        p.click('#termTab')
        command('node -p "2+2"','\n4\n')
        p.screenshot(path=str(ROOT/'tests'/'terminal.png'))
        p.click('#stopServer')
        p.wait_for_selector('#serverBar',state='hidden')
        make(p,'#addFile','app.py')
        p.fill('#source',FLASK.replace('return "<h1>Flask OK</h1>"','return missing'))
        p.click('#run')
        p.wait_for_selector('#fix:enabled')
        assert 'NameError' in p.inner_text('#output')
        p.fill('#source',FLASK)
        p.click('#run')
        p.wait_for_selector('#serverLink')
        assert frame.locator('h1').inner_text()=='Flask OK'
        server=p.get_attribute('#serverLink','href')
        make(p,'#createProject','Untrusted')
        try:
            opener.open(server,timeout=1)
            raise AssertionError('Old server still live')
        except OSError:
            pass
        assert not errors,errors
        print('Terminal, stdin, stop, packages, Express API, HTTP 500, Flask and project switch passed.')
    except Exception:
        print('Error',errors,p.text_content('#termLog')[-1600:],p.text_content('#activity')[-950:],p.text_content('#output')[-900:])
        p.screenshot(path=str(ROOT/'tests'/'terminal-failed.png'))
        raise
    finally:
        b.close()
if __name__=='__main__':
    with isolated(native=True) as (target,proc,url,post), sync_playwright() as play:
        verify(play,url)
