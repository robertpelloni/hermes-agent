# todo

## immediate (next session)
- [x] test foundation mode: START.BAT foundation (2026-12-21 cycle 7: binary built to TEMP, `--foundation` printed catalog + routing; process then falls through to the MCP/gateway daemon wait, so it needs Ctrl+C — same fallthrough as dashboard/gateway modes)
- [x] verify tool parity catalog shows all harnesses (32 tools across 6 harnesses: aider, claude-code, codex, hermes, pi, warp — verified live 2026-12-21)
- [x] verify provider routing selects correct providers (routing table printed live: anthropic/openai/google/openrouter rows — verified 2026-12-21)
- [x] verify repo map generation works on project (fixed 2026-12-21 cycle 8: Generate no longer opens every file to count lines — full tree 29,956 files in 3.7s warm with identical top-10; foundation smoke prints the top-10 list live)
- [ ] test go desktop binary on clean windows install
- [x] raise launcher dashboard readiness window (fixed 2026-12-22 cycle 25: `waitForDashboardProcess` — 5 min while the spawned process lives, fail-fast on process exit; tests pass. Was: 60s wait timed out during first-run web UI build, cycle 22)
- [ ] verify browser opens to correct dashboard url
- [ ] verify clean shutdown terminates both go binary and python subprocess
- [ ] verify dashboard detection skips re-spawn when already running
- [ ] fix Windows lefthook failure (re-root-caused 2026-12-22 cycle 29: lefthook --verbose shows it runs `"C:\Program Files\Git\bin\sh.exe" -c "sh "$(env -u GIT_DIR …)/scripts/hook-just" …"` — the template's inner double quotes terminate lefthook's own `sh -c "..."` string, so `env -u` lands outside and the job dies `-u: -c: line 2: unexpected EOF` regardless of which `sh` is on PATH; cycle-24 PATH hypothesis disproven cycle 28/29. Fix applied in `lefthook.yml`: jobs now invoke `scripts/hook-just` by cwd-relative path, no `$()`/quotes. Verify pre-commit + pre-push run clean, then commits can move — never bypass with --no-verify)
- [ ] activate `hermes-agent main` Muse.ai side chat manually once (verified to exist via CDP 2026-12-22 cycle 24; scripted clicks do not switch threads) to unblock multi-model consensus + Muse.ai sweep

## near-term (this week)
- [x] implement agent loop (pkg/agent/agent.go) - basic conversation handling
- [x] implement memory store with sqlite persistence (pkg/memory/memory.go)
- [x] add basic skill loader that discovers skills in skills/ (SKILL.md frontmatter, not .py — format verified 2026-12-21; pkg/skill Discover/LoadDir + tests, live probe: 45 skills)
- [x] test go test ./pkg/... ./cmd/... passes

## medium-term
- [x] implement gateway cli platform (pkg/gateway/gateway.go) - read from stdin, write to stdout (CLIPlatform loop, /quit ends session, 2026-12-21)
- [x] implement mcp server with basic tool registration (pkg/mcp/mcp.go)
- [x] implement scheduler with cron expression parsing (pkg/scheduler/scheduler.go)
- [x] add environment variable config: HERMES_MODEL, HERMES_PROVIDER, HERMES_PORT (PORT in cmd/hermes; MODEL/PROVIDER in pkg/agent DefaultConfig, 2026-12-21)
- [ ] integrate pi-ai multi-provider API from pi-mono
- [ ] integrate pi-agent-core event streaming from pi-mono

## optional/nice-to-have
- [ ] system tray icon for windows
- [ ] auto-reconnect if dashboard crashes
- [ ] logging to file instead of stdout
- [ ] config file (yaml or json) for desktop-specific settings
- [ ] graceful shutdown with timeout (kill subprocess after 10s)

## features integrated from other harnesses
- [x] tool parity catalog (hyperharness compat package)
- [x] provider routing (hyperharness foundation providers)
- [x] repo map generation (hyperharness foundation repomap)
- [x] mcp adapter system (hyperharness foundation adapters)
- [x] hypercode adapter (hyperharness foundation adapters)
- [ ] pi-ai unified multi-provider API (pi-mono packages/ai)
- [ ] pi-agent-core agent runtime (pi-mono packages/agent)
- [ ] pi-tui differential rendering (pi-mono packages/tui)
- [ ] pi-web-ui web components (pi-mono packages/web-ui)

---

# TODO

- Phase 2 Agent Loop functionality completed.
- Phase 2 Persistent Memory Storage completed.
- Phase 2 Auto-Committing of LLM Changes completed.
- Phase 2 In-Memory VFS change buffering completed.
- Parity Integrations (AST repomap, Search/Replace patching, MCP plugins, Dynamic Persona) completed across target languages.

The overarching Phase 2 objectives have been structurally fulfilled.

**Immediate actionable tasks for Next Session:**
1. Deep integration of the AST repository mapping (Tree-sitter) into the prompt building pipeline for Go, Rust, Java, C#, TS.
2. Hook up the MCP plugin loading system directly into the LLM Tool Calling workflow across all languages.

---

## massive multi-language port tasks
- [ ] Create base directories for `rust/`, `go/`, `csharp/`, `java/`, and `typescript/`.
- [ ] Add `https://github.com/just-every/code.git` as a submodule for feature analysis.
- [ ] Document Code CLI features and architecture.
- [ ] Re-implement Code CLI features in Rust, Go, C#, Java, TypeScript.
- [ ] Remove Code CLI submodule.
