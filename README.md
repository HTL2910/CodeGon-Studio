# Gọn Studio

**Gọn Studio** is a fast, local, offline-first agentic coding & chat workspace for Windows — built with **Go 1.27.5** (zero external dependencies), **Vanilla HTML/CSS/JS** (zero build step, zero XSS), **llama.cpp** (CPU-only), and **Qwen3.5 2B / 4B** (plus optional Qwen4 35B).

Everything runs directly on your machine with real local file inspection, surgical edits, package installation, live web preview, Native Python 3.13 / Flask / Node.js execution, and strict OS-level guardrails.

---

## Highlights

- **Native Agentic Tool Calling & Capped Reasoning**
  - Uses Qwen3.5's native GGUF Jinja template (`tools`, `tool_calls`, `role: "tool"`) with optional capped reasoning (`--reasoning auto --reasoning-format deepseek --reasoning-budget 384`, toggleable via **Suy luận sâu**).
  - Up to **10 autonomous steps** per task with live step progress (`Bước X/10`), collapsible tool cards with `+/-` diff previews, multi-turn tool memory, instant `Esc` cancel, and **Auto-Verify Safety Net** (automatically runs `run_project` after runnable edits and feeds runtime errors back for self-repair).
  - **Seamless Brainstorm → Build → Run**: Brainstorm an app idea in Chat, open/create an empty project, and type `"triển khai code tiếp"` or `"run tôi xem"` — Gọn carries your brainstorm context forward, creates runnable HTML5/CSS/JS files (SVG/Canvas + Web Audio API), and opens live Preview automatically.
- **Slash Command Palette (`/`)**
  - Keyboard-navigable autocomplete (`↑` / `↓` / `Tab` / `Enter` / `Esc`) right in the composer:
    - `/agent` — Multi-step autonomous agent on the open project
    - `/fix` — Diagnose & surgically fix errors, then verify via `run_project`
    - `/review` — Read-only code review (bugs, security, performance with file & line citations)
    - `/test` — Run project & automated `gon.tests.json` checks
    - `/explain` — Read-only architecture & code explanation
    - `/chat` — Pure conversation without touching workspace files
- **10 Built-In Workspace Tools**
  - **Inspect**: `list_files`, `read_file` (120-line windowed slicing + Windows `fullPath`), `search_code` (case-insensitive with path prefix filter)
  - **Edit & Lifecycle**: `edit_file` (exact single-match CRLF-aware patch), `write_file`, `delete_file`, `mkdir` — all grouped into atomic **1-click Undo** batches with a clickable **Changed Files Strip** (`+`, `~`, `-`, `Hoàn tác`)
  - **Run & Packages**: `run_project` (Pyodide WASM, Native Python 3.13, HTML Preview, Flask 3.1, Node.js 24 / Express 5), `install_package` (`pip`/`npm` with offline/online support & mandatory confirmation), `run_command` (PowerShell with mandatory confirmation)
- **Smart Dependency & Root-Cause Diagnosis**
  - Automatically detects third-party Python imports (`moviepy`, `numpy`, `requests`, `PIL`, etc.) and routes execution to **Native Python 3.13** instead of failing in Pyodide.
  - Classifies runtime failures (`missing_package`, `missing_asset`, `env_limit`, `code_bug`) to stop blind retry loops and surface **1-click recovery action pills** directly in chat.
- **Warm Light & Dark Themes**
  - Warm paper Light mode by default, plus a 1-click **Warm Charcoal Dark mode** (`Giao diện tối`) persisted across sessions.
- **Security & Resource Invariants**
  - **Zero external Go dependencies** (`src/go.mod` stdlib only); **zero `innerHTML`** across the entire frontend.
  - Strict `os.Root` workspace containment, Windows symlink/reparse blocking, `Origin` + `X-Session` auth, strict CSP, and sandboxed iframe previews.
  - Real-time physical RAM guard, **Windows Job Object 768 MiB memory cap** on user processes, `gon.tests.json` edit/delete guardrails, mandatory `confirm()` dialogs for shell/package commands, and SHA-256 model integrity verification.

---

## Architecture & Repository Layout

```text
.
├── src/                    # Go 1.27.5 backend (stdlib only) + unit tests
│   ├── main.go             # HTTP server, auth/CSP, auto-model selection, lifecycle
│   ├── chat.go             # System prompts, OpenAI tools/thinking streaming, token fit
│   ├── engine.go           # llama-server process manager, RAM guard, Win64 Job Object
│   ├── profiles.go         # Qwen3.5 2B / 4B / Qwen4 35B profiles & RAM budgets
│   ├── projects.go         # os.Root workspace ops (list, read, search, write, patch, delete, undo)
│   ├── native.go           # Native Python 3.13, Flask, Node.js, pip/npm & PowerShell runner
│   ├── runtime.go          # Embedded static assets & sandboxed HTML preview bridge
│   ├── history.go          # Per-project persistent transcripts & opaque folder handles
│   ├── tasks.go            # Cross-request task timeouts & cancellation isolation
│   ├── picker_windows.go   # Native Windows COM folder picker
│   └── web/                # Embedded zero-build vanilla JS/CSS frontend
│       ├── index.html      # Unified chat + workspace + terminal + preview UI
│       ├── tools.js        # 10-tool agentic loop, Auto-Verify, dependency & error diagnosis
│       ├── agent.js        # Smart routing, brainstorm continuation, recovery pills, preview
│       ├── chat.js         # Zero-XSS Markdown, Slash Palette, Tool/Thinking cards, Changed Files
│       ├── intent.js       # Deterministic Vietnamese/English intent classifier (239 unit checks)
│       ├── planner.js      # Workspace task planner
│       ├── memory.js       # Persistent history & settings (theme, thinking, agent, limit)
│       ├── terminal.js     # Native Python 3.13 / Flask / Node / PowerShell UI client
│       └── *.css           # Warm Light & Warm Dark themes
├── tests/                  # Deterministic JS tests + Playwright E2E/contract suites
├── Licenses/               # Third-party open-source licenses
└── BENCHMARK-STUDIO.html   # Offline model benchmark report
```

---

## Build & Test

### Backend (Go 1.27.5+)

```powershell
cd src
go test -count=1 ./...
go vet ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o ..\Gon.exe .
```

### Frontend & Regression Checks (Node.js 24 + Python Playwright)

```powershell
# Syntax checks
node --check src\web\agent.js
node --check src\web\chat.js
node --check src\web\tools.js
node --check src\web\terminal.js
node --check src\web\memory.js

# Deterministic unit tests
node tests\intent.js
node tests\planner.cjs

# Offline Playwright contract & agent suites (requires local Gon.exe + python/native runtime)
python tests\agent.py
python tests\contracts.py
```

### Local Runtime Layout

Heavy local assets are intentionally excluded from Git via `.gitignore`. Place them alongside `Gon.exe` when running locally:
- `engine/` — `llama-server.exe` and `ggml`/`llama` CPU DLLs
- `models/` — `Qwen3.5-2B-Q5_K_M.gguf` and/or `Qwen3.5-4B-Q4_K_M.gguf`
- `python/` — Pyodide WASM runtime files
- `native/` — Portable Python 3.13, Node.js 24, offline wheels/npm cache

---

## Licenses

Third-party licenses for Go, llama.cpp, Python, Pyodide, Node.js, npm, and Express are included under [`Licenses/`](Licenses/).
