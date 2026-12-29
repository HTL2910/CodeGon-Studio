"""Offline integration / latency check. Run with Python 3 x64 on Windows."""
import ctypes as c
from ctypes import wintypes as w
import json, os, subprocess, time, sys, urllib.request
from pathlib import Path
from contextlib import contextmanager

ROOT=Path(__file__).resolve().parents[1]
clock=time.perf_counter
opener=urllib.request.build_opener(urllib.request.ProxyHandler({}))
k=c.WinDLL("kernel32")
k.CreateToolhelp32Snapshot.restype=w.HANDLE
k.OpenProcess.restype=w.HANDLE
class Entry(c.Structure):
    _fields_=[('size',w.DWORD),('usage',w.DWORD),('pid',w.DWORD),('heap',c.c_size_t),('mid',w.DWORD),
              ('threads',w.DWORD),('parent',w.DWORD),('pri',w.LONG),('flags',w.DWORD),('exe',w.WCHAR*260)]
class Counters(c.Structure):
    _fields_=[('size',w.DWORD),('faults',w.DWORD),('peak',c.c_size_t),('rss',c.c_size_t),('rest',c.c_size_t*6)]
def engine_pid(parent):
    snap=w.HANDLE(k.CreateToolhelp32Snapshot(2,0))
    ent=Entry()
    ent.size=c.sizeof(ent)
    more=k.Process32FirstW(snap,c.byref(ent))
    try:
        while more:
            if ent.parent==parent and ent.exe.lower()=='llama-server.exe':
                return ent.pid
            more=k.Process32NextW(snap,c.byref(ent))
    finally:
        k.CloseHandle(snap)
def peak(pid):
    assert pid
    handle=w.HANDLE(k.OpenProcess(0x410,0,pid))
    data=Counters()
    data.size=c.sizeof(data)
    try:
        assert k.K32GetProcessMemoryInfo(handle,c.byref(data),data.size)
        return round(data.peak/1048576,1)
    finally:
        k.CloseHandle(handle)
@contextmanager
def launch():
    with (ROOT/'tests'/'server.log').open('wb') as log:
        startup=subprocess.STARTUPINFO()
        startup.dwFlags|=subprocess.STARTF_USESHOWWINDOW
        startup.wShowWindow=subprocess.SW_HIDE
        proc=subprocess.Popen([str(ROOT/'Gon.exe')],env=dict(os.environ,CODEGON_TEST="1",CODEGON_DEBUG="1"),
                              stdout=subprocess.PIPE,stderr=log,creationflags=subprocess.CREATE_NO_WINDOW,startupinfo=startup)
        url=proc.stdout.readline().decode().strip()
        origin,key=url.split('/#')
        def post(path,body=None):
            req=urllib.request.Request(origin+'/'+path,json.dumps(body or {}).encode(),
                                       {'Origin':origin,'X-Session':key,'Content-Type':'application/json'})
            with opener.open(req,timeout=120) as res:
                for line in res:
                    event=json.loads(line)
                    if event['type']=='error':
                        raise RuntimeError(event['value'])
                    yield event['type'],event['value']
        try:
            yield proc,url,post
        finally:
            try:
                if proc.poll() is None:
                    list(post('quit'))
                    proc.wait(5)
            finally:
                if proc.poll() is None:
                    proc.kill()
                    proc.wait()

def test():
    rows=[]
    with launch() as (proc,url,post):
        print(list(post('state')))
        for model in ('lite','quality'):
            messages=[]
            start=clock()
            print(list(post('warm',{'model':model})))
            warm=round(clock()-start,3)
            pid=engine_pid(proc.pid)
            for query in [
                'Mình tên là An, đang học làm bánh mì ở Huế. Hãy chào mình bằng một câu ngắn.',
                'Mình tên gì, đang học làm gì và ở đâu? Chỉ trả lời một câu.',
                'Viết một tin nhắn thân mật, khoảng 40 từ, rủ bạn qua nhà nếm mẻ bánh đầu tiên của mình lúc 4 giờ chiều thứ Bảy.'
            ]:
                messages.append(dict(role='user',content=query))
                info=dict(model=model,question=query,load_s=warm)
                start=clock()
                reply=''
                for name,value in post('chat',dict(model=model,messages=messages,limit=256)):
                    if name=='text':
                        info.setdefault('first_s',round(clock()-start,3))
                        reply+=value
                    else:
                        info[name]=value
                assert info['done'] and reply.strip() and '<think>' not in reply and '<|im_' not in reply
                assert engine_pid(proc.pid)==pid
                info.update(answer=reply,total_s=round(clock()-start,3),peak_engine_mib=peak(pid),peak_app_mib=peak(proc.pid))
                messages.append(dict(role='assistant',content=reply))
                print(info,flush=True)
                rows.append(info)
            assert list(post('release'))==[('done',True)]
            assert engine_pid(proc.pid) is None
    (ROOT/'tests'/'chat-results.json').write_text(json.dumps(rows,indent=2,ensure_ascii=False),encoding="utf8")
if __name__=='__main__':
    sys.stdout.reconfigure(encoding='utf-8')
    test()
