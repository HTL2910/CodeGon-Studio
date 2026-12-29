package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"unsafe"
)

const mib = 1 << 20

type memoryStatus struct {
	length, load                                                uint32
	total, free, page, pageFree, virtual, virtualFree, extended uint64
}

var kernel = syscall.NewLazyDLL("kernel32.dll")
var getMemory = kernel.NewProc("GlobalMemoryStatusEx")

func memory() (memoryStatus, error) {
	var m memoryStatus
	m.length = uint32(unsafe.Sizeof(m))
	if ok, _, _ := getMemory.Call(uintptr(unsafe.Pointer(&m))); ok == 0 || m.total == 0 {
		return m, errors.New("Không đọc được RAM khả dụng trên Windows.")
	}
	return m, nil
}

// RAM budgets in MiB. The guard watches physical memory, not the page file.
type profile struct {
	id, label                            string
	parts                                []part
	window, batch, micro, start, reserve int
}

var lite = profile{"lite", "Qwen3.5 2B", []part{{"Qwen3.5-2B-Q5_K_M.gguf", 1435238656, "1885b3a9195f8cc09da9a7a7a75afdc1e8d5cbf9fc4a499c3961dddea37098ac"}}, 4096, 128, 64, 3072, 1024}
var quality = profile{"quality", "Qwen3.5 4B", []part{{"Qwen3.5-4B-Q4_K_M.gguf", 2740937888, "00fe7986ff5f6b463e62455821146049db6f9313603938a70800d1fb69ef11a4"}}, 8192, 256, 128, 5120, 1536}
var original = profile{"original", "Qwen4 35B Q3", qwen4Parts, 1024, 128, 64, 22528, 4096}
var profiles = map[string]profile{"lite": lite, "quality": quality, "original": original}

func (p profile) dir() string {
	if p.id == "original" {
		return filepath.Dir(base)
	}
	return filepath.Join(base, "models")
}
func (p profile) present() bool {
	for _, f := range p.parts {
		st, err := os.Stat(filepath.Join(p.dir(), f.name))
		if err != nil || !st.Mode().IsRegular() || st.Size() != f.size {
			return false
		}
	}
	return true
}

func pick(m memoryStatus, large bool) profile {
	if large && m.total >= 11*1024*mib && m.free >= uint64(quality.start)*mib {
		return quality
	}
	return lite
}
func (p profile) check(m memoryStatus) error {
	if m.free < uint64(p.start)*mib || (p.id == "original" && m.total < 30*1024*mib) {
		return fmt.Errorf("%s cần khoảng %.0f GiB RAM trống khi nạp. Hiện còn %.1f GiB. Hãy đóng bớt ứng dụng hoặc chọn bản nhẹ.", p.label, float64(p.start)/1024, float64(m.free)/(1024*mib))
	}
	return nil
}

func (p profile) args(path, port string) []string {
	num := strconv.Itoa
	cpus := runtime.NumCPU()
	t, tb := min(6, max(1, cpus-1)), min(10, max(1, cpus-1))
	if p.id == "quality" {
		t = min(10, max(1, cpus-1))
		tb = min(12, max(1, cpus-1))
	}
	args := []string{"-m", path, "--host", "127.0.0.1", "--port", port, "--alias", "local",
		"--offline", "--no-webui", "--no-slots", "--no-warmup", "--no-mmproj", "--no-context-shift",
		"--cache-ram", "0", "--no-cache-idle-slots", "--cache-prompt", "--ctx-checkpoints", "1", "-np", "1", "-ngl", "0",
		"--load-mode", "mmap",
		"-c", num(p.window), "-b", num(p.batch), "-ub", num(p.micro), "-t", num(t), "-tb", num(tb), "--threads-http", "3"}
	if p.id == "original" {
		return append(args, "--reasoning", "off", "--lazy-mode", "on", "-ot", "per_layer_token_embd=CPU", "--no-repack")
	}
	return append(args, "--reasoning", "auto", "--reasoning-format", "deepseek", "--reasoning-budget", "384", "--no-repack", "-fa", "on", "-ctk", "q8_0", "-ctv", "q8_0")
}

// Only reuse verification for the same, unchanged file within this process.
var checked sync.Map

func (p profile) verify(ctx context.Context, say report) error {
	for _, f := range p.parts {
		path := filepath.Join(p.dir(), f.name)
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if old, ok := checked.Load(path); ok {
			s := old.(os.FileInfo)
			if os.SameFile(s, info) && info.ModTime() == s.ModTime() && info.Size() == s.Size() {
				continue
			}
		}
		say("status", "Đang kiểm tra "+p.label+"…")
		if err := verifyPart(ctx, path, f); err != nil {
			return err
		}
		checked.Store(path, info)
	}
	return nil
}
