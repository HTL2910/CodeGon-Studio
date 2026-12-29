"""Exercise our local Windows executable in isolated headless Chromium."""
import time
from playwright.sync_api import sync_playwright
from chat import launch, ROOT, engine_pid

def test_ui():
    with launch() as (proc,url,post), sync_playwright() as p:
        browser=p.chromium.launch(headless=True)
        page=browser.new_page(viewport={"width":1366,"height":800},accept_downloads=True)
        errors=[]
        page.on('pageerror',lambda exc:errors.append(str(exc)))
        page.on('console',lambda v: print(v.type,v.text) if v.type=='error' else None)
        page.on('request',lambda req:errors.append('non-local request') if not req.url.startswith(url.split('/#')[0]) and not req.url.startswith('blob:') else None)
        page.set_default_timeout(40000)
        page.goto(url)
        page.wait_for_selector('.ready',state='attached')
        page.screenshot(path=str(ROOT/'tests'/'welcome.png'))
        assert '4B' in page.inner_text('#modelName')
        assert engine_pid(proc.pid)
        page.click('#ideas button')
        assert 'tin nhắn' in page.input_value('#query')
        def send(q):
            page.fill('#query',q)
            page.press('#query','Enter')
        send('Mình là Mai, thích trà hoa cúc. Hãy chào mình thật ngắn.')
        page.wait_for_selector('#export:visible')
        assert 'Mai' in page.inner_text('#thread')
        send('Mình thích uống gì? Chỉ trả lời tên thức uống.')
        page.wait_for_selector('#export:visible')
        assert 'hoa cúc' in page.locator('.answer').last.inner_text().lower()
        page.screenshot(path=str(ROOT/'tests'/'chat.png'))
        with page.expect_download() as info:
            page.click('#export')
        assert 'hoa cúc' in info.value.path().read_text(encoding='utf-8-sig')
        page.select_option('#model','lite')
        page.locator('#engine',has_text='2B · Đã nạp').wait_for(state='attached')
        page.click('#new')
        send('Viết bài dài 500 chữ về mùa thu Hà Nội.')
        page.wait_for_selector('.answer:not(.pending)')
        page.click('#send')
        page.wait_for_selector('text=Đã dừng')
        page.fill('#query','Hãy nhắc lại đúng chuỗi sau và giữ nguyên toàn bộ ký tự <img src=x onerror=alert(1)>')
        page.press('#query','Enter')
        page.wait_for_selector('#export:visible')
        assert page.locator('.user img, .answer img').count()==0
        page.reload()
        page.click('#deviceButton')
        page.wait_for_selector('#release:enabled')
        assert len(page.locator('#history .item').all())==2
        page.click('#release')
        page.locator('#engine',has_text='Chưa nạp model').wait_for()
        assert not engine_pid(proc.pid)
        page.click('#new')
        page.set_viewport_size(dict(width=375,height=740))
        page.screenshot(path=str(ROOT/'tests'/'mobile.png'))
        assert page.locator('html').bounding_box()['width']==375
        page.click('#toggle')
        page.click('#deviceButton')
        page.click('#quit')
        proc.wait(5)
        page.wait_for_timeout(300)
        assert not engine_pid(proc.pid)
        print('Browser errors:',errors)
        assert not errors,errors
        browser.close()

if __name__=='__main__':
    test_ui()
