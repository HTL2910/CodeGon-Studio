"""Offline end-to-end benchmark. The examiner and extra inputs live outside the editable repo."""
from agent import ROOT, isolated, ui, make, show_files, sync_playwright
import chat, argparse, time, os, json, threading, ctypes as c, re, hashlib
from pathlib import Path
from ctypes import wintypes as w
from statistics import median

def sample_pids():
    k=chat.k
    snap=w.HANDLE(k.CreateToolhelp32Snapshot(2,0))
    entry=chat.Entry()
    entry.size=c.sizeof(entry)
    parents={}
    try:
        ok=k.Process32FirstW(snap,c.byref(entry))
        while ok:
            parents[entry.pid]=(entry.parent,entry.exe.lower())
            ok=k.Process32NextW(snap,c.byref(entry))
    finally:
        k.CloseHandle(snap)
    return parents

def sample():
    parents=sample_pids()
    totals={'model':0,'browser':0,'studio':0,'runtime':0}
    for pid,(parent,name) in parents.items():
        if pid==os.getpid():continue
        branch=[name]
        while parent and parent!=os.getpid() and parent in parents and len(branch)<12:
            parent,name=parents[parent]
            branch.append(name)
        if parent!=os.getpid():continue
        key=('browser' if branch[-1]=='node.exe' else 'model' if branch[0]=='llama-server.exe' else
             'studio' if branch[0]=='gon.exe' else 'runtime')
        handle=w.HANDLE(chat.k.OpenProcess(0x410,0,pid))
        if not handle: continue
        d=chat.Counters();d.size=c.sizeof(d)
        try:
            if chat.k.K32GetProcessMemoryInfo(handle,c.byref(d),d.size):
                totals[key]+=d.rss
        finally:chat.k.CloseHandle(handle)
    totals['sum']=sum(totals.values())
    stats=(c.c_uint64*8)()
    stats[0]=64
    if chat.k.GlobalMemoryStatusEx(c.byref(stats)):totals['free']=stats[2]
    return {k:round(v/2**20,1) for k,v in totals.items()}

class Meter:
    def __init__(self):
        self.stop=threading.Event()
        self.peak={}
        self.th=threading.Thread(target=self.run,daemon=True)
    def run(self):
        while True:
            for key,n in sample().items():
                self.peak[key]=(min if key=='free' else max)(self.peak.get(key,n),n)
            if self.stop.wait(.35):break
    def __enter__(self):
        self.th.start()
        return self
    def __exit__(self,*_):
        self.stop.set()
        self.th.join()

def build_cases():
    return {
        'io':('python',{},'Viết main.py đọc một dòng các số nguyên cách nhau bởi khoảng trắng, chỉ in tổng các số chẵn, kể cả số âm.',[('1 2 4 5','6'),('7 -6 3 8','2'),('5 3','0')]),
        'repair':('python',{'main.py':'def square(n):\n    return n * n\nassert square(3)==9\nprint(sqaure(int(input())))\n'},None,[('8','64'),('-4','16')]),
        'module':('python',{'main.py':'from prices import total\nprint(total(list(map(int,input().split()))))\n','prices.py':'def total(values):\n    return sum(values)\n'},'Chỉ sửa hàm total trong prices.py để bỏ qua số âm trước khi tính tổng. Giữ nguyên main.py.',[('7 -2 4','11'),('-8 -3','0')]),
        'large':('python',{'main.py':''.join('# section %03d - preserve these notes\n'%i for i in range(405))+'def discount(price):\n    return price\nprint(discount(int(input())))\n'},'Sửa hàm discount trong main.py để giảm đúng 20% theo giá nhập, làm tròn xuống số nguyên. Giữ các dòng chú thích.',[('100','80'),('63','50')]),
        'web':('web',{},'Tạo trang HTML có nút id up với chữ Tăng và thẻ span id count bắt đầu từ 0. Mỗi lần bấm nút số tăng 1. Không cần CSS.',[]),
        'flask':('flask',{},'Tạo Flask app.py. GET / trả trang HTML h1 ghi Xin chào Gọn. GET /api trả JSON {"value":42}.',[]),
        'node':('node',{},'Viết server.js dùng Express. GET / trả HTML với h1 ghi Gọn. GET /api trả JSON {"value":42}.',[]),
    }

def heldout():
    return {
      'order':('python',{},'Viết main.py đọc một dòng số nguyên cách nhau bằng khoảng trắng. In các số duy nhất theo thứ tự xuất hiện đầu tiên, cách nhau bằng một khoảng trắng.',[('3 1 3 7','3 1 7'),('-4 0 -4 2 0','-4 0 2')]),
      'fix2':('python',{'main.py':'from utils import triple\nassert triple(5)==15\nprint(triple(int(input())))\n','utils.py':'def triple(x):\n    return x + 3\n'},None,[('6','18'),('-3','-9')]),
      'toggle':('web',{},'Trang HTML có nút id flip và đoạn văn id status hiển thị Tắt. Mỗi lần bấm nút đổi qua lại giữa Tắt và Bật. Không cần CSS.',[]),
      'api2':('node',{},'Viết server.js với Express, GET / trả HTML có thẻ h1 ghi Giá. GET /api trả JSON {"value":19}.',[]),
    }

def assess(page,folder,case,cases):
    mode,seed,q,checks=cases[case]
    assert not page.locator('#agentStatus.error').count(),page.inner_text('#agentStatus')
    assert not page.locator('#exitStatus.bad').count(),page.inner_text('#exitStatus')
    if mode=='python':
        if case=='module':assert (folder/'main.py').read_text(encoding='utf8')==seed['main.py']
        if case in ('repair','fix2'):assert 'assert ' in (folder/'main.py').read_text(encoding='utf8')
        if case=='large':assert (folder/'main.py').read_text(encoding='utf8').startswith(seed['main.py'].split('def discount')[0])
        for i,(inp,expected) in enumerate(checks):
            if i:
                page.fill('#stdin',inp)
                page.click('#runOptions')
                page.uncheck('#autoFix')
                page.click('#run')
                page.wait_for_selector('#createProject:enabled',state='attached')
            out=page.inner_text('#output').strip()
            assert out==expected,(expected,out[-160:])
    else:
        assert page.locator('#canvas iframe').count(),'missing preview'
        frame=page.frame_locator('iframe')
        if mode=='web':
            btn,span,seq=('up','count',['0','1','2']) if case=='web' else ('flip','status',['Tắt','Bật','Tắt'])
            for i,value in enumerate(seq):
                if i:frame.locator('#'+btn).click(timeout=1800)
                assert frame.locator('#'+span).inner_text(timeout=1800).strip()==value,'interaction'
        else:
            title={'flask':'Xin chào Gọn','node':'Gọn','api2':'Giá'}[case]
            assert frame.locator('h1').inner_text(timeout=1800).strip()==title,'heading'
            root=page.get_attribute('#serverLink','href')
            assert root.startswith('http://127.0.0.1:')
            with chat.opener.open(root+'api',timeout=4) as result:
                assert json.load(result)=={'value':19 if case=='api2' else 42}
            page.click('#stopServer')
            page.wait_for_selector('#serverBar',state='hidden')
            try:chat.opener.open(root,timeout=1)
            except OSError:pass
            else:raise AssertionError('port remained open')

def one(page,root,case,cases,n):
    mode,seed,q,checks=cases[case]
    name=case+'-'+str(n)
    make(page,'#createProject',name)
    folder=root/'Projects'/name
    if seed:
        for f,data in seed.items():(folder/f).write_bytes(data.encode())
        show_files(page)
        page.click('#reloadRepo')
        page.wait_for_selector('#createProject:enabled',state='attached')
    page.click('#runOptions')
    page.check('#autoFix')
    page.select_option('#lang',mode)
    if checks:
        if not page.is_visible('#stdin'):page.click('#stdinToggle')
        page.fill('#stdin',checks[0][0])
    if q:page.fill('#query',q)
    if mode in ('node','flask'):
        page.once('dialog',lambda d: d.accept() if d.type=='confirm' and 'Tin cậy workspace' in d.message else d.dismiss())
    errors.clear()
    prior=[]
    def new_preview(frame):
        if frame.parent_frame and frame.url.startswith('http://127.0.0.1:'):
            # Keep errors attached to their own preview attempt. Preserve
            # network issues and UI issues rather than silently dropping them.
            for err in list(errors):
                if not err.startswith(('http:','https:')) and err in page.text_content('#activity'):
                    prior.append(err)
                    errors.remove(err)
    page.on('framenavigated',new_preview)
    requests.clear()
    start=time.monotonic()
    with Meter() as meter:
        page.click('#send' if q else '#run')
        page.wait_for_selector('#createProject:enabled',state='attached',timeout=625000)
        seconds=round(time.monotonic()-start,2)
        feed=page.text_content('#activity')
        row=dict(case=case,seconds=seconds,calls=list(requests),models=re.findall(r'Dùng Qwen3.5 (\d+B)',feed),repairs=feed.count('Sửa lỗi lần'),status=page.inner_text('#agentStatus'),passed=False)
        try:
            assert seconds<602,'deadline'
            assess(page,folder,case,cases)
            assert not errors,errors
            row['passed']=True
        except Exception as e:
            row['problem']=str(e)[:200]
            print('FAIL',case,row['problem'],feed[-470:],page.text_content('#output')[-220:],flush=True)
    page.remove_listener('framenavigated',new_preview)
    row['prior_preview_errors']=prior
    row['mib']=meter.peak
    return row

if __name__=='__main__':
    cli=argparse.ArgumentParser()
    cli.add_argument('label')
    cli.add_argument('profiles',nargs='+',choices=['lite','quality','auto'])
    cli.add_argument('--holdout',action='store_true')
    cli.add_argument('--only',nargs='+')
    args=cli.parse_args()
    cases=heldout() if args.holdout else build_cases()
    with isolated(models='both',native=True) as (root,proc,url,post),sync_playwright() as play:
        sha=hashlib.sha256((root/'Gon.exe').read_bytes()).hexdigest()
        for j,profile in enumerate(args.profiles):
            path=ROOT/'tests'/('score-'+args.label+'-'+profile+'.json')
            b,page,errors=ui(play,url)
            page.wait_for_selector('.ready',state='attached',timeout=60000)
            page.select_option('#model',profile)
            page.wait_for_selector('#model:enabled',timeout=60000)
            requests=[]
            def track(req):
                if req.url.endswith('/chat'):
                    requests.append(req.post_data_json['model'])
            page.on('request',track)
            rows=[]
            for i,case in enumerate(args.only or cases):
                if page.is_enabled('#release'):
                    page.click('#toggle')
                    page.click('#deviceButton')
                    page.click('#release')
                    page.wait_for_selector('#release:disabled')
                    page.keyboard.press('Escape')
                    page.click('#hide')
                row=one(page,root,case,cases,j*100+i)
                rows.append(row)
                print(profile,case,row['passed'],row['seconds'],row['calls'],row['mib'],flush=True)
                path.write_text(json.dumps(dict(profile=profile,sha256=sha,rows=rows),indent=2,ensure_ascii=False),encoding='utf8')
            b.close()
            print('SCORE',profile,sum(r['passed'] for r in rows),'/',len(rows),'median seconds',median(r['seconds'] for r in rows),flush=True)
