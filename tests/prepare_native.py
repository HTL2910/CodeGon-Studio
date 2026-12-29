"""Copy only the redistributable Node/npm and CPython/pip runtime, no user config."""
from pathlib import Path
import sys, shutil, zipfile, json, re
import pip
root=Path(__file__).resolve().parents[1]
native=root/'native'
licenses=root/'Licenses'
python=native/'python'
python.mkdir(exist_ok=True)
install=Path(sys.base_prefix)
assert sys.version_info[:2]==(3,13)
for name in ['python.exe','python3.dll','python313.dll','vcruntime140.dll','vcruntime140_1.dll']:
    shutil.copy2(install/name,python/name)
shutil.copy2(install/'LICENSE.txt',licenses/'python313.txt')
dll=python/'DLLs'
dll.mkdir(exist_ok=True)
for f in (install/'DLLs').iterdir():
    if f.suffix.lower() in ['.pyd','.dll'] and not f.name.lower().startswith(('_test','_tkinter','tcl','tk8')):
        shutil.copy2(f,dll/f.name)
lib=install/'Lib'
with zipfile.ZipFile(python/'python313.zip','w',zipfile.ZIP_DEFLATED) as z:
    for path in sorted(lib.glob('**/*.py')):
        name=path.relative_to(lib)
        if name.parts[0] not in ['site-packages','test','idlelib','tkinter','turtledemo','ensurepip','venv'] and 'test' not in name.parts:
            z.write(path,name)
site=python/'Lib'/'site-packages'
site.mkdir(parents=True,exist_ok=True)
for src in [Path(pip.__file__).parent,Path(pip.__file__).parent.parent/('pip-'+pip.__version__+'.dist-info')]:
    shutil.copytree(src,site/src.name,dirs_exist_ok=True,ignore=shutil.ignore_patterns('__pycache__','*.pyc'))
node=Path(shutil.which('node.exe')).parent
shutil.copy2(node/'node.exe',native)
shutil.copytree(node/'node_modules'/'npm',native/'node_modules'/'npm',dirs_exist_ok=True,
                ignore=shutil.ignore_patterns('.npmrc','man','docs'))
shutil.copy2(native/'node_modules'/'npm'/'LICENSE',licenses/'npm.txt')
(native/'npm.cmd').write_text('@echo off\n"%~dp0node.exe" "%~dp0node_modules\\npm\\bin\\npm-cli.js" --prefix "%CD%" %*\n')
(native/'npx.cmd').write_text('@echo off\n"%~dp0node.exe" "%~dp0node_modules\\npm\\bin\\npx-cli.js" %*\n')
(native/'pip.cmd').write_text('@echo off\n"%~dp0python\\python.exe" -m pip %*\n')
notices=[]
seed=root/'tests'/'npm-seed'/'node_modules'
for f in sorted(seed.rglob('*')):
    if f.is_file() and f.name.lower() in ['license','license.txt','license.md','licence','copying','notice']:
        notices.append(str(f.relative_to(seed))+'\n'+f.read_text(encoding='utf-8',errors='replace'))
(licenses/'express-dependencies.txt').write_text('\n\n'.join(notices),encoding='utf-8')
print(sys.version,pip.__version__,len(notices),'licenses')
