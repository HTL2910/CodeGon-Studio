package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

type nativeRequest struct {
	task                                                           string
	Action, Name, Rev, Grant, Kind, Entry, Command, ID, Text, Slot string
	Online                                                         bool
}
type nativeHost struct {
	mu                          sync.Mutex
	project, folder, grant, cwd string
	terminal, server            *taskProcess
}
type step struct {
	title, exe   string
	args         []string
	serve        bool
	stdin        string
	closeStdin   bool
	marker, hash string
}
type processStatus struct {
	ID       string `json:"id"`
	Log      string `json:"log"`
	URL      string `json:"url"`
	Phase    string `json:"phase"`
	Code     int    `json:"code"`
	HTTP     int    `json:"http"`
	Finished bool   `json:"finished"`
}
type taskProcess struct {
	mu     sync.Mutex
	status processStatus
	cancel context.CancelFunc
	stdin  io.WriteCloser
	done   chan struct{}
}

func (t *taskProcess) Write(buf []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.status.Log += string(buf)
	if len(t.status.Log) > 65536 {
		t.status.Log = t.status.Log[len(t.status.Log)-65536:]
		for len(t.status.Log) > 0 && !utf8.RuneStart(t.status.Log[0]) {
			t.status.Log = t.status.Log[1:]
		}
	}
	return len(buf), nil
}
func (t *taskProcess) state() processStatus { t.mu.Lock(); defer t.mu.Unlock(); return t.status }
func (t *taskProcess) stop() {
	if t == nil {
		return
	}
	t.cancel()
	<-t.done
}
func (h *nativeHost) clear() {
	h.terminal.stop()
	h.server.stop()
	h.terminal = nil
	h.server = nil
	h.project = ""
	h.grant = ""
	h.folder = ""
	h.cwd = ""
}
func (h *nativeHost) shutdown() { h.mu.Lock(); defer h.mu.Unlock(); h.clear() }

func (a *app) nativeRequest(x nativeRequest) (any, error) {
	h := &a.native
	h.mu.Lock()
	defer h.mu.Unlock()
	if x.Action == "trust" {
		result, err := a.studio.request(projectOp{Action: "read", Name: x.Name})
		if err != nil {
			return nil, err
		}
		p := result.(project)
		if p.Rev != x.Rev {
			return nil, errors.New("Dự án đã đổi. Hãy tải lại trước khi bật terminal.")
		}
		h.clear()
		h.grant = secret()
		h.project = p.Name
		h.folder = p.Folder
		h.cwd = p.Folder
		return h.grant, nil
	}
	if h.grant == "" || x.Grant != h.grant || x.Name != h.project {
		return nil, errors.New("Chưa bật quyền chạy trên máy cho thư mục này.")
	}
	if x.Action == "release" {
		h.clear()
		return true, nil
	}
	job := &h.terminal
	if x.Slot == "server" {
		job = &h.server
	} else if x.Slot != "terminal" {
		return nil, errors.New("Thiếu loại tiến trình.")
	}
	if x.Action != "start" {
		if *job == nil || (*job).status.ID != x.ID {
			return nil, errors.New("Tiến trình không còn tồn tại.")
		}
		t := *job
		switch x.Action {
		case "check":
			if x.Slot != "server" {
				return nil, errors.New("Chỉ kiểm thử server của tác vụ.")
			}
			return testEndpoint(t.state().URL, x.Text)
		case "stop":
			t.stop()
		case "input":
			t.mu.Lock()
			in := t.stdin
			t.mu.Unlock()
			if in == nil || len(x.Text) > 2048 {
				return nil, errors.New("Tiến trình không nhận đầu vào.")
			}
			go func() { _, _ = io.WriteString(in, x.Text+"\r\n") }()
		case "status":
		default:
			return nil, errors.New("Thao tác terminal không hợp lệ.")
		}
		return t.state(), nil
	}
	if *job != nil && !(*job).state().Finished {
		return nil, errors.New("Hãy dừng tiến trình trước khi chạy lệnh mới.")
	}
	result, err := a.studio.request(projectOp{Action: "read", Name: x.Name})
	if err != nil {
		return nil, err
	}
	p := result.(project)
	if p.Folder != h.folder || p.Rev != x.Rev {
		return nil, errors.New("Thư mục đã thay đổi. Hãy tải lại dự án.")
	}
	mem, err := memory()
	if err != nil || mem.free < 1152*mib {
		return nil, errors.New("Cần thêm RAM để chạy. Hãy giải phóng model hoặc đóng bớt ứng dụng.")
	}
	folder := h.folder
	if x.Kind == "shell" {
		folder = h.cwd
		if cd, ok := changeDir(folder, h.folder, x.Command); ok {
			if cd == "" {
				return nil, errors.New("Chỉ chuyển được tới thư mục con trong workspace.")
			}
			h.cwd = cd
			return processStatus{Finished: true, Log: cd + "\n", Phase: "cd"}, nil
		}
	}
	port, err := getPort()
	if err != nil {
		return nil, err
	}
	tools := filepath.Join(base, "native")
	deps := filepath.Join(base, ".envs", fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(h.folder))))[:20])
	if err := os.MkdirAll(filepath.Join(deps, "site"), 0700); err != nil {
		return nil, err
	}
	plan, err := commands(x, p, tools, deps, port)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	t := &taskProcess{status: processStatus{ID: secret(), Phase: "start", Code: -1}, cancel: cancel, done: make(chan struct{})}
	if err := a.tasks.track(x.task, t); err != nil {
		cancel()
		return nil, err
	}
	*job = t
	env := nativeEnv(tools, deps, port, x.Online)
	go t.run(ctx, plan, folder, env, port)
	return t.state(), nil
}
func testEndpoint(origin, path string) (any, error) {
	if origin == "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || len(path) > 1024 {
		return nil, errors.New("Cần đường dẫn nội bộ của backend đang chạy.")
	}
	u, err := url.ParseRequestURI(path)
	if err != nil || u.IsAbs() || u.Host != "" {
		return nil, errors.New("Đường dẫn kiểm thử không hợp lệ.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", origin+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := loopback.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	return map[string]any{"code": res.StatusCode, "body": string(data)}, nil
}
func getPort() (string, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port), nil
}

// Bound output and lifetime even if the application spawns child processes.
func (t *taskProcess) run(ctx context.Context, plan []step, folder string, env []string, port string) {
	defer close(t.done)
	defer t.cancel()
	code := 0
	for _, s := range plan {
		if ctx.Err() != nil {
			code = -1
			break
		}
		t.mu.Lock()
		t.status.Phase = s.title
		t.mu.Unlock()
		fmt.Fprintln(t, "›", s.title)
		var err error
		code, err = t.execute(ctx, s, folder, env, port)
		if err != nil {
			if code == 0 {
				code = -1
			}
			fmt.Fprintln(t, "\n"+err.Error())
			break
		}
		if s.marker != "" {
			_ = os.WriteFile(s.marker, []byte(s.hash), 0600)
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.status.Code = code
	t.status.Finished = true
	t.status.URL = ""
}
func (t *taskProcess) execute(ctx context.Context, s step, folder string, env []string, port string) (int, error) {
	cmd := exec.Command(s.exe, s.args...)
	cmd.Dir = folder
	cmd.Env = env
	cmd.Stdout = t
	cmd.Stderr = t
	hide(cmd)
	cmd.WaitDelay = 1500 * time.Millisecond
	in, err := cmd.StdinPipe()
	if err != nil {
		return -1, err
	}
	if err = cmd.Start(); err != nil {
		return -1, err
	}
	job := processJob(cmd.Process.Pid, 768*mib)
	if job == 0 {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return -1, errors.New("Không đặt được giới hạn tiến trình Windows.")
	}
	if s.closeStdin {
		data := s.stdin
		if data != "" && !strings.HasSuffix(data, "\n") {
			data += "\n"
		}
		go func() {
			if data != "" {
				_, _ = io.WriteString(in, data)
			}
			_ = in.Close()
		}()
	} else {
		t.mu.Lock()
		t.stdin = in
		t.mu.Unlock()
		defer func() { t.mu.Lock(); t.stdin = nil; t.mu.Unlock(); in.Close() }()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	start := time.Now()
	address := "http://127.0.0.1:" + port
	probed := false
	var reason error
	for reason == nil {
		select {
		case err := <-done:
			syscall.CloseHandle(job)
			if err == nil && s.serve {
				return -1, errors.New("Máy chủ đã kết thúc. Kiểm tra lệnh khởi động.")
			}
			return cmd.ProcessState.ExitCode(), err
		case <-ctx.Done():
			reason = errors.New("Đã dừng tiến trình.")
		case <-tick.C:
			mem, err := memory()
			switch {
			case err != nil || mem.free < 768*mib:
				reason = errors.New("Đã dừng để giữ RAM cho Windows.")
			case s.serve && !probed && time.Since(start) > 40*time.Second:
				reason = errors.New("Không thấy máy chủ. Hãy dùng PORT và HOST trong môi trường.")
			case !s.serve && time.Since(start) > 10*time.Minute:
				reason = errors.New("Đã hết 10 phút chạy lệnh.")
			case !probed && (s.serve || s.title == "PowerShell"):
				// Check TCP first. Do not send requests to unrelated local services.
				conn, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 100*time.Millisecond)
				if err != nil {
					continue
				}
				conn.Close()
				check, cancel := context.WithTimeout(ctx, 4*time.Second)
				req, _ := http.NewRequestWithContext(check, "GET", address+"/", nil)
				res, err := loopback.Do(req)
				if err == nil {
					res.Body.Close()
					t.mu.Lock()
					t.status.URL = address
					t.status.HTTP = res.StatusCode
					t.mu.Unlock()
					probed = true
				}
				cancel()
			}
		}
	}
	syscall.CloseHandle(job)
	<-done
	return -1, reason
}

func changeDir(cwd, root, command string) (string, bool) {
	text := strings.TrimSpace(command)
	if !strings.HasPrefix(strings.ToLower(text), "cd ") {
		return "", false
	}
	arg := strings.Trim(strings.TrimSpace(text[3:]), "'\"")
	if !filepath.IsAbs(arg) {
		arg = filepath.Join(cwd, arg)
	}
	dir, err := filepath.EvalSymlinks(arg)
	if err != nil {
		return "", true
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", true
	}
	rel, err := filepath.Rel(resolved, dir)
	st, sterr := os.Stat(dir)
	if err != nil || !filepath.IsLocal(rel) || sterr != nil || !st.IsDir() {
		return "", true
	}
	return dir, true
}

// No inherited application tokens, cloud credentials, Python environment
// or npm proxy settings. This is a real local process, not a security sandbox.
func nativeEnv(tools, deps, port string, online bool) []string {
	env := []string{}
	for _, k := range []string{"SystemRoot", "WINDIR", "ComSpec", "TEMP", "TMP", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "ProgramFiles", "ProgramFiles(x86)", "ProgramData", "PATHEXT", "SystemDrive", "NUMBER_OF_PROCESSORS", "PROCESSOR_ARCHITECTURE", "OS", "USERNAME", "HOMEDRIVE", "HOMEPATH"} {
		if val := os.Getenv(k); val != "" {
			env = append(env, k+"="+val)
		}
	}
	env = append(env,
		"PATH="+strings.Join([]string{tools, filepath.Join(tools, "python"), filepath.Join(deps, "site", "Scripts"), os.Getenv("PATH")}, ";"),
		"PYTHONNOUSERSITE=1", "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8", "PYTHONDONTWRITEBYTECODE=1", "PYTHONUNBUFFERED=1",
		"PYTHONPATH="+filepath.Join(deps, "site"), "PIP_TARGET="+filepath.Join(deps, "site"), "PIP_DISABLE_PIP_VERSION_CHECK=1",
		"PIP_CONFIG_FILE=NUL", "PIP_NO_INPUT=1", "PIP_RETRIES=1", "PIP_TIMEOUT=15",
		"PIP_FIND_LINKS="+fileURL(filepath.Join(tools, "wheels")),
		"NPM_CONFIG_CACHE="+filepath.Join(tools, "npm-cache"), "NPM_CONFIG_USERCONFIG="+filepath.Join(deps, "npmrc"),
		"NPM_CONFIG_UPDATE_NOTIFIER=false", "NPM_CONFIG_FUND=false", "NPM_CONFIG_AUDIT=false", "NPM_CONFIG_IGNORE_SCRIPTS=true",
		"NPM_CONFIG_FETCH_RETRIES=1", "NPM_CONFIG_FETCH_TIMEOUT=20000", "NPM_CONFIG_PROGRESS=false",
		"NODE_OPTIONS=--max-old-space-size=320", "UV_THREADPOOL_SIZE=2", "OPENBLAS_NUM_THREADS=1", "OMP_NUM_THREADS=2",
		"FLASK_DEBUG=0", "FLASK_SKIP_DOTENV=1", "FLASK_RUN_HOST=127.0.0.1", "FLASK_RUN_PORT="+port,
		"HOST=127.0.0.1", "PORT="+port, "BROWSER=none", "NO_COLOR=1",
	)
	if !online {
		env = append(env, "NPM_CONFIG_OFFLINE=true", "PIP_NO_INDEX=1", "PIP_ONLY_BINARY=:all:")
	}
	return env
}
func fileURL(dir string) string {
	return (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(dir)}).String()
}

var expressUse = regexp.MustCompile(`(?i)(?:require\s*\(\s*|from\s*)["']express["']`)
var safePackage = regexp.MustCompile(`^(@[a-zA-Z0-9_-]+/)?[a-zA-Z0-9_][a-zA-Z0-9_.-]*(@[a-zA-Z0-9_.*^~-]+)?$`)
var safeWheel = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*([=<>!~]{1,2}[a-zA-Z0-9_.*+-]+)?$`)

func size(path string) int64 {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0
	}
	return info.Size()
}

func commands(x nativeRequest, p project, tools, deps, port string) ([]step, error) {
	py := filepath.Join(tools, "python", "python.exe")
	node := filepath.Join(tools, "node.exe")
	npm := filepath.Join(tools, "node_modules", "npm", "bin", "npm-cli.js")
	var plan []step
	add := func(title, exe string, serve bool, args ...string) {
		plan = append(plan, step{title: title, exe: exe, args: args, serve: serve})
	}
	pip := func(packages ...string) {
		add("pip install "+strings.Join(packages, " "), py, false, append([]string{"-m", "pip", "install", "--no-compile", "--upgrade"}, packages...)...)
	}
	npmInstall := func(packages ...string) {
		add("npm install "+strings.Join(packages, " "), node, false, append([]string{npm, "--prefix", p.Folder, "install", "--ignore-scripts", "--no-audit", "--no-fund"}, packages...)...)
	}
	if x.Slot == "terminal" {
		switch x.Kind {
		case "python":
			if _, exists := p.Files[x.Entry]; !exists || !validPath(x.Entry, true) || !strings.HasSuffix(strings.ToLower(x.Entry), ".py") || strings.HasPrefix(x.Entry, "-") {
				return nil, errors.New("Chọn tệp Python (.py) hợp lệ.")
			}
			plan = append(plan, step{title: "python " + x.Entry, exe: py, args: []string{"-u", x.Entry}, serve: false, stdin: x.Text, closeStdin: true})
		case "shell":
			if strings.TrimSpace(x.Command) == "" || len(x.Command) > 8192 || strings.ContainsRune(x.Command, 0) {
				return nil, errors.New("Lệnh rỗng hoặc quá dài.")
			}
			shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
			prefix := "$ErrorActionPreference='Stop'; [Console]::OutputEncoding=[Text.UTF8Encoding]::new($false); $OutputEncoding=[Console]::OutputEncoding; "
			add("PowerShell", shell, false, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", prefix+x.Command+"\nif ($null -ne $LASTEXITCODE) {exit $LASTEXITCODE}")
		case "pip", "npm":
			names := strings.Fields(x.Command)
			if len(names) > 12 {
				return nil, errors.New("Tối đa 12 gói mỗi lần.")
			}
			for _, name := range names {
				if (x.Kind == "pip" && !safeWheel.MatchString(name)) || (x.Kind == "npm" && !safePackage.MatchString(name)) {
					return nil, errors.New("Tên gói không hợp lệ.")
				}
			}
			if x.Kind == "pip" {
				if len(names) == 0 {
					if _, ok := p.Files["requirements.txt"]; !ok {
						return nil, errors.New("Thiếu requirements.txt.")
					}
					names = []string{"-r", "requirements.txt"}
				}
				pip(names...)
			} else {
				npmInstall(names...)
			}
		default:
			return nil, errors.New("Loại lệnh không được hỗ trợ.")
		}
		return plan, nil
	}
	src, exists := p.Files[x.Entry]
	if !exists || !validPath(x.Entry, true) || strings.HasPrefix(x.Entry, "-") {
		return nil, errors.New("Thiếu tệp khởi động backend.")
	}
	switch x.Kind {
	case "flask":
		if !strings.HasSuffix(x.Entry, ".py") {
			return nil, errors.New("Chọn tệp Flask .py.")
		}
		req := p.Files["requirements.txt"]
		// Only install wheels. Avoid reinstalling the same dependencies on every restart.
		spec := []string{"Flask"}
		if strings.TrimSpace(req) != "" {
			spec = []string{"-r", "requirements.txt"}
			if !strings.Contains(strings.ToLower(req), "flask") {
				spec = append(spec, "Flask")
			}
		}
		marker := filepath.Join(deps, "requirements.sha")
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte("Flask\n"+req)))
		if old, _ := os.ReadFile(marker); string(old) != hash || size(filepath.Join(deps, "site", "flask", "__init__.py")) == 0 {
			pip(spec...)
			plan[len(plan)-1].marker = marker
			plan[len(plan)-1].hash = hash
		}
		add("python -m flask --app "+x.Entry+" run --port "+port, py, true, "-m", "flask", "--app", x.Entry, "run", "--no-reload", "--no-debugger", "--host", "127.0.0.1", "--port", port)
	case "node":
		raw := p.Files["package.json"]
		var pkg struct{ Dependencies, DevDependencies, Scripts map[string]string }
		if raw != "" && json.Unmarshal([]byte(raw), &pkg) != nil {
			return nil, errors.New("package.json không phải JSON hợp lệ.")
		}
		if len(pkg.Dependencies)+len(pkg.DevDependencies) > 0 {
			marker := filepath.Join(deps, "package.sha")
			hash := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
			if old, _ := os.ReadFile(marker); string(old) != hash || size(filepath.Join(p.Folder, "node_modules", ".package-lock.json")) == 0 {
				npmInstall()
				plan[len(plan)-1].marker = marker
				plan[len(plan)-1].hash = hash
			}
		} else if expressUse.MatchString(src) && size(filepath.Join(p.Folder, "node_modules", "express", "package.json")) == 0 {
			npmInstall("--no-save", "--package-lock=false", "express@5")
		}
		if x.Entry == "package.json" {
			script := "start"
			if pkg.Scripts[script] == "" {
				script = "dev"
			}
			if pkg.Scripts[script] == "" {
				return nil, errors.New("Thiếu script start hoặc dev trong package.json.")
			}
			add("npm run "+script, node, true, npm, "--prefix", p.Folder, "run", script)
		} else {
			if !strings.HasSuffix(x.Entry, ".js") && !strings.HasSuffix(x.Entry, ".mjs") && !strings.HasSuffix(x.Entry, ".cjs") {
				return nil, errors.New("Chọn tệp máy chủ Node.js.")
			}
			add("node "+x.Entry, node, true, "--require", filepath.Join(tools, "loopback.cjs"), x.Entry)
		}
	default:
		return nil, errors.New("Chọn Flask hoặc Node.js.")
	}
	return plan, nil
}
