"""Check real tokenizer, history trimming, prefix reuse and peak working set on the fast profile."""
import json
from chat import ROOT, launch, engine_pid, peak, clock
with launch() as (proc,url,post):
    list(post('warm',dict(model='lite')))
    pid=engine_pid(proc.pid)
    rows=[]
    messages=[]
    for i in range(9):
        messages.extend([dict(role='user',content=('Bản nháp trước đây đã hoàn thành. '*52)+str(i)),
                         dict(role='assistant',content='Đã ghi nhận.')])
    for q in ['Tên quán là Sen Trắng. Hãy nhắc lại tên quán trong hai từ.',
              'Tên quán vừa nhắc là gì? Chỉ trả lời tên.']:
        messages.append(dict(role='user',content=q))
        info={}
        reply=''
        start=clock()
        for name,val in post('chat',dict(model='lite',messages=messages,limit=512)):
            if name=='text':
                info.setdefault('first_s',round(clock()-start,3))
                reply+=val
            else:
                info[name]=val
        info.update(reply=reply,peak_engine_mib=peak(pid),peak_app_mib=peak(proc.pid))
        print(info,flush=True)
        rows.append(info)
        assert info['context']['tokens']+512+32<=4096
        assert info['context']['dropped']>0 and info['done']
        assert info['peak_engine_mib']<2048
        messages.append(dict(role='assistant',content=reply))
    assert rows[1]['timings']['cache_n']>2000
    assert 'sen trắng' in rows[1]['reply'].lower()
    try:
        list(post('chat',dict(model='lite',messages=[dict(role='user',content='quá dài '*3600)],limit=512)))
        raise AssertionError('accepted oversized question')
    except RuntimeError as e:
        assert 'quá dài' in str(e)
    assert engine_pid(proc.pid)==pid
    (ROOT/'tests'/'long-results.json').write_text(json.dumps(rows,ensure_ascii=False,indent=2),encoding='utf-8')
assert not engine_pid(proc.pid)
