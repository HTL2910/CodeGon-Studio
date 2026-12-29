package main

import (
	"context"
	"testing"
	"time"
)

func fakeJob() (*taskProcess, context.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &taskProcess{cancel: cancel, done: make(chan struct{})}
	go func() { <-ctx.Done(); close(p.done) }()
	return p, ctx
}
func TestTaskTimeoutAndIsolation(t *testing.T) {
	var b taskClock
	if err := b.begin("first", 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	tagged, ctx := fakeJob()
	defer tagged.stop()
	shell, manual := fakeJob()
	defer shell.stop()
	if b.track("first", tagged) != nil || b.track("", shell) != nil {
		t.Fatal("cannot track command")
	}
	http, detach, err := b.request("first", context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer detach()
	if b.begin("next", time.Minute) == nil {
		t.Fatal("overlapping tasks")
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("child outlived task")
	}
	if manual.Err() != nil || http.Err() == nil {
		t.Fatal("deadline should cancel only this task")
	}
	if _, _, err = b.request("first", context.Background()); err == nil {
		t.Fatal("late request accepted")
	}
	if err = b.begin("next", time.Minute); err != nil {
		t.Fatal(err)
	}
	b.end("first", false)
	if err = b.track("next", shell); err != nil {
		t.Fatal(err)
	}
	b.end("next", false)
	if manual.Err() == nil {
		t.Fatal("explicit stop failed")
	}
}
func TestSuccessfulPreviewRemains(t *testing.T) {
	var b taskClock
	if err := b.begin("work", time.Minute); err != nil {
		t.Fatal(err)
	}
	p, live := fakeJob()
	p.status.URL = "http://127.0.0.1:1234"
	defer p.stop()
	if err := b.track("work", p); err != nil {
		t.Fatal(err)
	}
	b.end("work", true)
	if live.Err() != nil {
		t.Fatal("successful preview cancelled")
	}
}
