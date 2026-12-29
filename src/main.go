package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web/*
var web embed.FS
var base string

type app struct {
	native      nativeHost
	tasks       taskClock
	studio      studio
	origin, key string
	exit        chan struct{}
	seen        atomic.Int64
	current     atomic.Pointer[engine]
	mu          sync.Mutex
	used        time.Time
}

func (a *app) stop() {
	a.current.Swap(nil).stop()
}
func (a *app) state(say report) {
	m, err := memory()
	if err != nil {
		say("error", err.Error())
		return
	}
	active := ""
	if e := a.current.Load(); e.alive() {
		active = e.id
	}
	hasLarge := quality.present()
	auto := pick(m, hasLarge).id
	if active == "quality" {
		auto = "quality"
	}
	say("state", map[string]any{"auto": auto, "running": active, "free": m.free / mib, "total": m.total / mib, "quality": hasLarge, "lite": lite.present(), "original": original.present() && m.total >= 30*1024*mib})
}
func (a *app) run(ctx context.Context, x input, warm bool, say report) error {
	if x.Model != "auto" {
		if _, ok := profiles[x.Model]; !ok {
			return errors.New("Model không hợp lệ.")
		}
	}
	if !warm {
		if err := x.validate(); err != nil {
			return err
		}
	}
	if warm && x.Model == "original" {
		return nil
	}
	// Wait briefly for cancellation of a previous stream or completion of preload.
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	for !a.mu.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return errors.New("Đang trả lời ở cửa sổ khác. Hãy thử lại sau.")
		case <-time.After(50 * time.Millisecond):
		}
	}
	defer a.mu.Unlock()
	defer func() { a.used = time.Now() }()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	e := a.current.Load()
	reuse := e.alive() && x.Model == e.id
	if e.alive() && x.Model == "auto" {
		m, err := memory()
		if err != nil {
			return err
		}
		reuse = e.id == "quality" || (e.id == "lite" && pick(m, quality.present()).id == "lite")
	}
	if !reuse {
		a.stop()
		p := profiles[x.Model]
		if x.Model == "auto" {
			m, err := memory()
			if err != nil {
				return err
			}
			p = pick(m, quality.present())
		}
		var err error
		e, err = start(ctx, p, say)
		if err != nil && x.Model == "auto" && p.id == "quality" && ctx.Err() == nil {
			say("notice", "Không nạp được bản 4B. Đang chuyển sang 2B.")
			e, err = start(ctx, lite, say)
		}
		if err != nil {
			return err
		}
		a.current.Store(e)
		if warm {
			// Prefill only the invariant system turn, with no generated tokens.
			sys := systemPrompt("", false)
			prompt := "<|im_start|>system\n" + sys + "<|im_end|>\n"
			var rendered struct{ Prompt string }
			if err := e.json(ctx, "/apply-template", map[string]any{
				"messages":             []message{{Role: "system", Content: sys}},
				"chat_template_kwargs": map[string]bool{"enable_thinking": false},
			}, &rendered); err == nil && rendered.Prompt != "" {
				prompt = rendered.Prompt
			}
			var result struct{}
			_ = e.json(ctx, "/completion", map[string]any{
				"prompt":    prompt,
				"n_predict": 0, "cache_prompt": true,
			}, &result)
		}
	}
	say("model", e.id)
	if warm {
		return nil
	}
	say("status", "Đang đọc tin nhắn…")
	return e.explain(e.answer(ctx, x, say))
}
func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; frame-src 'self' http://127.0.0.1:*; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; img-src 'self' data:")
	h.Set("X-Content-Type-Options", "nosniff")
	if "http://"+r.Host != a.origin {
		http.Error(w, "Local only", 403)
		return
	}
	if r.Method == "GET" {
		a.asset(w, r)
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != a.origin || r.Header.Get("X-Session") != a.key {
		http.Error(w, "Denied", 403)
		return
	}
	a.seen.Store(time.Now().Unix())
	if r.URL.Path == "/state" || r.URL.Path == "/release" || r.URL.Path == "/quit" {
		if _, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 1024)); err != nil {
			http.Error(w, "Body too large", 413)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	h.Set("Content-Type", "application/x-ndjson; charset=utf-8")
	enc := json.NewEncoder(w)
	say := func(k string, v any) {
		if err := enc.Encode(map[string]any{"type": k, "value": v}); err != nil {
			cancel()
			return
		}
		w.(http.Flusher).Flush()
	}
	taskID := r.Header.Get("X-Task")
	if r.URL.Path == "/task" {
		var op struct{ Action, ID string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&op) != nil {
			say("error", "Thiếu tác vụ.")
			return
		}
		switch op.Action {
		case "begin":
			if err := a.tasks.begin(op.ID, 10*time.Minute); err != nil {
				say("error", err.Error())
				return
			}
		case "finish", "cancel":
			a.tasks.end(op.ID, op.Action == "finish")
		default:
			say("error", "Thao tác không hợp lệ.")
			return
		}
		say("done", true)
		return
	}
	if taskID != "" {
		timed, done, err := a.tasks.request(taskID, ctx)
		if err != nil {
			say("error", err.Error())
			return
		}
		ctx = timed
		defer done()
	}
	switch r.URL.Path {
	case "/history":
		var op historyOp
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, archiveLimit+65536))
		if dec.Decode(&op) != nil || dec.Decode(new(any)) != io.EOF {
			say("error", "Dữ liệu lịch sử không hợp lệ hoặc quá lớn.")
			return
		}
		value, err := a.studio.history(op)
		if err != nil {
			say("error", err.Error())
			return
		}
		say("history", value)
		say("done", true)
	case "/native":
		var op nativeRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
		if dec.Decode(&op) != nil || dec.Decode(new(any)) != io.EOF {
			say("error", "Yêu cầu terminal không hợp lệ.")
			return
		}
		if op.Action == "start" && op.Kind != "shell" {
			op.task = taskID
		}
		v, err := a.nativeRequest(op)
		if err != nil {
			say("error", err.Error())
			return
		}
		say("native", v)
		say("done", true)
	case "/project":
		var op projectOp
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		if dec.Decode(&op) != nil || dec.Decode(new(any)) != io.EOF {
			say("error", "Yêu cầu dự án không hợp lệ.")
			return
		}
		if ctx.Err() != nil {
			say("error", "Tác vụ đã dừng.")
			return
		}
		value, err := a.studio.request(op)
		if err != nil {
			say("error", err.Error())
			return
		}
		say("project", value)
		say("done", true)
	case "/state":
		a.state(say)
	case "/quit":
		data := "{\"type\":\"done\",\"value\":true}\n"
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		io.WriteString(w, data)
		w.(http.Flusher).Flush()
		select {
		case a.exit <- struct{}{}:
		default:
		}
	case "/release":
		if !a.mu.TryLock() {
			say("error", "Hãy dừng câu trả lời trước khi giải phóng RAM.")
			return
		}
		a.stop()
		a.mu.Unlock()
		say("done", true)
	case "/chat", "/warm":
		var x input
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
		if dec.Decode(&x) != nil || dec.Decode(new(any)) != io.EOF {
			say("error", "Dữ liệu không hợp lệ hoặc quá dài.")
			return
		}
		if err := a.run(ctx, x, r.URL.Path == "/warm", say); err != nil {
			say("error", err.Error())
			return
		}
		say("done", true)
	default:
		http.NotFound(w, r)
	}
}
func main() {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	base = filepath.Dir(exe)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	a := &app{origin: "http://" + l.Addr().String(), key: secret(), exit: make(chan struct{}, 1)}
	a.seen.Store(time.Now().Unix())
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second}
	go srv.Serve(l)
	url := a.origin + "/#" + a.key
	fmt.Println(url)
	if os.Getenv("CODEGON_TEST") == "" {
		c := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
		if c.Start() == nil {
			go c.Wait()
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-a.exit:
		case <-sig:
		case <-tick.C:
			if !a.mu.TryLock() {
				continue
			}
			if time.Since(a.used) >= 5*time.Minute {
				a.stop()
			}
			a.mu.Unlock()
			if time.Now().Unix()-a.seen.Load() < 120 {
				continue
			}
		}
		shutdown, cancel := context.WithTimeout(context.Background(), time.Second)
		if srv.Shutdown(shutdown) != nil {
			srv.Close()
		}
		cancel()
		a.native.shutdown()
		a.mu.Lock()
		a.stop()
		a.mu.Unlock()
		return
	}
}
