package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

// One coding action can span multiple HTTP requests. Only explicitly tagged
// requests share this deadline. The user's independent PowerShell does not.
type taskClock struct {
	mu      sync.Mutex
	id      string
	ctx     context.Context
	cancel  context.CancelFunc
	actions map[*taskProcess]bool
}

func (b *taskClock) begin(id string, duration time.Duration) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if id == "" || len(id) > 80 {
		return errors.New("Thiếu mã tác vụ.")
	}
	if b.id != "" && b.ctx.Err() == nil {
		return errors.New("Có tác vụ khác đang chạy.")
	}
	if b.cancel != nil {
		b.cancel()
		for job := range b.actions {
			job.cancel()
		}
	}
	b.id = id
	b.ctx, b.cancel = context.WithTimeout(context.Background(), duration)
	b.actions = make(map[*taskProcess]bool)
	ctx := b.ctx
	context.AfterFunc(ctx, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.ctx == ctx {
			for p := range b.actions {
				p.cancel()
			}
			b.actions = nil
		}
	})
	return nil
}

func (b *taskClock) track(id string, p *taskProcess) error {
	if id == "" {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.id != id || b.ctx.Err() != nil {
		return errors.New("Tác vụ đã hết hạn.")
	}
	b.actions[p] = true
	return nil
}

func (b *taskClock) request(id string, parent context.Context) (context.Context, func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if id == "" || b.id != id || b.ctx.Err() != nil {
		return nil, nil, errors.New("Tác vụ đã dừng hoặc hết 10 phút.")
	}
	ctx, cancel := context.WithCancel(b.ctx)
	detach := context.AfterFunc(parent, cancel)
	return ctx, func() { detach(); cancel() }, nil
}

func (b *taskClock) end(id string, success bool) {
	b.mu.Lock()
	if id == "" || b.id != id {
		b.mu.Unlock()
		return
	}
	success = success && b.ctx.Err() == nil
	jobs := b.actions
	b.actions = nil
	b.id = ""
	b.cancel()
	b.mu.Unlock()
	// Only detach a ready server after all checks succeed.
	for job := range jobs {
		if !success || job.state().URL == "" {
			job.stop()
		}
	}
}
