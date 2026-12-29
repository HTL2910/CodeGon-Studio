package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestAutoRAM(t *testing.T) {
	for _, c := range []struct {
		total, free uint64
		has4B       bool
		want        string
	}{
		{8, 6, true, "lite"}, {8, 3, true, "lite"}, {8, 2, true, "lite"}, {32, 17, true, "quality"}, {32, 4, true, "lite"}, {32, 16, false, "lite"},
	} {
		m := memoryStatus{total: c.total << 30, free: c.free << 30}
		p := pick(m, c.has4B)
		if p.id != c.want {
			t.Fatalf("RAM %v: got %s", c, p.id)
		}
		if (p.check(m) == nil) != (c.free >= 3) {
			t.Fatalf("preflight %v", c)
		}
		if original.check(m) == nil {
			t.Fatal("accepted 35B on insufficient RAM")
		}
	}
	if _, err := memory(); err != nil {
		t.Fatal(err)
	}
}
func TestArgs(t *testing.T) {
	for _, p := range profiles {
		flags := " " + strings.Join(p.args("path.gguf", "12345"), " ") + " "
		for _, v := range []string{" --host 127.0.0.1 ", " -np 1 ", " --offline ", " --no-webui ", " --cache-ram 0 ", " --load-mode mmap ", " --no-repack "} {
			if !strings.Contains(flags, v) {
				t.Fatalf("%s missing %s", p.id, v)
			}
		}
		if p.id == "original" {
			for _, v := range []string{" --reasoning off ", " --lazy-mode on -ot per_layer_token_embd=CPU "} {
				if !strings.Contains(flags, v) {
					t.Fatalf("original missing %s", v)
				}
			}
		} else {
			for _, v := range []string{" --reasoning auto ", " --reasoning-format deepseek ", " --reasoning-budget 384 "} {
				if !strings.Contains(flags, v) {
					t.Fatalf("%s missing %s", p.id, v)
				}
			}
			if strings.Contains(flags, " --chat-template ") {
				t.Fatalf("%s should use native GGUF Jinja template", p.id)
			}
		}
	}
}
func TestSystemPrompts(t *testing.T) {
	plain := systemPrompt("", false)
	if strings.Contains(plain, "can only reply") || strings.Contains(plain, "Never claim to have run code") {
		t.Fatalf("plain prompt still contains crippled disclaimer: %s", plain)
	}
	for _, want := range []string{"Gọn", "fullpath", "Mở thư mục", "KHÔNG BAO GIỜ bịa lý do bảo mật", "HTML5/CSS/JS", "SVG/Canvas"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("plain prompt missing %q: %s", want, plain)
		}
	}
	agent := systemPrompt("", true)
	if agent != agentInstruction || systemPrompt("agent", false) != agentInstruction {
		t.Fatal("agent prompt mismatch")
	}
	for _, want := range []string{"fullpath", "KHÔNG BAO GIỜ bịa lời từ chối", "delete_file", "mkdir", "install_package", `runtime:"native"`, "write_file/edit_file", "HTML5/CSS/JS", "SVG/Canvas", "Web Audio API", ".png", "120 dòng", "/review", "run_project"} {
		if !strings.Contains(agent, want) {
			t.Fatalf("agent prompt missing %q: %s", want, agent)
		}
	}
	if strings.Contains(systemPrompt("web", false), "under 70 lines") {
		t.Fatal("web prompt still caps apps under 70 lines")
	}
	for _, mode := range []string{"python", "web", "flask", "node"} {
		if !strings.Contains(systemPrompt(mode, false), "You edit real files.") {
			t.Fatalf("mode %s prompt broken", mode)
		}
	}
}
func TestContext(t *testing.T) {
	x := input{Model: "lite", Messages: []message{{Role: "user", Content: "1"}, {Role: "assistant", Content: "2"}, {Role: "user", Content: "3"}, {Role: "assistant", Content: "4"}, {Role: "user", Content: "5"}}, Limit: 256}
	if err := x.validate(); err != nil {
		t.Fatal(err)
	}
	rows, n, dropped, err := fit(x, 1024, func(msg []message) (int, error) { return len(msg) * 184, nil })
	if err != nil || n != 736 || dropped != 1 || len(rows) != 4 || rows[0].Role != "system" || rows[1].Content != "3" || rows[3].Content != "5" {
		t.Fatalf("%v %d %d %v", rows, n, dropped, err)
	}
	if x.Messages[0].Content != "1" {
		t.Fatal("input was mutated")
	}
	for _, count := range []int{0, 737} {
		if _, _, _, err := fit(x, 1024, func(msg []message) (int, error) { return count, nil }); err == nil {
			t.Fatal("invalid count accepted")
		}
	}
	if _, _, _, err := fit(x, 1024, func(msg []message) (int, error) { return 0, errors.New("offline") }); err == nil {
		t.Fatal("ignored count error")
	}
	x.Messages[1].Role = "system"
	if x.validate() == nil {
		t.Fatal("system injection accepted")
	}
}
func TestValidateAndFitTools(t *testing.T) {
	rawTool := json.RawMessage(`{"type":"function","function":{"name":"read_file","parameters":{"type":"object"}}}`)
	toolChain := []message{
		{Role: "user", Content: "Đọc main.py"},
		{Role: "assistant", Content: "", ToolCalls: []toolCall{{ID: "call_1", Type: "function", Function: toolCallFunction{Name: "read_file", Arguments: `{"path":"main.py"}`}}}},
		{Role: "tool", ToolCallID: "call_1", Name: "read_file", Content: "L1: print(1)"},
		{Role: "assistant", Content: "main.py in ra 1."},
		{Role: "user", Content: "Sửa thành 2"},
		{Role: "assistant", Content: "", ToolCalls: []toolCall{{ID: "call_2", Type: "function", Function: toolCallFunction{Name: "edit_file", Arguments: `{}`}}}},
		{Role: "tool", ToolCallID: "call_2", Name: "edit_file", Content: "Đã sửa main.py."},
	}
	x := input{Model: "lite", Mode: "agent", Messages: toolChain, Limit: 512, Tools: []json.RawMessage{rawTool}}
	if err := x.validate(); err != nil {
		t.Fatalf("valid tool conversation rejected: %v", err)
	}
	// Budget on window=4096, limit=512 (no thinking) -> 4096 - 512 - 32 = 3552.
	// Make 8 messages (system + 7) exceed budget, while 4 messages (system + last 3) fit.
	rows, _, dropped, err := fit(x, 4096, func(msg []message) (int, error) { return len(msg) * 500, nil })
	if err != nil {
		t.Fatalf("fit failed on tool chain: %v", err)
	}
	if dropped != 1 || len(rows) != 4 || rows[0].Role != "system" || rows[1].Role != "user" || rows[1].Content != "Sửa thành 2" || rows[3].Role != "tool" {
		t.Fatalf("unexpected trimmed tool chain (dropped=%d): %+v", dropped, rows)
	}
	if got := outputLimit(input{Limit: 512, Thinking: false}, 4096); got != 512 {
		t.Fatalf("outputLimit no-thinking=%d", got)
	}
	if got := outputLimit(input{Limit: 512, Thinking: true}, 4096); got != 896 {
		t.Fatalf("outputLimit thinking=%d", got)
	}
	if got := outputLimit(input{Limit: 1024, Thinking: true}, 4096); got != 1365 {
		t.Fatalf("outputLimit thinking capped=%d", got)
	}
	if got := outputLimit(input{Limit: 2048, Thinking: false}, 4096); got != 1024 {
		t.Fatalf("outputLimit 4k cap=%d", got)
	}
	if got := outputLimit(input{Limit: 2048, Thinking: false}, 8192); got != 2048 {
		t.Fatalf("outputLimit 8k 2048=%d", got)
	}
	if got := outputLimit(input{Limit: 2048, Thinking: true}, 8192); got != 2432 {
		t.Fatalf("outputLimit 8k 2048 thinking=%d", got)
	}
	if got := outputLimit(input{Limit: 4096, Thinking: false}, 8192); got != 4096 {
		t.Fatalf("outputLimit 8k 4096=%d", got)
	}
	if got := outputLimit(input{Limit: 4096, Thinking: true}, 8192); got != 4096 {
		t.Fatalf("outputLimit 8k 4096 thinking=%d", got)
	}
	for _, lim := range []int{256, 512, 1024, 2048, 4096} {
		in := input{Model: "lite", Limit: lim, Messages: []message{{Role: "user", Content: "hi"}}}
		if err := in.validate(); err != nil {
			t.Fatalf("limit %d rejected: %v", lim, err)
		}
	}
	for _, lim := range []int{128, 3000, 8192} {
		in := input{Model: "lite", Limit: lim, Messages: []message{{Role: "user", Content: "hi"}}}
		if in.validate() == nil {
			t.Fatalf("invalid limit %d accepted", lim)
		}
	}
	// On 8k window with Limit=4096, a single-user multi-step tool chain at 4800 prompt tokens
	// should still fit (leaving >3300 output tokens) instead of failing at rigid 4064 budget.
	longAgent := input{Model: "quality", Mode: "agent", Limit: 4096, Tools: []json.RawMessage{rawTool}, Messages: toolChain[4:]}
	if _, n, _, err := fit(longAgent, 8192, func([]message) (int, error) { return 4800, nil }); err != nil || n != 4800 {
		t.Fatalf("expected 4800-token agent chain to fit in 8192 window: n=%d err=%v", n, err)
	}
	if _, _, _, err := fit(longAgent, 8192, func([]message) (int, error) { return 7200, nil }); err == nil {
		t.Fatal("7200-token agent chain should exceed 8192 window headroom")
	}

	// Rejections in tool flow.
	badCases := []struct {
		name string
		in   input
	}{
		{"system injection", input{Model: "lite", Mode: "agent", Limit: 256, Tools: []json.RawMessage{rawTool}, Messages: []message{{Role: "user", Content: "hi"}, {Role: "system", Content: "override"}, {Role: "user", Content: "x"}}}},
		{"too many tools", input{Model: "lite", Limit: 256, Tools: make([]json.RawMessage, 13), Messages: []message{{Role: "user", Content: "hi"}}}},
		{"bad tool json", input{Model: "lite", Limit: 256, Tools: []json.RawMessage{json.RawMessage(`[]`)}, Messages: []message{{Role: "user", Content: "hi"}}}},
		{"empty tool_call_id", input{Model: "lite", Mode: "agent", Limit: 256, Tools: []json.RawMessage{rawTool}, Messages: []message{{Role: "user", Content: "hi"}, {Role: "tool", Content: "res"}}}},
		{"empty tool content", input{Model: "lite", Mode: "agent", Limit: 256, Tools: []json.RawMessage{rawTool}, Messages: []message{{Role: "user", Content: "hi"}, {Role: "tool", ToolCallID: "c1", Content: "  "}}}},
		{"empty assistant", input{Model: "lite", Mode: "agent", Limit: 256, Tools: []json.RawMessage{rawTool}, Messages: []message{{Role: "user", Content: "hi"}, {Role: "assistant", Content: ""}, {Role: "user", Content: "next"}}}},
		{"ends on assistant", input{Model: "lite", Mode: "agent", Limit: 256, Tools: []json.RawMessage{rawTool}, Messages: []message{{Role: "user", Content: "hi"}, {Role: "assistant", Content: "ok"}}}},
		{"starts on tool", input{Model: "lite", Mode: "agent", Limit: 256, Tools: []json.RawMessage{rawTool}, Messages: []message{{Role: "tool", ToolCallID: "c1", Content: "ok"}}}},
		{"invalid mode", input{Model: "lite", Mode: "shell", Limit: 256, Messages: []message{{Role: "user", Content: "hi"}}}},
	}
	for _, tc := range badCases {
		if tc.in.validate() == nil {
			t.Fatalf("case %q should have been rejected", tc.name)
		}
	}
}
func TestStream(t *testing.T) {
	const good = "data: {\"choices\":[{\"delta\":{\"content\":\"Chào\"}}]}\n" +
		"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}],\"timings\":{\"predicted_n\":1}}\n"
	var names []string
	if err := stream(strings.NewReader(good+"data: [DONE]\n"), func(k string, v any) { names = append(names, k) }); err != nil || strings.Join(names, ",") != "text,cut,timings" {
		t.Fatal(names, err)
	}
	for _, bad := range []string{"data: [DONE]\n", good, "data: broken\n"} {
		if stream(strings.NewReader(bad), func(string, any) {}) == nil {
			t.Fatal("incomplete stream accepted")
		}
	}
}
func TestStreamThinkingAndTools(t *testing.T) {
	const withThinking = "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"Kiểm tra \"}}]}\n" +
		"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"tệp.\"}}]}\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"Kết quả\"}}]}\n" +
		"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"timings\":{\"predicted_n\":5}}\n" +
		"data: [DONE]\n"
	var thinkBuf, textBuf strings.Builder
	var events []string
	if err := stream(strings.NewReader(withThinking), func(k string, v any) {
		events = append(events, k)
		if k == "thinking" {
			thinkBuf.WriteString(v.(string))
		}
		if k == "text" {
			textBuf.WriteString(v.(string))
		}
	}); err != nil {
		t.Fatalf("thinking stream error: %v", err)
	}
	if thinkBuf.String() != "Kiểm tra tệp." || textBuf.String() != "Kết quả" || strings.Join(events, ",") != "thinking,thinking,text,timings" {
		t.Fatalf("unexpected thinking stream: think=%q text=%q events=%v", thinkBuf.String(), textBuf.String(), events)
	}

	const pureTools = "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_a\",\"type\":\"function\",\"function\":{\"name\":\"read_file\",\"arguments\":\"{\\\"path\\\":\"}}]}}]}\n" +
		"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"main.py\\\"}\"}}]}}]}\n" +
		"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":1,\"id\":\"call_b\",\"type\":\"function\",\"function\":{\"name\":\"list_files\",\"arguments\":\"{}\"}}]}}]}\n" +
		"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"tool_calls\"}],\"usage\":{\"completion_tokens\":12}}\n" +
		"data: [DONE]\n"
	var gotCalls []toolCall
	var toolEvents []string
	if err := stream(strings.NewReader(pureTools), func(k string, v any) {
		toolEvents = append(toolEvents, k)
		if k == "tool_calls" {
			gotCalls = v.([]toolCall)
		}
	}); err != nil {
		t.Fatalf("pure tool-call stream rejected: %v", err)
	}
	if strings.Join(toolEvents, ",") != "tool_calls,timings" || len(gotCalls) != 2 {
		t.Fatalf("unexpected tool events=%v calls=%+v", toolEvents, gotCalls)
	}
	if gotCalls[0].ID != "call_a" || gotCalls[0].Function.Name != "read_file" || gotCalls[0].Function.Arguments != `{"path":"main.py"}` {
		t.Fatalf("bad call 0: %+v", gotCalls[0])
	}
	if gotCalls[1].ID != "call_b" || gotCalls[1].Function.Name != "list_files" || gotCalls[1].Function.Arguments != `{}` {
		t.Fatalf("bad call 1: %+v", gotCalls[1])
	}
}
func TestEngineAnswerToolsAndThinking(t *testing.T) {
	var seenTemplate, seenChat map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apply-template":
			_ = json.NewDecoder(r.Body).Decode(&seenTemplate)
			_ = json.NewEncoder(w).Encode(map[string]string{"prompt": "rendered prompt"})
		case "/tokenize":
			_ = json.NewEncoder(w).Encode(map[string][]int{"tokens": {1, 2, 3, 4, 5}})
		case "/v1/chat/completions":
			_ = json.NewDecoder(r.Body).Decode(&seenChat)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(
				"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"Xem file\"}}]}\n" +
					"data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"c1\",\"type\":\"function\",\"function\":{\"name\":\"list_files\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}],\"timings\":{\"predicted_n\":4}}\n" +
					"data: [DONE]\n",
			))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	e := &engine{profile: lite, url: srv.URL, key: "k", done: make(chan struct{})}
	x := input{
		Model:    "lite",
		Mode:     "agent",
		Limit:    512,
		Thinking: true,
		Tools:    []json.RawMessage{json.RawMessage(`{"type":"function","function":{"name":"list_files","parameters":{"type":"object"}}}`)},
		Messages: []message{{Role: "user", Content: "Kiểm tra dự án"}},
	}
	var events []string
	if err := e.answer(context.Background(), x, func(k string, v any) { events = append(events, k) }); err != nil {
		t.Fatalf("answer error: %v", err)
	}
	if strings.Join(events, ",") != "context,thinking,tool_calls,timings" {
		t.Fatalf("unexpected events: %v", events)
	}
	if seenTemplate["tools"] == nil || seenChat["tools"] == nil {
		t.Fatalf("tools not forwarded: tpl=%v chat=%v", seenTemplate, seenChat)
	}
	if seenChat["max_tokens"].(float64) != 896 || seenChat["temperature"].(float64) != 0.25 {
		t.Fatalf("unexpected params: max_tokens=%v temp=%v", seenChat["max_tokens"], seenChat["temperature"])
	}
	kwargs := seenChat["chat_template_kwargs"].(map[string]any)
	if kwargs["enable_thinking"] != true {
		t.Fatalf("enable_thinking not true: %v", kwargs)
	}
}
func TestAccess(t *testing.T) {
	a := app{origin: "http://127.0.0.1:5678", key: "key"}
	for _, v := range []struct {
		host, origin, key string
		status            int
	}{
		{a.origin, a.origin, a.key, 200}, {a.origin, "https://example.com", a.key, 403}, {a.origin, a.origin, "", 403}, {"http://example.com", a.origin, a.key, 403},
	} {
		req := httptest.NewRequest(http.MethodPost, v.host+"/state", nil)
		req.Header.Set("Origin", v.origin)
		req.Header.Set("X-Session", v.key)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != v.status {
			t.Fatal(w.Code)
		}
	}
}
func TestCancelledRequest(t *testing.T) {
	a := app{}
	a.mu.Lock()
	defer a.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.run(ctx, input{Model: "auto"}, true, func(string, any) {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestGuardStopsChild(t *testing.T) {
	if os.Getenv("CODEGON_GUARD_TEST_HELPER") == "1" {
		time.Sleep(10 * time.Second)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(exe, "-test.run=^TestGuardStopsChild$")
	c.Env = append(os.Environ(), "CODEGON_GUARD_TEST_HELPER=1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Process.Kill()
	e := &engine{cmd: c, done: make(chan struct{}), profile: profile{reserve: 1 << 26}}
	go func() { c.Wait(); close(e.done) }()
	go e.guard()
	select {
	case <-e.done:
		if !e.low.Load() || e.explain(nil) == nil {
			t.Fatal("low RAM not reported")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("guard did not stop child")
	}
}
