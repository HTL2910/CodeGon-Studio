"""Build the standalone 8 GB bundle. Smoke-test an extracted copy."""
from pathlib import Path
import hashlib
import zipfile
import tempfile
import chat

root=chat.ROOT.resolve()
target=root.parent/'Gon-8GB.zip'
files=[root/'Gon.exe', root/'HUONG-DAN-STUDIO.txt', root/'models'/'Qwen3.5-2B-Q5_K_M.gguf']
for folder in ['engine','Licenses','src','python','native']:
    for f in sorted((root/folder).rglob('*')):
        rel=f.relative_to(root)
        if not f.is_file() or '__pycache__' in rel.parts or '.pyc'==f.suffix:continue
        if rel.parts[:2]==('native','npm-cache') and rel.parts[2]!='_cacache':continue
        if f.name=='.npmrc':continue
        files.append(f)
with zipfile.ZipFile(target,'w') as z:
    for f in files:
        z.write(f,Path('Gon')/f.relative_to(root),
                compress_type=zipfile.ZIP_STORED if f.suffix=='.gguf' else zipfile.ZIP_DEFLATED)
print('ZIP bytes',target.stat().st_size,flush=True)
with target.open('rb') as f:
    print('SHA256',hashlib.file_digest(f,'sha256').hexdigest())
with tempfile.TemporaryDirectory(prefix='verify-8gb-',dir=root/'tests') as tmp:
    assert Path(tmp).resolve().parent==root/'tests'
    with zipfile.ZipFile(target) as z:
        assert len(z.namelist())==len(files)
        assert not any('4B-' in s for s in z.namelist())
        z.extractall(tmp)
    chat.ROOT=Path(tmp)/'Gon'
    (chat.ROOT/'tests').mkdir()
    with chat.launch() as (proc,url,post):
        state=list(post('state'))[0][1]
        assert state['auto']=='lite' and state['lite'] and not state['quality'] and not state['original']
        events=list(post('chat',dict(model='auto',limit=256,messages=[dict(role='user',content='Viết một lời chào ngắn bằng tiếng Việt.')])))
        assert ('done',True) in events and ('model','lite') in events
        print('Auto 2B', ''.join(v for k,v in events if k=='text'))
        print('Peak engine MiB',chat.peak(chat.engine_pid(proc.pid)))
        from agent import ui,sync_playwright,make
        with sync_playwright() as play:
            browser,page,issues=ui(play,url)
            make(page,'#createProject','Portable test')
            make(page,'#addFile','main.py')
            page.fill('#source','from pathlib import Path\nprint(2+2)\nPath("index.html").write_text("<h1>ok</h1>")')
            page.click('#run')
            page.wait_for_selector('#run:enabled')
            assert page.frame_locator('iframe').locator('h1').inner_text()=='ok'
            assert '4' in page.inner_text('#output') and not issues
            browser.close()
        from backend import smoke
        smoke(post)
    assert chat.engine_pid(proc.pid) is None
print('Portable archive OK')
