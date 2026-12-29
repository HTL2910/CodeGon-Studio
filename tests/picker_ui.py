"""Windows end-to-end tests. Interact only with the isolated Go process's dialog."""
from agent import isolated, sync_playwright, ROOT
import ctypes as ct, time
from ctypes import wintypes as wt

user=ct.WinDLL('user32',use_last_error=True)
callback=ct.WINFUNCTYPE(wt.BOOL,wt.HWND,wt.LPARAM)
user.SendMessageW.argtypes=[wt.HWND,wt.UINT,wt.WPARAM,wt.LPARAM]
user.SendMessageW.restype=wt.LPARAM
user.IsWindowVisible.argtypes=[wt.HWND]
user.PostMessageW.argtypes=[wt.HWND,wt.UINT,wt.WPARAM,wt.LPARAM]
user.GetClassNameW.argtypes=[wt.HWND,wt.LPWSTR,ct.c_int]
user.GetWindowThreadProcessId.argtypes=[wt.HWND,ct.POINTER(wt.DWORD)]
user.GetDlgCtrlID.argtypes=[wt.HWND]
user.EnumChildWindows.argtypes=[wt.HWND,callback,wt.LPARAM]

def windows(pid,parent=None):
    results=[]
    @callback
    def visit(hwnd,_):
        owner=wt.DWORD()
        user.GetWindowThreadProcessId(hwnd,ct.byref(owner))
        if owner.value==pid:
            name=ct.create_unicode_buffer(128)
            user.GetClassNameW(hwnd,name,len(name))
            results.append((hwnd,name.value,user.GetDlgCtrlID(hwnd),bool(user.IsWindowVisible(hwnd))))
        return True
    if parent:user.EnumChildWindows(parent,visit,0)
    else:user.EnumWindows(visit,0)
    return results

def get_dialog(pid):
    for i in range(80):
        for h,name,_,visible in windows(pid):
            if name=='#32770':
                fields=[x for x in windows(pid,h) if x[1] in ('Edit','Button','ComboBox','ComboBoxEx32')]
                if i>6 and (visible or i>40):
                    print('Picker visible',visible,'fields',fields,flush=True)
                    return h,fields,visible
        time.sleep(.1)
    raise RuntimeError('No native folder picker in test process '+str(pid))

def choose(page,proc,path,button):
    page.click(button)
    h,fields,visible=get_dialog(proc.pid)
    assert visible
    try:
        edit=next(hh for hh,t,n,shown in fields if shown and t=='Edit' and n==1152)
        ok=next(hh for hh,t,n,shown in fields if shown and t=='Button' and n==1)
        buf=ct.create_unicode_buffer(str(path))
        assert user.SendMessageW(edit,0xc,0,ct.addressof(buf))
        user.PostMessageW(ok,0xf5,0,0)
        page.wait_for_selector('#openFolder:enabled',state='attached',timeout=10000)
        assert page.text_content('#location')==str(path),(page.text_content('#location'),page.text_content('#agentStatus'))
        print('Selected',path.name)
    finally:
        if any(item[0]==h for item in windows(proc.pid)):user.PostMessageW(h,0x10,0,0)

def probe():
    with isolated() as (root,proc,url,post),sync_playwright() as play:
        b=play.chromium.launch(headless=True)
        p=b.new_page()
        p.set_default_timeout(12000)
        p.on('pageerror',lambda e:print('JS error',str(e)))
        p.on('request',lambda r:print('project action',r.post_data_json.get('action')) if r.url.endswith('/project') else None)
        p.goto(url)
        p.click('#more')
        p.click('#toolsMenu [data-tool="openFolder"]')
        print('UI',p.inner_text('#agentStatus'))
        h,_,visible=get_dialog(proc.pid)
        assert visible
        p.click('#showPicker')
        p.click('#cancelPicker')
        p.wait_for_selector('#openFolder:enabled',state='attached')
        print('Cancel',p.inner_text('#agentStatus'))
        work=root/'Mẫu tiếng Việt'
        work.mkdir()
        (work/'main.py').write_text('print(17)',encoding='utf-8')
        choose(p,proc,work,'.blankActions [data-tool="openFolder"]')
        assert p.input_value('#source')=='print(17)'
        b.close()
if __name__=='__main__':probe()
