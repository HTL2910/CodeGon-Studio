package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathsAndWorkspace(t *testing.T) {
	for _, bad := range []string{"../test.py", "C:/other.py", "/secret.js", "src/../../test.py", "a\\b.py", ".git/config", ".git/hooks/post-commit.py", "file.py:hidden", ".env", "con.py", "nul.js", "AUX.txt", "foo/.file.py", "a../file.json", "evil.cmd", "program.exe", "a//b.py"} {
		if validPath(bad, true) {
			t.Fatalf("accepted %q", bad)
		}
	}
	for _, name := range []string{"Website Đầu năm/index.html", "src/engine.py", "js/app.mjs", "data/test 2.csv", "src/app.ts", "web/App.tsx", "ui/card.jsx", "cmd/main.go", "config.yml", "docker.yaml", "schema.sql", "pyproject.toml", "feed.xml"} {
		if !validPath(name, true) {
			t.Fatal(name)
		}
	}
}
func TestExistingFolder(t *testing.T) {
	old := base
	base = t.TempDir()
	defer func() { base = old }()
	dir := t.TempDir()
	file := filepath.Join(dir, "main.py")
	if err := os.WriteFile(file, []byte("print(1)"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("hidden"), 0600); err != nil {
		t.Fatal(err)
	}
	s := studio{}
	p, err := s.attach(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.external.Close()
	if _, err := s.request(projectOp{Action: "list", Name: p.Name, Rev: p.Rev}); err != nil {
		t.Fatalf("listing managed projects after attaching a folder: %v", err)
	}
	if len(p.Files) != 1 || p.Files["main.py"] != "print(1)" {
		t.Fatal(p)
	}
	if _, err := s.request(projectOp{Action: "write", Name: p.Name, Rev: p.Rev, Files: map[string]string{"main.py": "bad", "../no.py": "bad"}}); err == nil {
		t.Fatal("partial update accepted")
	}
	if b, _ := os.ReadFile(file); string(b) != "print(1)" {
		t.Fatal("partial write")
	}
	edit := projectOp{Action: "write", Name: p.Name, Batch: "one", Rev: p.Rev, Files: map[string]string{"main.py": "print(2)", "lib/helper.py": "x=1"}}
	result, err := s.request(edit)
	if err != nil {
		t.Fatal(err)
	}
	after := result.(project)
	if !after.Undo || after.Files["lib/helper.py"] != "x=1" {
		t.Fatal(after)
	}
	if _, err = s.request(edit); err == nil {
		t.Fatal("old revision accepted")
	}
	edit.Rev = after.Rev
	edit.Files = map[string]string{"main.py": "print(3)"}
	result, err = s.request(edit)
	if err != nil {
		t.Fatal(err)
	}
	result, err = s.request(projectOp{Action: "undo", Name: p.Name, Rev: result.(project).Rev})
	if err != nil || result.(project).Rev != p.Rev {
		t.Fatalf("undo: %v %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatal("initialized git in external directory")
	}
	if err := os.WriteFile(file, []byte("external edit"), 0600); err != nil {
		t.Fatal(err)
	}
	edit.Rev = p.Rev
	if _, err = s.request(edit); err == nil {
		t.Fatal("clobbered external edit")
	}
}
func TestRepoAndPreview(t *testing.T) {
	old := base
	base = t.TempDir()
	defer func() { base = old }()
	a := app{origin: "http://127.0.0.1:9000", key: secret()}
	proj := func(op projectOp) project {
		t.Helper()
		v, err := a.studio.request(op)
		if err != nil {
			t.Fatal(err)
		}
		return v.(project)
	}
	p := proj(projectOp{Action: "create", Name: "first"})
	if _, err := a.studio.request(projectOp{Action: "create", Name: "first"}); err == nil {
		t.Fatal("overwrote project")
	}
	p = proj(projectOp{Action: "write", Name: p.Name, Rev: p.Rev, Files: map[string]string{"index.html": "<!doctype html><h1>Gọn</h1>", "css/site.css": "h1{color:red}"}})
	if b, _ := os.ReadFile(filepath.Join(p.Folder, ".git", "HEAD")); string(b) != "ref: refs/heads/main\n" {
		t.Fatal("git missing")
	}
	op := projectOp{Action: "preview", Name: p.Name, Path: "index.html", Rev: p.Rev}
	v, err := a.studio.request(op)
	if err != nil {
		t.Fatal(err)
	}
	get := func(route string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", a.origin+route, nil)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	res := get(v.(string))
	if res.Code != 200 || !strings.Contains(res.Header().Get("Content-Security-Policy"), "sandbox allow-scripts") || strings.Contains(res.Body.String(), a.key) {
		t.Fatal(res.Code)
	}
	if get("/view/bad/index.html").Code != 404 {
		t.Fatal("accessible preview")
	}
	if _, err := a.studio.request(op); err != nil || get(v.(string)).Code != 404 {
		t.Fatal("stale view")
	}
	if _, err := a.studio.request(projectOp{Action: "read", Name: filepath.Dir(p.Folder)}); err == nil {
		t.Fatal("host path accepted")
	}
}

func TestWorkspaceInspectionAndPatch(t *testing.T) {
	old := base
	base = t.TempDir()
	defer func() { base = old }()
	var s studio
	v, err := s.request(projectOp{Action: "create", Name: "inspect"})
	if err != nil {
		t.Fatal(err)
	}
	p := v.(project)

	var longBuf strings.Builder
	for i := 1; i <= 150; i++ {
		fmt.Fprintf(&longBuf, "line %d: value = %d\n", i, i*2)
	}
	files := map[string]string{
		"main.py":       "def total(xs):\n    return sum(xs)\n\nprint(total([1, 2, 3]))\n",
		"src/utils.ts":  "export const TOTAL = 10;\nexport const greet = (x: string) => x;\n",
		"src2/other.py": "TOTAL = 99\n",
		"long.txt":      longBuf.String(),
		"crlf.py":       "a = 1\r\nb = 2\r\nc = a + b\r\n",
	}
	v, err = s.request(projectOp{Action: "write", Name: p.Name, Rev: p.Rev, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	p = v.(project)

	// 1. list_files
	lv, err := s.request(projectOp{Action: "list_files", Name: p.Name})
	if err != nil {
		t.Fatal(err)
	}
	lm := lv.(map[string]any)
	entries := lm["files"].([]fileEntry)
	if len(entries) != 5 || entries[0].Path != "crlf.py" || entries[1].Path != "long.txt" || entries[1].Lines != 150 || entries[2].Path != "main.py" || entries[2].Lines != 4 {
		t.Fatalf("unexpected list_files: %+v", entries)
	}

	// 2. read_file clamping, truncation & fullPath/folder
	rv, err := s.request(projectOp{Action: "read_file", Name: p.Name, Path: "long.txt", StartLine: 0, EndLine: 200})
	if err != nil {
		t.Fatal(err)
	}
	rm := rv.(map[string]any)
	wantLongFull := filepath.Join(p.Folder, "long.txt")
	if rm["folder"] != p.Folder || rm["fullPath"] != wantLongFull || rm["startLine"] != 1 || rm["endLine"] != 120 || rm["totalLines"] != 150 || rm["truncated"] != true {
		t.Fatalf("unexpected read_file clamp: %+v", rm)
	}
	if !strings.HasPrefix(rm["content"].(string), "line 1: value = 2\n") || !strings.HasSuffix(rm["content"].(string), "line 120: value = 240") {
		t.Fatalf("unexpected read_file content slice")
	}
	rv, err = s.request(projectOp{Action: "read_file", Name: p.Name, Path: "src/utils.ts", StartLine: 1, EndLine: 10})
	if err != nil {
		t.Fatal(err)
	}
	rm = rv.(map[string]any)
	if rm["fullPath"] != filepath.Join(p.Folder, "src", "utils.ts") {
		t.Fatalf("unexpected nested fullPath: %v", rm["fullPath"])
	}
	rv, err = s.request(projectOp{Action: "read_file", Name: p.Name, Path: "long.txt", StartLine: 121, EndLine: 200})
	if err != nil {
		t.Fatal(err)
	}
	rm = rv.(map[string]any)
	if rm["startLine"] != 121 || rm["endLine"] != 150 || rm["truncated"] != false {
		t.Fatalf("unexpected tail read_file: %+v", rm)
	}
	if _, err := s.request(projectOp{Action: "read_file", Name: p.Name, Path: "missing.py"}); err == nil {
		t.Fatal("missing file should error")
	}

	// 3. search (case-insensitive, prefix filter, folder, 40-match cap)
	sv, err := s.request(projectOp{Action: "search", Name: p.Name, Query: "total"})
	if err != nil {
		t.Fatal(err)
	}
	sm := sv.(map[string]any)
	matches := sm["matches"].([]searchMatch)
	if sm["folder"] != p.Folder || sm["totalMatches"] != 4 || sm["truncated"] != false || len(matches) != 4 {
		t.Fatalf("unexpected search results: %+v", sm)
	}
	sv, err = s.request(projectOp{Action: "search", Name: p.Name, Query: "total", Path: "src"})
	if err != nil {
		t.Fatal(err)
	}
	sm = sv.(map[string]any)
	matches = sm["matches"].([]searchMatch)
	if len(matches) != 1 || matches[0].Path != "src/utils.ts" {
		t.Fatalf("prefix filter leaked or missed: %+v", matches)
	}
	sv, err = s.request(projectOp{Action: "search", Name: p.Name, Query: "value =", Path: "long.txt"})
	if err != nil {
		t.Fatal(err)
	}
	sm = sv.(map[string]any)
	if sm["totalMatches"] != 150 || sm["truncated"] != true || len(sm["matches"].([]searchMatch)) != 40 {
		t.Fatalf("search cap broken: total=%v trunc=%v len=%d", sm["totalMatches"], sm["truncated"], len(sm["matches"].([]searchMatch)))
	}
	if _, err := s.request(projectOp{Action: "search", Name: p.Name, Query: "   "}); err == nil {
		t.Fatal("empty search query accepted")
	}

	// 4. patch (exact, 0-match, ambiguous >1-match, stale rev, CRLF, batch + undo)
	beforePatch := p
	if _, err := s.request(projectOp{Action: "patch", Name: p.Name, Rev: p.Rev, Path: "main.py", OldText: "not present", NewText: "x"}); err == nil || !strings.Contains(err.Error(), "Không tìm thấy đoạn mã cần thay trong main.py") {
		t.Fatalf("expected 0-match error, got: %v", err)
	}
	if _, err := s.request(projectOp{Action: "patch", Name: p.Name, Rev: p.Rev, Path: "main.py", OldText: "total", NewText: "calc"}); err == nil || !strings.Contains(err.Error(), "xuất hiện nhiều lần trong main.py") {
		t.Fatalf("expected ambiguous error, got: %v", err)
	}
	if _, err := s.request(projectOp{Action: "patch", Name: p.Name, Rev: "stale-rev", Path: "main.py", OldText: "return sum(xs)", NewText: "return sum(xs) + 1"}); err == nil {
		t.Fatal("stale rev accepted")
	}
	pv, err := s.request(projectOp{Action: "patch", Name: p.Name, Rev: p.Rev, Batch: "agent-1", Path: "main.py", OldText: "return sum(xs)", NewText: "return sum(xs) + 1"})
	if err != nil {
		t.Fatal(err)
	}
	p1 := pv.(project)
	if !p1.Undo || !strings.Contains(p1.Files["main.py"], "return sum(xs) + 1") {
		t.Fatalf("patch 1 failed: %+v", p1)
	}
	// Second patch in same batch on CRLF file using LF OldText/NewText.
	pv, err = s.request(projectOp{Action: "patch", Name: p.Name, Rev: p1.Rev, Batch: "agent-1", Path: "crlf.py", OldText: "b = 2\nc = a + b", NewText: "b = 20\nc = a + b"})
	if err != nil {
		t.Fatal(err)
	}
	p2 := pv.(project)
	if !p2.Undo || p2.Files["crlf.py"] != "a = 1\r\nb = 20\r\nc = a + b\r\n" {
		t.Fatalf("CRLF patch failed: %q", p2.Files["crlf.py"])
	}
	// Single undo rolls back BOTH patches in Batch "agent-1".
	uv, err := s.request(projectOp{Action: "undo", Name: p.Name, Rev: p2.Rev})
	if err != nil {
		t.Fatal(err)
	}
	undone := uv.(project)
	if undone.Rev != beforePatch.Rev || undone.Files["main.py"] != beforePatch.Files["main.py"] || undone.Files["crlf.py"] != beforePatch.Files["crlf.py"] {
		t.Fatalf("batch undo mismatch: got rev=%s want rev=%s", undone.Rev, beforePatch.Rev)
	}

	// 5. delete_file (validation, stale rev, os.Root safety, batch + undo restore)
	for _, bad := range []projectOp{
		{Action: "delete_file", Name: p.Name, Rev: "stale", Path: "src2/other.py"},
		{Action: "delete_file", Name: p.Name, Rev: undone.Rev, Path: "../escape.py"},
		{Action: "delete_file", Name: p.Name, Rev: undone.Rev, Path: ".git/HEAD"},
		{Action: "delete_file", Name: p.Name, Rev: undone.Rev, Path: "missing.py"},
		{Action: "delete_file", Name: p.Name, Rev: undone.Rev, Path: "src2/other.py", Files: map[string]string{"a.py": "1"}},
	} {
		if _, err := s.request(bad); err == nil {
			t.Fatalf("bad delete_file accepted: %+v", bad)
		}
	}
	dv, err := s.request(projectOp{Action: "delete_file", Name: p.Name, Rev: undone.Rev, Batch: "del-1", Path: "src2/other.py"})
	if err != nil {
		t.Fatal(err)
	}
	afterDel := dv.(project)
	if !afterDel.Undo {
		t.Fatal("delete_file did not set Undo")
	}
	if _, exists := afterDel.Files["src2/other.py"]; exists {
		t.Fatal("deleted file still in snapshot")
	}
	if _, err := os.Stat(filepath.Join(p.Folder, "src2", "other.py")); !os.IsNotExist(err) {
		t.Fatalf("deleted file still on disk: %v", err)
	}
	uv2, err := s.request(projectOp{Action: "undo", Name: p.Name, Rev: afterDel.Rev})
	if err != nil {
		t.Fatal(err)
	}
	restored := uv2.(project)
	if restored.Rev != undone.Rev || restored.Files["src2/other.py"] != "TOTAL = 99\n" {
		t.Fatalf("undo did not restore deleted file: rev=%s want=%s content=%q", restored.Rev, undone.Rev, restored.Files["src2/other.py"])
	}
}
