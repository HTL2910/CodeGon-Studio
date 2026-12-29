package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestShellDirectory(t *testing.T) {
	root, err := os.MkdirTemp(baseForTest(t), "Test with spaces ")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(root)
	child := filepath.Join(root, "src")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(child)
	got, ok := changeDir(root, root, "cd src")
	if !ok || got == "" {
		t.Fatalf("cd src failed in %q", root)
	}
	if got, ok = changeDir(got, root, "cd .."); !ok || got == "" {
		t.Fatal("cd .. to root failed")
	}
	if got, _ = changeDir(root, root, "cd .."); got != "" {
		t.Fatal("escaped workspace")
	}
}
func TestNativePythonCommandAndEnv(t *testing.T) {
	p := project{
		Name:   "demo",
		Folder: t.TempDir(),
		Files: map[string]string{
			"main.py":    "print(input())\n",
			"index.html": "<h1>hi</h1>",
		},
	}
	tools := filepath.Join(p.Folder, "tools")
	deps := filepath.Join(p.Folder, "deps")

	plan, err := commands(nativeRequest{Slot: "terminal", Kind: "python", Entry: "main.py", Text: "42"}, p, tools, deps, "5000")
	if err != nil {
		t.Fatalf("valid python command failed: %v", err)
	}
	if len(plan) != 1 || plan[0].title != "python main.py" || plan[0].serve || !plan[0].closeStdin || plan[0].stdin != "42" || !slices.Equal(plan[0].args, []string{"-u", "main.py"}) {
		t.Fatalf("unexpected python step: %+v", plan)
	}
	for _, bad := range []string{"", "missing.py", "index.html", "../escape.py", "-c.py"} {
		if _, err := commands(nativeRequest{Slot: "terminal", Kind: "python", Entry: bad}, p, tools, deps, "5000"); err == nil {
			t.Fatalf("bad python entry accepted: %q", bad)
		}
	}

	offline := nativeEnv(tools, deps, "5000", false)
	for _, want := range []string{"PIP_NO_INDEX=1", "PIP_ONLY_BINARY=:all:", "NPM_CONFIG_OFFLINE=true"} {
		if !slices.Contains(offline, want) {
			t.Fatalf("offline env missing %s", want)
		}
	}
	online := nativeEnv(tools, deps, "5000", true)
	for _, forbid := range []string{"PIP_NO_INDEX=1", "PIP_ONLY_BINARY=:all:", "NPM_CONFIG_OFFLINE=true"} {
		if slices.Contains(online, forbid) {
			t.Fatalf("online env should omit %s", forbid)
		}
	}

	realTools, err := filepath.Abs(filepath.Join("..", "native"))
	if err != nil {
		t.Fatal(err)
	}
	pyExe := filepath.Join(realTools, "python", "python.exe")
	if _, err := os.Stat(pyExe); err != nil {
		return
	}
	if err := os.WriteFile(filepath.Join(p.Folder, "main.py"), []byte("print('GOT:' + input())\n"), 0600); err != nil {
		t.Fatal(err)
	}
	realPlan, err := commands(nativeRequest{Slot: "terminal", Kind: "python", Entry: "main.py", Text: "vibe-coder"}, p, realTools, deps, "5000")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tp := &taskProcess{status: processStatus{ID: "t1", Code: -1}, cancel: cancel, done: make(chan struct{})}
	tp.run(ctx, realPlan, p.Folder, nativeEnv(realTools, deps, "5000", false), "5000")
	st := tp.state()
	if !st.Finished || st.Code != 0 || !strings.Contains(st.Log, "GOT:vibe-coder") {
		t.Fatalf("native python stdin execution failed: %+v", st)
	}
}
func baseForTest(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
