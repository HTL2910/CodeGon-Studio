"""Recheck a completed web artifact separately from any earlier failed drafts."""
from agent import *
from hashlib import sha256
import json,sys
src=Path(sys.argv[1]).resolve()
assert src.is_relative_to(ROOT/'tests') and src.parent.name=='Projects'
files={'index.html':(src/'index.html').read_bytes()}
for name in ['assets/app.js','assets/style.css']:
    if (src/name).is_file(): files[name]=(src/name).read_bytes()
with isolated() as (root,proc,url,post), sync_playwright() as play:
    b,p,errors=ui(play,url)
    make(p,'#createProject','Recheck')
    project=root/'Projects'/'Recheck'
    for name,content in files.items():
        (project/name).parent.mkdir(exist_ok=True)
        (project/name).write_bytes(content)
    show_files(p)
    p.click('#reloadRepo')
    p.wait_for_selector('#run:enabled')
    p.click('#runOptions')
    p.uncheck('#autoFix')
    p.click('#run')
    p.wait_for_selector('#run:enabled')
    f=p.frame_locator('iframe')
    sequence=[]
    for i in range(3):
        if i:f.locator('#up').click(timeout=2500)
        sequence.append(f.locator('#count').inner_text(timeout=2500))
    assert not errors and sequence==['0','1','2'],(errors,sequence)
    report=dict(original=src.name,hashes={name:sha256(content).hexdigest() for name,content in files.items()},
                values=sequence,errors=errors,auto_fix=False,passed=True)
    print(report)
    (ROOT/'tests'/('preview-recheck-'+src.name+'.json')).write_text(json.dumps(report,indent=2),encoding='utf8')
    b.close()
