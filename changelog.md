# changelog

## 2.0.0-build.2 (2026-12-22, cycle 32)

### fixed
- `scripts/pre_push.py`: fast-guards job no longer dies at the flat 300s `_run_job` timeout on Windows — `CheckJob` now carries a per-job `timeout` (default 300s) and the `scripts/check` fast-guards job uses 900s, matching the snapshot budgets. The failing set (`case-collisions,health,shims,install-root`) was measured directly at 366s, exit 0.

### verified
- Go gates green uncached: `go vet` exit 0; `go test ./pkg/... ./cmd/... ./internal/... -count=1` all ok
- Edge CDP `:9222` live (HTTP 200); dashboard `:9120` down, so the route crawl was not run

### blocked (unchanged)
- Muse.ai consensus + sweep: `hermes-agent main` thread still needs Robert's manual activation
- 4 web parity files held in stash: host Node v24.23.0, repo needs >=26

## 2.0.0-build.2 (2026-12-22, cycle 29)

### fixed
- Windows lefthook pre-commit/pre-push: removed the `{just}` template (`sh "$(env -u GIT_DIR git rev-parse --show-toplevel)/scripts/hook-just"`) — lefthook wraps the run string in `sh -c "..."` on Windows, so the template's inner quotes terminated that string and every matching job died with `-u: -c: line 2: unexpected EOF` regardless of the `sh` on PATH. Jobs now invoke `scripts/hook-just` by cwd-relative path. `lefthook run pre-commit` passes (ruff + shims).
- `.gitattributes` now pins itself `text eol=lf`: with only `* text=auto` under `core.autocrlf=true`, a checkout rewrote it CRLF and `generate_shims.py --check` (byte-compare) failed on an unedited file.

## 2.0.0-build.2 (2026-12-22, cycle 24)

### fixed
- `.gitattributes`: extensionless shell entry points under `scripts/` (`check`, `hermes-gateway`, `hermes-python`, `hook-just`, `run-in-hermes-env`, `run-lefthook`) now pin `eol=lf`; under `core.autocrlf=true` they previously checked out CRLF, so `#!/usr/bin/env bash` arrived as `bash\r` and every git-hook job exec'ing them failed before its checks ran
- Go launcher dashboard readiness: replaced the flat 60s wait with `waitForDashboardProcess` — 5 minutes while the spawned dashboard process lives (first-run web UI build), fail-fast when it exits; pinned by two new tests in `cmd/hermes`

### verified
- Go gates green uncached: `go vet` exit 0; `go test ./pkg/... ./cmd/... ./internal/... -count=1` all ok
- dashboard `:9120` up via venv Python; all 20 routes HTTP 200; Edge CDP render of the shell confirmed (one 503 warning on `/api/sessions/stats` while the gateway is off)
- Muse.ai `hermes-agent main` side chat located via CDP (context still unverified; nothing posted)

### blocked (unchanged)
- `git push`: pre-push hook cannot parse its `{just}` template under the host's w64devkit BusyBox `sh` (repo authored against Git Bash) — not bypassed
- 4 web parity files uncommitted: host Node v24.23.0, repo needs >=26

## 2.0.0-build.2 (2026-12-21, cycles 9-10)

### verified
- stranded cycle-8 commit `46b5a4e` pushed and read back: `origin/main` = local HEAD, 0/0 (the earlier background push died with its turn; duplicate push rejected as already-up-to-date, no work lost)
- Go gates re-verified: `go vet` exit 0, full `go test ./pkg/... ./cmd/... ./internal/...` all ok, fresh `-count=1` slices green for repomap/agent/skill/gateway

### blocked (unchanged)
- 4 web parity files uncommitted: host Node v24.23.0, repo needs >=26
- dual-agent QA + multi-model consensus: dashboard `:9120` down, no verified hermes-agent Muse.ai thread

## 2.0.0-build.2 (2026-12-21)

### fixed
- pkg/repomap full-tree stall: Generate opened every candidate file (up to 2 MiB each) only to count lines, although ranking never uses the count, so foundation mode never printed its repo map list on this tree. It now prunes cache/binary paths, opens nothing during the walk unless ident ranking needs the bytes, and counts lines only for files kept after the MaxFiles cut. Full tree (29,956 files) maps in 3.7s warm with identical top-10 output; new tests cover cache/binary exclusion and ident ranking.

## 2.0.0-build.2 (2026-12-20)

### fixed
- pkg/memory SQLite isolation: tests set USERPROFILE as well as HOME (os.UserHomeDir ignores HOME on Windows), so they no longer share the real ~/.hermes/memory.db; initSQLite serializes through one connection and sets busy_timeout/WAL pragmas; GraphStore.Query no longer issues nested queries while result rows are open; GraphStore gained Close()
- fork Go delta from prior read-only cycles compiled and verified end to end: go vet, go test (25 packages), go build, and -race on scheduler/memory all pass

### changed
- roadmap.md / todo.md phase-2 checkboxes ticked where passing tests prove the item (agent loop, memory store, MCP server, scheduler)

## 1.0.0-build.2 (2026-06-14)

### added
- tool parity catalog (`pkg/compat`) - exact-name contracts from Claude Code, Codex, Warp, Aider, pi, and 10+ other harnesses
- provider routing (`pkg/adapters`) - cost/preference-aware provider selection with MCP and HyperCode adapters
- repo map generation (`pkg/repomap`) - aider-style context condensation with ranked file relevance
- foundation mode (`--foundation`) - integrated features from pi-mono and hyperharness
- mode switching in START.BAT for foundation mode

### changed
- main.go imports and initializes all integration packages
- START.BAT updated with foundation command and comprehensive help
- hermes-desktop.exe rebuilt with new packages (6.0 MB)

## 1.0.0-build.1 (2026-06-13)

### added
- go desktop app (`hermes-desktop.exe`) - launches python hermes web dashboard with process management
- go packages: `pkg/agent`, `pkg/gateway`, `pkg/mcp`, `pkg/memory`, `pkg/scheduler`, `pkg/skill`
- documentation structure: `version.md`, `changelog.md`, `roadmap.md`, `todo.md`, `vision.md`, `memory.md`, `deploy.md`, `ideas.md`, `handoff.md`

### changed
- merged upstream/main (34 commits) - ssl ca guard, read_extract tool, desktop scroll-to-bottom button, test improvements

### fixed
- upstream merge conflicts resolved (tinker-atropos submodule deletion accepted)

### notes
- go desktop app functions as launcher for python hermes dashboard (port 9120)
- go packages are stub implementations ready for expansion
- dashboard already running on port 9120 detected by launcher
## 2.0.0-build.1 (2026-06-18)

### added
- Initialized ultimate multi-language harness project structure.
- Updated vision, roadmap, and core documentation for massive porting effort.
- Set up directories for rust, go, java, csharp, typescript base.
