package main

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var assets = map[string]string{
	"/memory.js":   "memory.js",
	"/planner.js":  "planner.js",
	"/intent.js":   "intent.js",
	"/tools.js":    "tools.js",
	"/desk.css":    "desk.css",
	"/terminal.js": "terminal.js",
	"/":            "index.html", "/chat.js": "chat.js", "/chat.css": "chat.css", "/gon.svg": "gon.svg",
	"/agent.js": "agent.js", "/agent.css": "agent.css", "/runner.js": "runner.js",
	"/python/pyodide.js": "pyodide.js", "/python/pyodide.asm.js": "pyodide.asm.js", "/python/pyodide.asm.wasm": "pyodide.asm.wasm",
	"/python/pyodide-lock.json": "pyodide-lock.json", "/python/python_stdlib.zip": "python_stdlib.zip",
}
var mimeTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".json": "application/json", ".wasm": "application/wasm", ".zip": "application/zip",
}

func (a *app) asset(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/view/") {
		a.preview(w, r)
		return
	}
	name, ok := assets[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mimeTypes[path.Ext(name)])
	if name == "runner.js" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self'; worker-src 'none'")
	}
	if strings.HasPrefix(r.URL.Path, "/python/") {
		f, err := os.Open(filepath.Join(base, "python", name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeContent(w, r, name, st.ModTime(), f)
		return
	}
	data, err := web.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Write(data)
}

// Only one short-lived in-memory preview. It cannot see the UI session
// key or read the on-disk workspace. Relative URLs stay inside its snapshot.
type preview struct {
	token string
	files map[string]string
}

func (v *preview) url(n string) string {
	return (&url.URL{Path: "/view/" + v.token + "/" + n}).EscapedPath()
}

var doctype = regexp.MustCompile(`(?i)^\s*<!doctype[^>]*>`)
var externalScript = regexp.MustCompile(`(?i)<script(\s+[^>]*?\bsrc\s*=)`)

const bridge = `<script>
(()=>{
 const notify=(type,value)=>parent.postMessage({gon:true,type,value:String(value).slice(0,2400)},'*');
 const show=x=>{try{return typeof x==='string'?x:JSON.stringify(x)}catch{return String(x)}};
 let lines=0;
 for(const method of ['log','warn','error','info']){
  const native=console[method].bind(console);
  console[method]=(...args)=>{native(...args);if(lines++<100)notify(method==='error'?'error':'log',args.map(show).join(' '))};
 }
 addEventListener('error',e=>{
  const msg=e.message?e.message+' ('+(e.filename||'').split('/').pop()+':'+e.lineno+')':'Không nạp được '+(e.target.getAttribute?.('src')||e.target.getAttribute?.('href')||'tài nguyên');
  notify('error',msg)
 },true);
 addEventListener('unhandledrejection',e=>notify('error',e.reason));
 addEventListener('message',async e=>{
  if(e.source!==parent||!Array.isArray(e.data?.steps))return;
  try{
   for(const step of e.data.steps.slice(0,27)){
    const item=document.querySelector(step.selector);
    if(!item)throw Error('Không tìm thấy '+step.selector);
    if(step.click){item.click();await new Promise(r=>setTimeout(r,80))}
    if(step.text!=null&&item.textContent.trim()!==String(step.text))throw Error(step.selector+' cần hiển thị '+step.text+', thực tế '+item.textContent.slice(0,100));
   }
   notify('checked','')
  }catch(err){notify('checked',err.message)}
 });
 addEventListener('load',()=>setTimeout(()=>notify('ready',''),180));
})();
</script>`

func (a *app) preview(w http.ResponseWriter, r *http.Request) {
	a.studio.Lock()
	v := a.studio.view
	a.studio.Unlock()
	if v == nil || !strings.HasPrefix(r.URL.Path, v.url("")) {
		http.NotFound(w, r)
		return
	}
	n := strings.TrimPrefix(r.URL.Path, v.url(""))
	src, ok := v.files[n]
	if !ok || r.Header.Get("Sec-Fetch-Dest") == "document" {
		http.NotFound(w, r)
		return
	}
	root := a.origin + v.url("")
	h := w.Header()
	h.Set("Content-Security-Policy", fmt.Sprintf("sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' %[1]s; style-src 'unsafe-inline' %[1]s; img-src data: blob: %[1]s; font-src data: %[1]s; connect-src %[1]s; frame-ancestors 'self'; base-uri 'none'; form-action 'none'; object-src 'none'; worker-src 'none'", root))
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-DNS-Prefetch-Control", "off")
	mime := mimeTypes[strings.ToLower(path.Ext(n))]
	if mime == "" {
		mime = "text/plain; charset=utf-8"
	}
	h.Set("Content-Type", mime)
	if strings.EqualFold(path.Ext(n), ".html") {
		prefix := doctype.FindString(src)
		src = prefix + bridge + externalScript.ReplaceAllString(src[len(prefix):], `<script crossorigin="anonymous"$1`)
	}
	w.Write([]byte(src))
}
