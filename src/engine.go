package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type report func(string, any)
type engine struct {
	profile
	cmd      *exec.Cmd
	url, key string
	done     chan struct{}
	low      atomic.Bool
}

var loopback = &http.Client{Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func secret() string {
	var buf [24]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf[:])
}

// On Win64 the limit flags start at byte 16 of JOBOBJECT_EXTENDED_LIMIT_INFORMATION.
// Assign just the inference process. If the UI is force-closed Windows reaps it.
func ownProcess(pid int) syscall.Handle {
	return processJob(pid, 0)
}
func processJob(pid int, budget uint64) syscall.Handle {
	h, err := syscall.OpenProcess(0x100|0x1, false, uint32(pid)) // SET_QUOTA | TERMINATE
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(h)
	job, _, _ := kernel.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		return 0
	}
	var limits [18]uint64
	limits[2] = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if budget > 0 {
		limits[2] |= 0x200 // JOB_OBJECT_LIMIT_JOB_MEMORY
		limits[15] = budget
	}
	ok, _, _ := kernel.NewProc("SetInformationJobObject").Call(job, 9, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	if ok != 0 {
		ok, _, _ = kernel.NewProc("AssignProcessToJobObject").Call(job, uintptr(h))
	}
	if ok == 0 {
		syscall.CloseHandle(syscall.Handle(job))
		return 0
	}
	return syscall.Handle(job)
}
func (e *engine) alive() bool {
	if e == nil {
		return false
	}
	select {
	case <-e.done:
		return false
	default:
		return true
	}
}
func (e *engine) stop() {
	if e == nil {
		return
	}
	_ = e.cmd.Process.Kill()
	<-e.done
}
func (e *engine) guard() {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-e.done:
			return
		case <-tick.C:
			m, err := memory()
			if err != nil || m.free < uint64(e.reserve)*mib {
				e.low.Store(true)
				_ = e.cmd.Process.Kill()
				return
			}
		}
	}
}
func (e *engine) explain(err error) error {
	if e.low.Load() {
		return errors.New("Đã dừng model để giữ RAM cho Windows. Hãy đóng bớt ứng dụng rồi chọn bản 2B.")
	}
	return err
}
func (e *engine) call(ctx context.Context, path string, data any) (*http.Response, error) {
	var body io.Reader
	method := "GET"
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, e.url+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+e.key)
	req.Header.Set("Content-Type", "application/json")
	return loopback.Do(req)
}
func (e *engine) ready(ctx context.Context) error {
	deadline, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	tick := time.NewTicker(125 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-deadline.Done():
			return fmt.Errorf("Nạp model quá lâu. Hãy thử bản nhẹ 2B.")
		case <-e.done:
			return errors.New("Engine dừng khi nạp. Kiểm tra dung lượng RAM và thư mục engine.")
		case <-tick.C:
			probe, end := context.WithTimeout(deadline, time.Second)
			r, err := e.call(probe, "/v1/models", nil)
			if r != nil {
				r.Body.Close()
			}
			end()
			if err == nil && r.StatusCode == 200 {
				return nil
			}
		}
	}
}

func start(ctx context.Context, p profile, say report) (*engine, error) {
	if !p.present() {
		return nil, errors.New("Thiếu tệp " + p.label + " hoặc kích thước không khớp.")
	}
	m, err := memory()
	if err != nil {
		return nil, err
	}
	if err = p.check(m); err != nil {
		return nil, err
	}
	if err = p.verify(ctx, say); err != nil {
		return nil, err
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	url := "http://" + l.Addr().String()
	port := fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	dir := filepath.Join(base, "engine")
	c := exec.Command(filepath.Join(dir, "llama-server.exe"), p.args(filepath.Join(p.dir(), p.parts[0].name), port)...)
	c.Dir = dir
	hide(c)
	e := &engine{profile: p, cmd: c, key: secret(), url: url, done: make(chan struct{})}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "LLAMA_") {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "LLAMA_API_KEY="+e.key)
	if os.Getenv("CODEGON_DEBUG") == "1" {
		c.Stderr = os.Stderr
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	say("status", "Đang nạp "+p.label+"…")
	if err = c.Start(); err != nil {
		return nil, errors.New("Không mở được llama-server.exe. Hãy giải nén đầy đủ thư mục engine.")
	}
	job := ownProcess(c.Process.Pid)
	go func() {
		_ = c.Wait()
		if job != 0 {
			syscall.CloseHandle(job)
		}
		close(e.done)
	}()
	go e.guard()
	if err = e.ready(ctx); err != nil {
		e.stop()
		return nil, e.explain(err)
	}
	return e, nil
}
