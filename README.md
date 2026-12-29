# Gọn Studio (vNext)

**Gọn Studio** is a local, offline-first agentic coding & chat desktop app for Windows powered by **Go 1.27.5** (zero external dependencies), **llama.cpp** (CPU-only), and **Qwen3.5 2B / 4B** (plus optional Qwen4 35B).

## Key Features

- **Native Agentic Tool Calling & Reasoning**:
  - Uses Qwen3.5's native GGUF Jinja template with OpenAI `tools`, `tool_calls`, `role: "tool"`, and capped deep reasoning (`--reasoning auto --reasoning-format deepseek --reasoning-budget 384`, toggled via **Suy luận sâu**).
  - Seamless multi-step agent loop (up to 10 steps) with live collapsible tool cards, `+/-` diff previews, multi-turn tool memory, instant `Esc` cancellation, and 1-click batch **Hoàn tác (Undo)**.
  - Seamless brainstorm-to-build-to-run workflow: brainstorming in Chat and typing `"triển khai code tiếp"` or `"run tôi xem"` in an empty project automatically builds runnable HTML5/CSS/JS apps (SVG/Canvas + Web Audio API) and opens live Preview.
- **10 Workspace Tools**:
  - Read-only: `list_files`, `read_file` (120-line windowed slicing + Windows `fullPath`), `search_code`.
  - Editing & lifecycle: `edit_file` (exact single-match CRLF-aware patch), `write_file`, `delete_file`, `mkdir`.
  - Execution & packages: `run_project` (Pyodide WASM, Native Python 3.13, HTML Preview, Flask 3.1, Node.js 24 / Express 5), `install_package` (`pip`/`npm` with offline/online toggle & mandatory confirmation), `run_command` (PowerShell with mandatory confirmation).
- **Smart Dependency & Error Diagnosis**:
  - Automatically detects third-party Python imports and routes scripts to Native Python 3.13 instead of trapping them in Pyodide.
  - Parses runtime errors (`missing_package`, `missing_asset`, `env_limit`) to stop blind retry loops and render 1-click recovery action pills directly in chat.
- **Security & Resource Guardrails**:
  - Zero external Go dependencies (`go.mod` stdlib only); zero-XSS vanilla JS/CSS frontend (no `innerHTML`, no build step).
  - Strict `os.Root` workspace containment, symlink/reparse blocking, Origin + `X-Session` auth, strict CSP & sandboxed iframe previews.
  - Real-time physical RAM guard, Windows Job Object 768 MiB memory limit for user processes, and SHA-256 model integrity verification.

## Project Structure

- `src/` — Go 1.27.5 backend (`main.go`, `chat.go`, `engine.go`, `profiles.go`, `projects.go`, `native.go`, `runtime.go`, `history.go`, `tasks.go`, `picker_windows.go`, `qwen4_adapter.go`) + unit tests (`*_test.go`).
- `src/web/` — Embedded zero-build vanilla JS/CSS frontend (`index.html`, `chat.js`, `agent.js`, `tools.js`, `intent.js`, `planner.js`, `memory.js`, `terminal.js`, `runner.js`, `*.css`).
- `tests/` — Deterministic JS unit tests (`intent.js`, `planner.cjs`) and Playwright E2E/contract suites (`agent.py`, `contracts.py`, `chat.py`, `score.py`).

## Build & Test

Run with Go 1.27.5 (or `..\go1.27.5-portable\go\bin\go.exe`):

```powershell
cd src
go test -count=1 ./...
go vet ./...
go build -trimpath -ldflags '-H=windowsgui -s -w' -o ..\Gon.exe .
```

Frontend checks (Node.js 24):

```powershell
node --check src\web\agent.js
node --check src\web\chat.js
node --check src\web\tools.js
node tests\intent.js
node tests\planner.cjs
```

> Note: Large local assets (`models/`, `engine/`, `native/`, `python/`, `*.gguf`, `*.exe`, `Projects/`, `.gon-data/`) are intentionally excluded via `.gitignore`.
