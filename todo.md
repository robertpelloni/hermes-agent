# todo

## immediate (next session)
- [ ] test foundation mode: START.BAT foundation
- [ ] verify tool parity catalog shows all harnesses
- [ ] verify provider routing selects correct providers
- [ ] verify repo map generation works on project
- [ ] test go desktop binary on clean windows install
- [ ] verify browser opens to correct dashboard url
- [ ] verify clean shutdown terminates both go binary and python subprocess
- [ ] verify dashboard detection skips re-spawn when already running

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
