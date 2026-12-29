"""Check the chat layout and compact project controls at desktop and phone sizes."""
from agent import isolated, sync_playwright, ROOT
from pathlib import Path

def popup_in_view(p, css):
    box=p.locator(css).bounding_box()
    assert box and box['x']>=0 and box['y']>=0,box
    assert box['x']+box['width']<=p.viewport_size['width']+1,box
    assert box['y']+box['height']<=p.viewport_size['height']+1,box

with isolated(models=True) as (root,proc,url,post), sync_playwright() as play:
    b=play.chromium.launch(headless=True)
    p=b.new_page(viewport=dict(width=1440,height=870))
    p.set_default_timeout(30000)
    errors=[]
    p.on('pageerror',lambda e:errors.append(str(e)))
    p.goto(url)
    p.wait_for_selector('.ready',timeout=65000)
    for width,height in [(375,740),(930,720),(1440,870)]:
        p.set_viewport_size(dict(width=width,height=height))
        assert p.is_hidden('#workspace') and p.is_hidden('#ram')
        p.click('#more')
        popup_in_view(p,'#toolsMenu')
        p.keyboard.press('Escape')
        p.wait_for_selector('#toolsMenu',state='hidden')
        if width<761:p.click('#toggle')
        p.click('#deviceButton')
        popup_in_view(p,'#deviceMenu')
        p.keyboard.press('Escape')
        p.wait_for_selector('#deviceMenu',state='hidden')
        if width<761:p.click('#hide')
    p.click('#startCode')
    p.once('dialog',lambda d:d.accept('Bộ đếm'))
    p.click('.blankActions [data-tool="createProject"]')
    p.wait_for_selector('#firstFile:visible')
    p.once('dialog',lambda d:d.accept('index.html'))
    p.click('#firstFile')
    p.wait_for_selector('#source:not([readonly])')
    p.fill('#source',"""<!doctype html><meta charset="utf-8">
    <style>
    body{height:100dvh;display:grid;place-items:center;text-align:center;font:16px "Segoe UI",sans-serif;margin:0;background:#f4f8f3;color:#174438}
    h1{font-size:24px;font-weight:500}output{display:block;font-size:110px;font-weight:600;margin:0 auto 22px}
    button{background:#126b55;color:white;border:0;padding:12px 24px;border-radius:10px;font:inherit;cursor:pointer}
    </style>
    <main><h1>Bộ đếm</h1><output id="count">0</output><button onclick="count.value=+count.value+1">Tăng</button></main>""")
    p.click('#run')
    p.wait_for_selector('#run:enabled')
    frame=p.frame_locator('#canvas iframe')
    frame.locator('button').click()
    assert frame.locator('output').text_content()=='1'
    assert p.is_hidden('#output') and p.is_hidden('aside')
    p.mouse.move(10,600)
    p.screenshot(path=str(ROOT/'tests'/'gon-web.png'))
    for width,height in [(1440,870),(930,720),(375,740)]:
        p.set_viewport_size(dict(width=width,height=height))
        p.locator('#workspace').scroll_into_view_if_needed()
        assert p.evaluate('document.body.scrollWidth')<=width
        for selector,popup in [('#quickOpen','#projectPanel'),('#runOptions','#runMenu')]:
            p.click(selector)
            popup_in_view(p,popup)
            p.keyboard.press('Escape')
            p.wait_for_selector(popup,state='hidden')
        p.click('#termTab')
        assert p.is_visible('#command')
        p.click('#foldConsole')
        assert p.is_hidden('#command')
    p.click('#closeWorkspace')
    assert p.is_visible('#query') and p.is_hidden('#workspace')
    assert not errors,errors
    print('Layouts, menus, file creation and interactive preview passed')
    b.close()
