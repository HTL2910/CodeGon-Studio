from agent import *
with isolated(models=True,native=True) as (target,proc,url,post), sync_playwright() as play:
    b,p,errors=ui(play,url)
    p.set_default_timeout(180000)
    p.wait_for_selector('.ready',state='attached')
    for backend in ['flask','node']:
        if backend=='node':
            make(p,'#createProject','Node AI')
        if not p.is_visible('#'+backend+'Idea'):p.click('.examples summary')
        p.click('#'+backend+'Idea')
        p.once('dialog',lambda d:d.accept() if d.type=='confirm' else d.dismiss())
        p.click('#send')
        p.wait_for_selector('#createProject:enabled',state='attached')
        print('RUN',backend,p.text_content('#activity')[-2300:],p.inner_text('#output')[-500:])
        p.screenshot(path=str(ROOT/'tests'/('live-'+backend+'.png')))
        assert p.locator('#canvas iframe').count(),errors
        print(p.frame_locator('iframe').locator('body').inner_text()[:400])
        assert '200' in p.inner_text('#serverState')
        p.click('#stopServer')
        p.wait_for_selector('#serverBar',state='hidden')
    print('Peak RAM MiB engine',chat.peak(chat.engine_pid(proc.pid)), 'app',chat.peak(proc.pid))
    assert not errors,errors
    b.close()
