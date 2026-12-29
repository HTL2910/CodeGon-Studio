"""Verify intent routing and side effects in an isolated copy, including real 2B greetings."""
from agent import ROOT, isolated, make, sync_playwright
import json
from urllib.parse import urlsplit

with isolated(models=True) as (root,proc,url,post), sync_playwright() as play:
    browser=play.chromium.launch(headless=True)
    page=browser.new_page(viewport={'width':1440,'height':870})
    page.set_default_timeout(50000)
    errors=[]; requests=[]
    page.on('pageerror',lambda exc: errors.append(str(exc)))
    def watch(r):
        if not r.url.startswith(('http://127.0.0.1:','blob:')): errors.append(r.url)
        if r.method=='POST':requests.append((urlsplit(r.url).path,r.post_data_json))
    page.on('request',watch)
    page.goto(url)
    page.wait_for_selector('.ready',state='attached')
    assert page.is_hidden('#workspace') and page.is_visible('#query')
    def shot(name):
        page.mouse.move(2,2)
        page.screenshot(path=str(ROOT/'tests'/('gon-'+name+'.png')))
    shot('home')
    page.click('#more')
    shot('tools')
    page.click('#toolsMenu [data-tool="editTab"]')
    page.wait_for_selector('#workspace')
    def send(q):
        page.fill('#query',q)
        page.press('#query','Enter')
        page.wait_for_selector('#createProject:enabled',state='attached')
    def chat_only(q):
        requests.clear()
        send(q)
        assert len([r for r in requests if r[0]=='/chat'])==1,requests
        assert not any(path in ('/native','/task','/project') or data.get('mode') for path,data in requests),requests
        text=page.locator('.answer').last.text_content()
        assert text and 'Đang chuẩn bị' not in text,text
        print(q,'->',text[:170])
        return text
    assert 'chào' in chat_only('hi').lower()
    assert not list((root/'Projects').glob('*'))
    make(page,'#createProject','Model Test')
    folder=root/'Projects'/'Model Test'
    assert 'chào' in chat_only('hi').lower()
    assert {p.name for p in folder.iterdir()}=={'.git'}
    make(page,'#addFile','main.py')
    page.fill('#source','print(17)')
    page.click('#saveFile')
    page.wait_for_selector('#createProject:enabled',state='attached')
    page.fill('#source','print(29)')
    assert 'chào' in chat_only('xin chào').lower()
    shot('hi')
    assert page.input_value('#source')=='print(29)' and page.is_enabled('#saveFile')
    def fake_chat(route):
        assert not route.request.post_data_json.get('mode')
        msg=json.dumps(dict(type='text',value='Trả lời trong chat.'))+'\n'+json.dumps(dict(type='done',value=True))+'\n'
        route.fulfill(body=msg,content_type='application/x-ndjson')
    page.route('**/chat',fake_chat)
    chat_only('Giải thích main.py giúp tôi, đừng sửa file')
    assert 'print(29)' in next(x for path,x in requests if path=='/chat')['messages'][-1]['content']
    chat_only('Python là gì?')
    assert 'print(29)' not in next(x for path,x in requests if path=='/chat')['messages'][-1]['content']
    chat_only('cho tôi code Python chúc mừng năm mới')
    page.click('#more')
    with page.expect_file_chooser() as picked:
        page.click('#attachText')
    picked.value.set_files({'name':'sample.py','mimeType':'text/plain','buffer':b'print("local-only")'})
    assert page.is_visible('#fileChip')
    chat_only('Giải thích đoạn này')
    assert not page.is_visible('#fileChip')
    assert 'local-only' in next(x for path,x in requests if path=='/chat')['messages'][-1]['content']
    assert 'local-only' not in page.evaluate("sessionStorage.getItem('sessionData')")
    page.press('#query','Control+k')
    page.fill('#findChat','giai thich')
    assert page.locator('#history .item').count()==1
    page.fill('#findChat','khong tim thay')
    assert page.locator('#history .item').count()==0
    page.press('#findChat','Escape')
    assert page.locator('#history .item').count()==1
    chat_only('nói cho tôi cách chạy một app')
    page.click('#more')
    page.check('#readOnly')
    chat_only('Tạo web bán hàng')
    chat_only('chạy thử')
    chat_only('npm install express')
    page.click('#more')
    page.uncheck('#readOnly')
    requests.clear()
    send('Tôi muốn làm web')
    assert not any(p in ('/chat','/native','/task','/project') for p,_ in requests)
    page.click('.choice button:first-child')
    page.wait_for_selector('#createProject:enabled',state='attached')
    assert not any(p in ('/native','/task','/project') for p,_ in requests)
    assert (folder/'main.py').read_text()=='print(17)' and page.input_value('#source')=='print(29)'
    print('Read-only, ambiguity and unsaved editor verified')
    page.unroute('**/chat')
    page.click('#closeWorkspace')
    assert page.is_visible('#attachment')
    page.fill('#query','chạy main.py')
    assert page.is_visible('#intentHint')
    send('chạy main.py')
    assert page.inner_text('#output').strip()=='29'
    assert (folder/'main.py').read_text()=='print(29)'
    send('tạo folder src')
    send('tạo file src/utils.py')
    assert (folder/'src'/'utils.py').is_file()
    page.click('#closeWorkspace')
    page.click('.artifact')
    assert page.is_visible('#workspace')
    page.click('#more')
    page.click('#toolsMenu [data-tool="termTab"]')
    assert page.is_visible('#command')
    page.click('#toggle')
    page.click('#new')
    assert page.is_hidden('#attachment') and page.is_hidden('#workspace')
    requests.clear()
    send('tạo web demo')
    assert not any(p in ('/task','/project','/native') for p,_ in requests)
    assert 'Model Test' in page.locator('.answer').last.inner_text()
    page.click('#new')
    page.set_viewport_size(dict(width=375,height=740))
    assert page.evaluate('document.body.scrollWidth')<=375
    shot('mobile')
    assert not errors,errors
    browser.close()
    print('Shared composer, run, project operations, chat separation OK')
