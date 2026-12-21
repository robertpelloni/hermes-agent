# Fork-delta triage — decision prep (2026-12-13, read-only audit)

Status: prep only. No keep/retire decision is made here; Robert owns that call.
All claims below were verified by direct file reads this cycle or in the
2026-12-12/13 cycle entries in `catchup-report.md`. Nothing was run; the
shell sandbox is still down, so no test/build result is claimed.

## Keep candidates (strong evidence)

| Delta | Evidence (verified by reading) | Recommendation |
|---|---|---|
| Go launcher `cmd/hermes/main.go` + root `go.mod` | `go.mod`: module `github.com/robertpelloni/hermes-agent`, go 1.25.0. Launcher retains agent/dashboard/gateway/cli/foundation modes, dashboard on port 9120. | KEEP locally; candidate to upstream only if Robert wants the Go launcher outside this fork. |
| `pkg/agent/agent.go` | Full conversation/streaming/tool-call loop: `HandleMessage`, `HandleMessageStream`, `runConversation`, compaction hook, tool registry execution. Not a stub. | KEEP. This makes `todo.md:14` and `roadmap.md:13` (agent loop unchecked) stale. |
| `pkg/memory/memory.go` | In-memory store plus optional SQLite backend (`SaveMessage`/`LoadMessages`). | KEEP. Makes `todo.md:15` and `roadmap.md:14` (memory unchecked) stale. |
| `pkg/compat/compat.go` | Real tool-parity catalog: `Catalog`, `ToolContract`, `DefaultCatalog` with Claude Code/Codex/Warp/Aider/pi/Hermes contracts. | KEEP. Standalone value; upstreaming candidate. |
| `pkg/repomap/repomap.go` + `ast_map.go` | Ranked repo-map generator (`Generate`, `calculateRank`) plus AST map. Tests present, not run. | KEEP. Standalone value; upstreaming candidate. |
| Drift checker `scripts/check-upstream-drift.ps1` | Read-only, threshold 500, exit 2 when behind exceeds it. Written 2026-12-12, never executed. | KEEP; first run still pending shell restore. |

## Flag for Robert's keep/retire call

| Delta | Evidence | Question |
|---|---|---|
| Second Go module `go/` (`module code-cli`, go 1.22.0, cobra, server on :8080) | Separate from root module; looks like harness scaffolding, not part of the launcher. | Keep, merge into root module, or retire? |
| Multi-language bases `rust/`, `csharp/`, `java/`, `typescript/` | All five bases (incl. Go) survived the refresh as CLI skeletons plus VFS/patch/repomap pieces, not full parity (2026-12-12 steady-state #2 entry). `todo.md:64` still lists creating them as unchecked. | Continue the 5-language parity goal, freeze as skeletons, or retire? This is the largest port surface. |
| Jules/Autopilot blocks in `roadmap.md:48-80` and `handoff.md:51-91` | Content describes a different project (Jules Autopilot Orchestrator, Borg fleet APIs) concatenated into this fork's docs during de-duplication cleanup. | Confirm these blocks belong here, or move them to their own project docs. |
| HyperNexus/TormentNexus headers in `AGENTS.md` (lines 1-7) | Auto-injected; root `AGENTS.md` is size-capped at 12k chars by `scripts/check`. | Load-bearing or droppable on next upstream sync? |

## Stale doc checkboxes (do not edit until Robert confirms)

- `todo.md:14-15` agent loop and memory store unchecked, but a later block in
  the same file (`todo.md:49-50`) says both are complete, and the code agrees
  with the later block. The checkboxes are not ground truth.
- `roadmap.md:13-18` phase 2 items unchecked, while `roadmap.md:70-74` marks
  the same items complete.
- Reconciling these needs one Robert decision (trust the code + later blocks)
  or a shell to run `go test ./pkg/... ./cmd/...` first.

## Package grading addendum (2026-12-13, read-only)

| Package | Grade | Evidence (first 50-60 lines read) |
|---|---|---|
| `pkg/adapters` | Real | `ProviderRoute`/`SelectProvider` routing plus `MCPAdapter`/`HyperCodeAdapter`; mutex-guarded server map. |
| `pkg/orchestration` | Real | `BuildPlan` routes via adapters, optionally builds repomap, derives steps. |
| `pkg/sessionruntime` | Real | `Session`/`Runtime` with JSON file persistence under `~/.hermes/sessions`, auto-save, load on start. |
| `pkg/compaction` | Real | `Compactor` with token threshold (default 8000), keeps system + recent 6, summarizes middle. |
| `pkg/assimilation` | Data catalog | `Inventory()` returns hardcoded toolchain list (hypercode, pi-mono, aider, ...); no I/O, plan data only. |
| `pkg/modelregistry` | Real | Provider registry (10 providers with env vars/docs) plus default models, mutex-guarded. |
| `pkg/plugin` | Real (thin) | `Manager` discovers plugin dirs under `~/.hermes`; lifecycle hooks defined, loading logic beyond line 50 not graded. |
| `pkg/toolregistry` | Real | Singleton `Registry`, `Register` with validation, sorted lookup. |
| `pkg/scheduler`, `pkg/mcp`, `pkg/gateway`, `pkg/skill` | See 2026-12-13 baseline-prep entry | Scheduler/MCP real; gateway interface-only beyond CLI; skill in-memory only. |

No stub/TODO-only package was found in this pass. All grades are
verified-by-reading only; `go test ./pkg/...` still needs a shell.

## Remaining-packages grading addendum (2026-12-13, read-only)

Correction: the earlier statement that every `pkg/*` package had been
graded was too broad. These six were not in the table above and are
graded here from their first 60 lines each.

| Package | Grade | Evidence (verified by reading) |
|---|---|---|
| `pkg/ai` | Types only (by design) | `types.go` defines `Api`, `Provider`, `ThinkingLevel`, `CacheRetention`, and content-type constants for 14 providers; no client logic in this file. |
| `pkg/aiclient` | Real | `aiclient.go` is a multi-provider streaming HTTP client (`NewClient`, per-provider default base URLs for OpenAI, Anthropic, Google, Groq, xAI, Mistral, OpenRouter, DeepSeek, local LLM). |
| `pkg/lspclient` | Real | `client.go` wraps a JSON-RPC LSP connection with lazy `gopls` start (PATH, then `go tool` fallback), a mutex, and a singleton `Get()`. |
| `pkg/prompttemplates` | Real | `loader.go` embeds `templates/*.txt` (`go:embed`), with `Load`, `List`, and a `Default` fallback prompt; has `loader_test.go`. |
| `pkg/subcmd` | Real (thin) | `run_binary.go` is one helper: `RunBinary` runs an external binary under a context timeout and returns combined output. |
| `pkg/tools` | Real | `bash_tool.go` registers a native `bash` tool in `init()` via `toolregistry.Global()`, with timeout/workdir/background parameters and a typed `BashResult`; sibling files cover file, search, web, graph, LSP, and Ollama tools, with tests for adrenaline and Ollama tools. Note: no approval gate is visible in the first 60 lines of `bash_tool.go`; whether one exists deeper in the handler is ungraded and should be checked before any Go-side tool execution is trusted. |

With this addendum, every `pkg/*` directory found by scoped search
(`ai`, `aiclient`, `lspclient`, `prompttemplates`, `subcmd`, `tools`,
plus the packages graded above) now has a read-only grade. Compile and
test confirmation still needs `go test ./pkg/...` under a working shell.

## Second-module grading addendum (2026-12-13, read-only)

| Item | Grade | Evidence (verified by reading) |
|---|---|---|
| `go/go.mod` + `go/main.go` (module `code-cli`) | Broken by construction | `go/go.mod` declares `module code-cli` (go 1.22.0, cobra) with no `require`/`replace` for the root module, but `go/main.go:11-12` imports `github.com/robertpelloni/hermes-agent/internal/shadowpilot` and `.../internal/agent`. As a nested module it is excluded from the root module, so those imports cannot resolve from `go/`. |
| `internal/shadowpilot` | Missing | Scoped search of `internal/` for `shadowpilot`/`GetSubmoduleStatus` returned no match, and direct read of `internal/shadowpilot/shadowpilot.go` failed with path-not-found. So `go/main.go:46` calls a package that does not exist in the tree. Its `/system/status` handler cannot compile even if the module mismatch is fixed. |
| `internal/agent/loop.go` | Real (root module) | `StartRepl` wraps `pkg/agent.New(DefaultConfig())` and `HandleMessage`; belongs to the root module, not to `go/`. This is what `go/main.go` chat mode tries to reuse. |
| `internal/tui/model.go` | Real (root module, ungraded beyond line 50) | Bubble Tea model importing `hermes_cli/skin` (`package skin` verified present) and `pkg/agent`. Part of the root Go TUI, separate from `go/`. |

Effect on decision 3 in `OWNER-DECISIONS.md`: the second `go/` module is
not merely dead weight; it cannot build as-is for two independent reasons
(module mismatch plus a missing imported package). Retire or merge now
needs no test run to justify; keeping it would require fixing both.

## Go tool-execution posture addendum (2026-12-13, read-only)

Deep check of the question flagged in the `pkg/tools` grade above:
is there an approval gate anywhere in Go-side tool execution?
Answer: no. Verified by reading this cycle:

- `pkg/tools/bash_tool.go` (`bashHandler`, read in full): any
  model-supplied `command` string runs via `exec.CommandContext(ctx,
  "cmd", "/c", command)` with `cmd.Env = os.Environ()` and no
  approval prompt, allowlist, denylist, or workdir containment.
  Despite the tool name, on Windows it is `cmd`, not bash. The
  `background=true` path is likewise ungated and also ignores the
  timeout. The only controls are the timeout itself (default 30s,
  silently reset to 30s when the supplied value does not parse) and
  the optional `workdir` (no containment check). The
  `contextWithTimeout` helper at the end of the file is dead code;
  the handler builds its context inline.
- `pkg/tools/file_tools.go`: `readFileHandler`/`writeFileHandler`
  apply only `filepath.Clean` (normalization, not confinement).
  The writer creates parent dirs (`MkdirAll`, 0755) and writes to
  any absolute path with a caller-overridable mode. No gate.
- Dispatch path: a scoped search for
  `approval|allowlist|denylist|blocklist|confirm` across
  `pkg/agent` and `pkg/toolregistry` returned zero matches, and
  `pkg/agent/agent.go` executes `pendingToolCalls` directly. There
  is no hook between model output and tool execution.

Posture vs policy: this crosses no boundary in `SECURITY.md` —
§2.2 names OS-level isolation as the only boundary and treats the
approval gate as accident-prevention, not containment. But the
Python side ships that heuristic layer (§2.4) and the Go side has
none, so the Go agent is one layer thinner. Today the exposure is
local-only: `pkg/gateway` implements just `CLIPlatform`, and the
launcher's modes are local (agent REPL, dashboard, TUI). If a Go
gateway/network platform is ever added, the `SECURITY.md` rule
that network surfaces require an operator allowlist (and must fail
closed without one) would apply to this dispatch path. Decision
for Robert: accept as-is for local use, or add a Python-parity
heuristic gate before any network-facing Go mode ships. No code
changed this cycle; compile/test confirmation still needs a shell.

## Web/other tool posture addendum (2026-12-13, read-only)

Deep read of the remaining `pkg/tools` handlers not covered above:

- `pkg/tools/web_tool.go`: `webExtractHandler` does `http.Get` on any
  model-supplied URL with no scheme/host allowlist, no timeout (the
  default client has none), no status-code check, and an unbounded
  `io.ReadAll` of the body. `webSearchHandler` has the same no-timeout
  and no-status-check pattern against DuckDuckGo. This is an SSRF and
  hang/memory surface if a network-facing Go mode ever ships; it is
  also a local robustness bug today (one slow URL hangs the tool).
- `pkg/tools/bash_tool.go` background path (line 67-79): `cmd.Start()`
  with no `Wait`, no timeout, and no output capture, so the documented
  timeout is ignored and the child is never reaped by this code.
- Contrast, safer by construction: `pkg/tools/ollama_tool.go` passes
  model/prompt as argv to `subcmd.RunBinary` with a 30s/15s timeout (no
  shell), and `graph_tool.go`/`lsp_tool.go` dispatch only to the
  in-process graph store / `gopls` client with a fixed method set.

Effect: extends the Go tool-gate call in `OWNER-DECISIONS.md`. Before
any network-facing Go mode, `web_extract`/`web_search` need at minimum
a client timeout, a body-size cap, and a status check; the allowlist
question stays Robert's.

Fix applied 2026-12-13 (later cycle, read-back verified, not compiled):
`pkg/tools/web_tool.go` now uses a shared 15s-timeout client, checks
2xx status, caps bodies at 2 MiB via `io.LimitReader`, validates
`web_extract` URLs as absolute http/https, and clamps `max_results`
to 1-20. `pkg/tools/bash_tool.go` background path now runs under the
parsed timeout via `CommandContext` and calls `Wait` to reap the
child. The allowlist/SSRF-to-private-address question stays Robert's.
Compile/test confirmation still needs a shell and `go vet`/`go test ./pkg/tools/...`.

## File-read cap fix (2026-12-13, read-back verified, not compiled)

`pkg/tools/file_tools.go` `readFileHandler` and `pkg/tools/search_tools.go`
`editFileHandler` both used unbounded `os.ReadFile`, so a model-supplied
path to a huge file loaded it whole into memory (the Python `read_file`
caps at 100,000 chars by default). Both now go through `readFileCapped`
in `file_tools.go`: stream via `io.LimitReader` at 2 MiB + 1 and error
over the cap. Tests in `pkg/tools/file_tools_test.go` cover small read,
oversized read rejection, oversized edit rejection (unique marker, so
it cannot pass via the old uniqueness error), and small edit. Compile/test still
needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/...`.

## Remaining-bounds fix (2026-12-13, read-back verified, not compiled)

The three items left open above are now fixed. `searchContentHandler`
streams each file (trailing context window plus matches awaiting
after-context, per-file results merged only on a clean scan, file
closed per file instead of deferred inside the walk) instead of
loading it whole. `ollama_native_tool.go` caps its error body at
4 KiB via `io.LimitReader` and raises its stream scanner to a 1 MiB
max token. `bash_tool.go` now routes timeouts through
`parseBashTimeout`: invalid or non-positive values fall back to 30s
and valid values clamp to 10 minutes. Tests: `TestSearchContentContextAroundMatch`
and `TestSearchContentStreamsLargeFile` in `search_tools_test.go`,
`TestOllamaRunNativeCapsErrorBody` and `TestOllamaRunNativeLongStreamLine`
in `ollama_native_tool_test.go`, and `TestParseBashTimeout` in the new
`bash_tool_test.go`. No `pkg/tools` unbounded-read item remains open
by reading; the private/local URL allowlist call stays Robert's.

## Output-cap fix (2026-12-13, read-back verified, not compiled)

Correction to the remaining-bounds addendum above: it closed unbounded
*reads*, but three unbounded *output accumulations* remained.
`pkg/tools/bash_tool.go` foreground stdout/stderr, `pkg/subcmd/run_binary.go`
combined output (used by `ollama_run`, `ollama_list`, and `adrenaline_chat`),
and the streamed buffer in `pkg/tools/ollama_native_tool.go` could all grow
without bound on model-triggered input. All three are now capped: bash keeps
1 MiB per stream with a `[output truncated]` marker, `RunBinary` keeps 2 MiB
combined with the same marker (mutex-guarded, since stdout and stderr share
one writer), and the Ollama native stream errors over 2 MiB. Tests:
`TestCappedOutputBufferBoundsAndMarksTruncation`, `TestCappedBuffer*` in the
new `pkg/subcmd/run_binary_test.go`, and
`TestOllamaRunNativeRejectsOversizedStream`. Still needs a shell:
`go vet ./pkg/tools/... ./pkg/subcmd/...` and
`go test ./pkg/tools/... ./pkg/subcmd/... -count=1`.

## Write-cap fix (2026-12-13, read-back verified, not compiled)

Correction to the output-cap addendum above: it capped process output,
but the file-write path was still unbounded. `pkg/tools/file_tools.go`
`writeFileHandler` passed any model-supplied `content` string straight to
`os.WriteFile`, and `pkg/tools/search_tools.go` `editFileHandler` wrote
any replacement result the same way, so either could fill the disk.
Both now reject results over 2 MiB (`maxFileWriteBytes`, mirroring the
read cap) before any write, and the oversized case leaves the target
file untouched. `parseIntMode` in the same file also silently ignored
invalid modes and accepted setuid, setgid, and sticky bits (for example
`4755` or `7777`) plus arbitrarily long octal strings that could wrap;
it now validates digits, rejects any value over `0777`, and
`writeFileHandler` returns an error on an invalid or non-string mode
instead of silently writing with `0644`. The old `TrimPrefix` handling
that made mode `0` an error is gone, so `0`, `0644`, and `0777` parse
as written. Tests: `TestWriteFileHandlerSmallFile`,
`TestWriteFileHandlerRejectsOversizedContent`,
`TestWriteFileHandlerRejectsInvalidMode`, `TestParseIntMode`, and
`TestEditFileHandlerRejectsOversizedResult` in
`pkg/tools/file_tools_test.go`. Still needs a shell:
`go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Graph-cap fix (2026-12-13, read-back verified, not compiled)

`pkg/memory/graph.go` `Query("MATCH (n) RETURN n")` loaded every node
and `FindRelated` accepted any depth, so a model query could fan out
without bound; `pkg/tools/graph_tool.go` then marshaled the whole
result. Both are now capped: `Query` uses `LIMIT 1000`
(`MaxGraphQueryNodes`) for both patterns, `FindRelated` clamps depth
to 10 (`MaxGraphDepth`) and stops at 1000 nodes
(`MaxGraphRelatedNodes`), and `graphQueryHandler` rejects marshaled
JSON over 2 MiB (`maxGraphJSONBytes`), mirroring the file/web caps.
Tests: `TestGraphQueryCapsAllNodes` and `TestFindRelatedClampsDepth`
in `pkg/memory/graph_test.go`, plus `TestGraphQueryHandler*` in the
new `pkg/tools/graph_tool_test.go`. Still needs a shell:
`go vet ./pkg/memory/... ./pkg/tools/...` and
`go test ./pkg/memory/... ./pkg/tools/... -count=1`.

## AI-client error-cap fix (2026-12-13, read-back verified, not compiled)

`pkg/aiclient/aiclient.go` `streamOpenAICompatible` read a provider's
non-200 error body with unbounded `io.ReadAll`, so a large error page
could grow memory without bound and bloat the error event. It now goes
through `readAPIErrorBody`, capped at 8192 bytes (`maxAPIErrorBytes`,
same pattern as the Ollama tool error cap). Tests in the new
`pkg/aiclient/aiclient_test.go` cover the cap helper (large and small
bodies) and the streamed error path via `httptest` (20,000-byte error
body yields an error at most `len("API error 500: ") + 8192` long).
Still needs a shell: `go vet ./pkg/aiclient/...` and
`go test ./pkg/aiclient/... -count=1`.

## Repomap/adapters/session caps fix (2026-12-13, read-back verified, not compiled)

The remaining unbounded `os.ReadFile` calls outside `pkg/tools` are now
capped. `pkg/repomap.Generate` skips files over 2 MiB (`MaxFileBytes`,
counted in `Stats.Skipped`) instead of loading a whole repo file by file,
and `GenerateASTMap` skips oversized files the same way.
`pkg/adapters.DiscoverMCPConfigs` caps `.mcp.json`/`mcp.json` at 1 MiB
(`MaxMCPConfigBytes`). `pkg/sessionruntime.loadSessions` caps a session
file at 16 MiB (`MaxSessionFileBytes`), and `Fork`/`Truncate` no longer
panic on an out-of-range `msgCount`, an empty session, or a negative
`keep`. The embedded templates in `pkg/prompttemplates` are bounded by
the embed itself and were left alone. Tests: `TestGenerateSkipsOversizedFile`
and `TestGenerateASTMapSkipsOversizedFile` in `pkg/repomap/ast_map_test.go`,
new `pkg/adapters/adapters_test.go`, and new
`pkg/sessionruntime/runtime_test.go`. Still needs a shell:
`go vet ./pkg/repomap/... ./pkg/adapters/... ./pkg/sessionruntime/...` and
`go test ./pkg/repomap/... ./pkg/adapters/... ./pkg/sessionruntime/... -count=1`.

## MCP server request-cap fix (2026-12-13, read-back verified, not compiled)

`pkg/mcp/mcp.go` `ServeHTTP` decoded the JSON-RPC body with no cap and
`Start` used bare `http.ListenAndServe` with no timeouts. This server
listens on a network address (`:9090` by default), so this was the first
remaining unbounded path that is network-facing by default, not only
model-facing. It now caps the body at 2 MiB (`MaxRequestBytes`, via
`http.MaxBytesReader`, returning 413 on `*http.MaxBytesError` before any
tool dispatch) and serves through an `http.Server` with
`ReadHeaderTimeout` 10s, `IdleTimeout` 120s, and `MaxHeaderBytes` 1 MiB.
No total read/write timeout was set, because `tools/call` handlers can
run long tools. Tests in the new `pkg/mcp/mcp_test.go` cover a small
`tools/list`, an oversized `tools/call` rejected with 413 and the
handler not called, and non-POST rejection. Still needs a shell:
`go vet ./pkg/mcp/...` and `go test ./pkg/mcp/... -count=1`.

## Anthropic streaming fix (2026-12-13, read-back verified, not compiled)

`pkg/aiclient/aiclient.go` `streamAnthropic` previously discarded the
response body (`_ = resp // Parse SSE similarly`) and emitted
`done`/`IsComplete` unconditionally, so every Anthropic call returned
empty success — including on HTTP 401/500, which `Complete()` surfaced
as `"", nil, nil`. It now checks the status code (capped error body via
`readAPIErrorBody`), parses the SSE stream (`text_delta`,
`thinking_delta`, `tool_use` via `content_block_start`/
`input_json_delta`/`content_block_stop`, usage from
`message_start`/`message_delta`, stop reason, and in-stream `error`
events), declares `opts.Tools` in Anthropic `input_schema` form, honors
`opts.SystemPrompt`, and defaults `max_tokens` to 1024 when unset
(Anthropic requires it). Tests in `pkg/aiclient/aiclient_test.go`
(`TestStreamAnthropicParsesTextStream`,
`TestStreamAnthropicReportsHTTPError`, `TestStreamAnthropicParsesToolUse`)
are `httptest`-only. Still needs a shell: `go vet ./pkg/aiclient/...`
and `go test ./pkg/aiclient/... -count=1`. Note: `streamGoogle` in the
same file is still a stub that emits `done` without any request — same
false-success class, not yet fixed.

## Google streaming fix (2026-12-14, read-back verified, not compiled)

`pkg/aiclient/aiclient.go` `streamGoogle` was the same false-success stub
class as the fixed Anthropic path: it discarded any request and emitted
`done` unconditionally. It now posts to
`/models/{model}:streamGenerateContent?alt=sse` with `x-goog-api-key`,
maps user/assistant to `user`/`model` contents, tool results to
`functionResponse` parts, system text to `systemInstruction`, tools to
`functionDeclarations`, and generation options to `generationConfig`. It
checks the status code (capped error body), parses text and
`functionCall` parts (synthesized `call_<name>_<n>` IDs, since Google
returns no ID), emits usage from `usageMetadata`, and surfaces the
`finishReason` as the stop reason. Tests in `pkg/aiclient/aiclient_test.go`
(`TestStreamGoogleParsesTextStream`, `TestStreamGoogleReportsHTTPError`,
`TestStreamGoogleParsesFunctionCall`) are `httptest`-only. Same cycle:
`streamMistral` no longer double-closes the event channel — it had its own
deferred close plus `streamOpenAICompatible`'s, which would panic on every
Mistral stream; it now delegates ownership to that function. Still needs a
shell: `go vet ./pkg/aiclient/...` and `go test ./pkg/aiclient/... -count=1`.

## Tool-call history fix (2026-12-14, read-back verified, not compiled)

The Go agent's second tool-loop turn could not work against a real
provider. `pkg/agent/agent.go` never recorded the assistant tool call
in structured form: `runConversation` appended a plain text
`[Using tool: ...]` message and the streaming loop appended nothing,
then both appended tool results. Providers reject a tool result that
does not follow its tool call (OpenAI, Anthropic, and Google all pair
them). `ai.NewToolCallMessage` existed for exactly this and was
unused. Both loops now append it before executing the tools. In the
same pass, `pkg/aiclient` `streamOpenAICompatible` sent an assistant
tool call as a made-up content part (`type: toolCall` with a map
`arguments`); it now emits the OpenAI wire form — top-level
`tool_calls` with `function.arguments` as a JSON string — and
`streamAnthropic` no longer ignores the marshal/request errors and
dereferences a possibly nil request (a bad base URL panicked the
goroutine); `anthropic-version` is now always sent. Tests in
`pkg/aiclient/aiclient_test.go`
(`TestStreamOpenAICompatibleSendsToolCallHistory`,
`TestStreamAnthropicRejectsBadBaseURLWithoutPanic`) are
`httptest`-only. Still needs a shell: `go vet ./pkg/aiclient/...
./pkg/agent/...` and `go test ./pkg/aiclient/... ./pkg/agent/... -count=1`.

## Compaction tool-pair fix (2026-12-14, read-back verified, not compiled)

Both Go compaction paths could orphan a tool result. `pkg/agent`
`compactMessages` and `pkg/compaction.Compact` kept the last N
messages by count, so the kept window could start with a `RoleTool`
message whose assistant tool call had been summarized away; every
provider that pairs calls and results (OpenAI, Anthropic, Google)
then rejects the next request. This was the same pairing invariant
restored in the tool-call history fix, broken again at the
compaction boundary. Both now walk `keepStart` back over every
consecutive tool result so the assistant tool call is kept with
its results. Tests: `TestCompactMessagesDoesNotOrphanToolResult`
in `pkg/agent/compaction_test.go`, and
`TestCompactDoesNotOrphanToolResult` plus
`TestCompactDoesNotOrphanSecondToolResult` (two results from one
call) in the new `pkg/compaction/compaction_test.go`. Still needs
a shell: `go vet ./pkg/agent/... ./pkg/compaction/...` and
`go test ./pkg/agent/... ./pkg/compaction/... -count=1`.

## Session-truncate + scheduler-parse fix (2026-12-14, read-back verified, not compiled)

Third truncation path missed by the compaction fix: `pkg/sessionruntime`
`Truncate` kept system + last N by count, so its window could start
with a `RoleTool` result whose call was cut — same provider pairing
break as `pkg/agent`/`pkg/compaction`. It now walks `keepStart` back
over consecutive tool results. Same file: `Search` with limit <= 0
returned one result; it now returns none. Tests:
`TestTruncateDoesNotOrphanToolResult` and
`TestSearchNonPositiveLimitReturnsEmpty` in `pkg/sessionruntime/runtime_test.go`.
Also `pkg/scheduler`: `parseTime` accepted `25:99` (silently rolled
by `time.Date`), and `parseDuration` accepted `0d`/`-2d`/`0w` and
overflowed on huge day/week counts. Both now validate range and
overflow. Tests: `TestParseTimeInvalidBounds` and extended
`TestParseDurationInvalid` in `pkg/scheduler/scheduler_test.go`.
Still needs a shell: `go vet ./pkg/sessionruntime/... ./pkg/scheduler/...`
and `go test ./pkg/sessionruntime/... ./pkg/scheduler/... -count=1`.

## Session Fork tool-pair + overwrite fix (2026-12-14, read-back verified, not compiled)

Fourth place the tool-call pairing invariant could break: `pkg/sessionruntime.Runtime.Fork`
copies a prefix, so a `msgCount` ending right after an assistant tool
call produced a fork whose history ended with an unpaired call, which
providers reject on the next request. It now extends the prefix over
every consecutive tool result, drops the call when the source has no
(or only a partial) result for it, and rejects a `newID` that already
exists instead of silently overwriting that session (matching
`Create`). Tests: `TestForkDoesNotEndWithUnpairedToolCall`,
`TestForkDropsDanglingToolCall`, and `TestForkRejectsExistingSession`
in `pkg/sessionruntime/runtime_test.go`. Still needs a shell:
`go vet ./pkg/sessionruntime/...` and
`go test ./pkg/sessionruntime/... -count=1`.

## Assistant-turn merge + empty-success fix (2026-12-14, read-back verified, not compiled)

Both Go agent loops recorded a turn that produced text plus tool calls
as two assistant messages in a row: a text message, then a separate
tool-call message, then the tool results. Anthropic and Google require
alternating roles, so that history could be rejected on the next
request; the text-detected tool-call path also kept the raw JSON/XML
as assistant text. Both loops now detect text tool calls first, drop
that raw text, and record one `assistantTurnMessage` (text first, then
tool calls) before the results. Same pass: `runConversation` returned
`"", nil` when `MaxIterations` was exhausted or zero; it now returns
the max-iterations error (the streaming loop already did). Tests in
the new `pkg/agent/agent_test.go`:
`TestAssistantTurnMessageCombinesTextAndToolCalls`,
`TestAssistantTurnMessageWithoutTextKeepsOnlyToolCalls`, and
`TestRunConversationZeroIterationsReturnsError`. Still needs a shell:
`go vet ./pkg/agent/...` and `go test ./pkg/agent/... -count=1`.

## Scheduler duplicate-dispatch fix (2026-12-14, read-back verified, not compiled)

`pkg/scheduler` `tickJobs` collected a due job on every tick, but
`executeJob` only set `NextRun` after the handler finished in its
goroutine. A handler slower than the tick (5s by default) was therefore
dispatched again and again in parallel, and `RunHistory` also grew
without bound. `tickJobs` now claims a job with a `running` flag under
the lock before dispatch, the completion path clears it and caps
history at 1000 records (`maxRunHistory`), and a one-shot delete now
only removes the same job pointer. `AddJob` also rejects a nil job or
nil handler instead of panicking later. Tests:
`TestSlowJobNotRedispatchWhileRunning` (a blocked handler starts once
over many ticks) and `TestAddJobRejectsNilAndNilHandler` in
`pkg/scheduler/scheduler_test.go`. Still needs a shell:
`go vet ./pkg/scheduler/...` and `go test ./pkg/scheduler/... -count=1`.

## OpenAI tool-call flush fix (2026-12-14, read-back verified, not compiled)

`pkg/aiclient` `streamOpenAICompatible` only emitted `tool_call_complete`
inside the `finish_reason` branch, so a provider that ended the stream
with a bare `[DONE]` or a clean EOF without a finish reason had its
accumulated tool calls silently dropped; the agent then saw no tool
calls and returned empty text as the final answer. It now flushes
pending calls in index order both on `finish_reason` and after the
scan loop via a shared `emitToolCalls` helper. Test:
`TestStreamOpenAICompatibleFlushesToolCallsWithoutFinishReason` in
`pkg/aiclient/aiclient_test.go` (`httptest`-only). Still needs a shell:
`go vet ./pkg/aiclient/...` and `go test ./pkg/aiclient/... -count=1`.

## Anthropic tool-result merge + EOF flush fix (2026-12-14, read-back verified, not compiled)

Three linked defects in the Anthropic path. `ai.NewToolResultMessage`
baked `Error: ` into the text but never set `Message.IsError`, so no
provider could mark a failed result. `streamAnthropic` then turned
each parallel tool result into its own user message (breaking role
alternation; Anthropic wants all parallel `tool_result` blocks in one
user message) and dropped `is_error` entirely. It also only emitted a
tool call on `content_block_stop`, so a stream ending at clean EOF
without that event silently dropped the call — the same class as the
OpenAI flush fix above. All three are now fixed: the helper sets
`IsError`, consecutive tool results merge into one user message with
`is_error` when set, nil tool-call arguments send `{}` not `null`,
and pending `tool_use` blocks flush in index order after the scan
loop. Tests: `TestStreamAnthropicFlushesToolUseWithoutBlockStop` and
`TestStreamAnthropicMergesParallelToolResults` in
`pkg/aiclient/aiclient_test.go` (`httptest`-only). Still needs a shell:
`go vet ./pkg/aiclient/... ./pkg/ai/...` and
`go test ./pkg/aiclient/... ./pkg/ai/... -count=1`.

## Google tool-result merge + nil-args fix (2026-12-14, read-back verified, not compiled)

`streamGoogle` had the Google form of the Anthropic merge defect above:
each parallel tool result became its own `user` content, so the history
had two user contents in a row, and a tool call with no arguments sent
`"args": null` instead of an object. Consecutive tool results now merge
into one user content as multiple `functionResponse` parts, and nil
arguments send `{}`. Test: `TestStreamGoogleMergesParallelToolResults`
in `pkg/aiclient/aiclient_test.go` (`httptest`-only, also asserts the
empty-object args). Still needs a shell: `go vet ./pkg/aiclient/...`
and `go test ./pkg/aiclient/... -count=1`.

## OpenAI system-prompt fix (2026-12-14, read-back verified, not compiled)

`pkg/aiclient` `streamOpenAICompatible` never read `opts.SystemPrompt`,
while `streamAnthropic` and `streamGoogle` both honor it (appended to
any system-role message text). A caller that set `StreamOptions.SystemPrompt`
instead of sending a system message therefore silently lost its
instructions on OpenAI, OpenRouter, Groq, xAI, DeepSeek, Mistral, and
local providers. The OpenAI path now collects system-role text plus
`opts.SystemPrompt` and sends it as one leading `role: system` message
with string content. Test:
`TestStreamOpenAICompatibleSendsSystemPrompt` in
`pkg/aiclient/aiclient_test.go` (`httptest`-only; asserts both texts
merge into the first message and the user message follows). Still
needs a shell: `go vet ./pkg/aiclient/...` and
`go test ./pkg/aiclient/... -count=1`.

## Anthropic generation-options fix (2026-12-14, read-back verified, not compiled)

`pkg/aiclient` `streamAnthropic` never read `opts.Temperature` or
`opts.TopP`, while `streamOpenAICompatible` sends both and
`streamGoogle` maps both into `generationConfig`. The Go agent passes
both on every call (`pkg/agent` `DefaultConfig`: 0.7 and 0.9), so a
caller's sampling settings silently had no effect on Anthropic. It now
sends `temperature` when non-zero and `top_p` when positive, matching
the OpenAI path's guards (zero still means unset in this codebase).
Test: `TestStreamAnthropicSendsTemperatureAndTopP` in
`pkg/aiclient/aiclient_test.go` (`httptest`-only). Still needs a shell:
`go vet ./pkg/aiclient/...` and `go test ./pkg/aiclient/... -count=1`.

## OpenAI trailing-usage + late tool-ID fix (2026-12-14, read-back verified, not compiled)

`pkg/aiclient` `streamOpenAICompatible` returned on the first
`finish_reason` chunk and skipped chunks with no choices, so a trailing
usage-only chunk (`choices: []` with `usage`, the form providers use
when usage is reported after the finish chunk) was dropped and
`Complete`/agent usage accounting lost it. It now records the stop
reason, emits usage from an empty-choices chunk, and emits exactly one
`done` with that stop reason after the scan ends. The same pass now
copies a tool-call ID that arrives in a later delta onto the pending
call, instead of keeping the empty ID from the first delta. Tests:
`TestStreamOpenAICompatibleEmitsUsageAfterFinishReason` and
`TestStreamOpenAICompatibleUsesLateToolCallID` in
`pkg/aiclient/aiclient_test.go` (`httptest`-only). Still needs a shell:
`go vet ./pkg/aiclient/...` and `go test ./pkg/aiclient/... -count=1`.

## Tool-definition schema fix (2026-12-14, read-back verified, not compiled)

`pkg/agent` `buildToolDefinitions` sent every tool parameter to
providers as a required string with no description. Registry entries
store parameters as `map[string]string` (almost every tool) or
`map[string]any` (`web_search` only), but the converter only read
`map[string]any`, so the type assertion failed for the common form:
`lsp` `line`/`character` lost their `integer` type, every
description was dropped, and optional parameters (`bash`
`timeout`/`workdir`/`background`, `write_file` `mode`, and similar)
were marked required, so the model had to invent values for them.
It now reads both map forms via `toolParameterFromInfo`, sorts
parameters by name, and marks a parameter required only when the
registration says so (handlers still reject a missing argument the
call truly needs). Tests: `TestBuildToolDefinitionsReadsStringMapParams`
and `TestBuildToolDefinitionsReadsAnyMapAndExplicitRequired` in
`pkg/agent/agent_test.go`. Still needs a shell: `go vet ./pkg/agent/...`
and `go test ./pkg/agent/... -count=1`.

## Text tool-call ID fix (2026-12-14, read-back verified, not compiled)

`pkg/agent` `detectTextToolCall` returned every text-detected call
(JSON, `<tool_call>` XML, and `<function=` forms) with an empty ID,
and even dropped an explicit JSON `id` (it was excluded from the
arguments but never used as the call ID). Both agent loops then
recorded that call via `assistantTurnMessage` and appended its result
with the same empty ID, so the next provider request carried a tool
call with `id: ""` and a result with an empty `tool_call_id` /
`tool_use_id` — the pairing restored by the tool-call history fix
was broken again on the text path (the FreeLLM-style servers this
detector exists for). All three patterns now go through
`textToolCallID`: an explicit JSON `id` is kept, otherwise a unique
`textcall_<name>_<unixnano>_<seq>` ID is synthesized (atomic counter,
so repeated calls cannot collide). Tests:
`TestDetectTextToolCallKeepsExplicitID` and
`TestDetectTextToolCallSynthesizesUniqueIDs` in
`pkg/agent/agent_test.go`. Still needs a shell: `go vet ./pkg/agent/...`
and `go test ./pkg/agent/... -count=1`.

## Compaction summary merge fix (2026-12-14, read-back verified, not compiled)

Both Go compaction paths inserted the compressed-history summary as a
new user message before the kept window. When that window started with
a user message — the normal case when it begins at a user turn — the
history sent onward had two user messages in a row, the same role
alternation break fixed for parallel tool results in `pkg/aiclient`.
`pkg/agent` `compactMessages` and `pkg/compaction` `Compact` now merge
the summary into that first kept user message as a leading text block
(the original message is not mutated) instead of adding a separate
message. Tests: `TestCompactMessagesMergesSummaryWithFollowingUser`
in `pkg/agent/compaction_test.go` and
`TestCompactMergesSummaryWithFollowingUser` in
`pkg/compaction/compaction_test.go`. Still needs a shell:
`go vet ./pkg/agent/... ./pkg/compaction/...` and
`go test ./pkg/agent/... ./pkg/compaction/... -count=1`.

## Google tool-schema type fix (2026-12-14, read-back verified, not compiled)

`pkg/aiclient` `streamGoogle` sent tool declaration schemas in the
lowercase JSON form: the parameters object was `"type": "object"` and
each property copied `p.Type` verbatim (`string`, `integer`, ... from
`pkg/agent` tool definitions). Google's Schema `Type` enum uses the
uppercase names (`OBJECT`, `STRING`, `INTEGER`, `BOOLEAN`, `NUMBER`,
`ARRAY`), so a Google request that carried any tool had an invalid
schema type at both levels. The Google path now converts through
`googleSchemaType` (lowercase JSON names plus `int`/`bool`/`float`
aliases map to the enum; unknown names are uppercased) and sends
`OBJECT` for the parameters object. OpenAI and Anthropic keep the
lowercase form. Test: `TestStreamGoogleSendsUppercaseSchemaTypes` in
`pkg/aiclient/aiclient_test.go` (`httptest`-only; asserts `OBJECT` plus
`STRING`/`INTEGER`/`BOOLEAN` properties). Still needs a shell:
`go vet ./pkg/aiclient/...` and `go test ./pkg/aiclient/... -count=1`.

## Trailing-slash base-URL fix (2026-12-14, read-back verified, not compiled)

`pkg/aiclient` built two provider endpoints by plain concatenation, so
a configured base URL ending in `/` (for example `http://host/v1/`)
produced `//chat/completions` (OpenAI-compatible) or `//messages`
(Anthropic), which many servers reject. The OpenAI path even carried
a guard for this that could never fire, because the endpoint it
checked already contained `/chat/completions` by construction. Both
paths now use `strings.TrimRight(c.baseURL, "/")` before appending,
matching the Google path, which already trimmed. Tests:
`TestStreamOpenAICompatibleTrimsTrailingSlashBaseURL` and
`TestStreamAnthropicTrimsTrailingSlashBaseURL` in
`pkg/aiclient/aiclient_test.go` (`httptest`-only, asserting the exact
request path). Still needs a shell: `go vet ./pkg/aiclient/...` and
`go test ./pkg/aiclient/... -count=1`.

## Flagged for a dedicated cycle: LSP client is not LSP-framed (2026-12-14, read-only)

`pkg/lspclient/client.go` speaks newline-delimited raw JSON over the
gopls pipes (`json.Encoder`/`json.Decoder`), but LSP requires
`Content-Length` header framing, an `initialize`/`initialized`
handshake before any request, and normally a `textDocument/didOpen`
before `definition`/`diagnostic` queries return results. Its 5s
deadline also cannot fire while `Decode` blocks, so a silent server
hangs the `lsp` tool forever. As written, the `lsp` tool cannot work
against a real gopls. Fixing this properly means a framed transport
plus handshake (and a fake-server test harness); it was flagged, not
half-fixed, this cycle. It should be the next Go cycle after the
shell returns, or a dedicated read-only-design cycle before it.

## LSP framing fix (2026-12-14, read-back verified, not compiled)

The flagged LSP defect above is now fixed, not only designed.
`pkg/lspclient/client.go` was rewritten from newline-delimited raw
JSON to real LSP transport: `Content-Length` framing in both
directions (`writeMessage`/`readMessage`, 16 MiB cap), a reader
goroutine feeding a channel so the 30s `responseTimeout` fires via
`select` instead of never firing behind a blocked `Decode`, calls
serialized under one mutex, notifications and server requests skipped
while waiting, and an `initialize`/`initialized` handshake on first
use. New `OpenDocument` sends `textDocument/didOpen` once per URI
(2 MiB cap, language from extension); `pkg/tools/lsp_tool.go` calls it
before `definition` and `diagnostics`. Fake-server tests in the new
`pkg/lspclient/client_test.go` cover framing, handshake order with a
skipped notification, silent-server timeout, and single didOpen.
Still needs a shell: `go vet ./pkg/lspclient/... ./pkg/tools/...` and
`go test ./pkg/lspclient/... ./pkg/tools/... -count=1`, plus a real
gopls smoke once available.

## Token-estimator tool-payload fix (2026-12-14, read-back verified, not compiled)

`pkg/ai` `EstimateTokenCount` counted only `Content.Text`, so a
history whose payload lives in tool-call arguments (a large
`write_file` content, a long `bash` command) or in thinking blocks
counted as near zero. Both compaction paths (`pkg/agent`
`maybeCompact` and `pkg/compaction` `ShouldCompact`) gate solely on
this estimator, so such histories never triggered compaction and
could grow past the provider context window. The estimator now also
counts thinking, tool name/ID, and the JSON-marshaled arguments, and
counts a flat allowance per image instead of its base64 length.
Tests in the new `pkg/ai/helpers_test.go`:
`TestEstimateTokenCountCountsText`,
`TestEstimateTokenCountCountsToolCallArguments`,
`TestEstimateTokenCountCountsThinking`, and
`TestEstimateTokenCountEmpty`. Still needs a shell:
`go vet ./pkg/ai/... ./pkg/agent/... ./pkg/compaction/...` and
`go test ./pkg/ai/... ./pkg/agent/... ./pkg/compaction/... -count=1`.

## Partial tool-call delta fix (2026-12-14, read-back verified, not compiled)

Both Go agent loops dropped streamed tool calls that never arrived
as `tool_call_complete`. The partial accumulator kept `Arguments` as
a string nobody ever wrote (delta arguments arrive as a decoded
map), matched fragments by empty ID in random map order, merged
partials only when a complete call already existed (so a delta-only
turn fell through as the final answer), and appended survivors in
map order. `partialTool` is now a package-level type holding the
arguments map; both delta handlers merge fragments by non-empty ID
(a no-ID fragment joins the single in-flight call), and the shared
`appendPartialToolCalls` helper runs before the pending check, in
stream index order, skipping completed and nameless calls and
copying arguments. Tests: `TestAppendPartialToolCallsPreservesOrderAndArguments`
and `TestAppendPartialToolCallsSkipsCompletedAndNameless` in
`pkg/agent/agent_test.go`. Still needs a shell: `go vet ./pkg/agent/...`
and `go test ./pkg/agent/... -count=1`.

## Plugin Register rollback fix (2026-12-14, read-back verified, not compiled)

`pkg/plugin` `Manager.Register` recorded the plugin before registering
its tools or calling `OnLoad`, so a tool failure or a failed `OnLoad`
returned an error but left the plugin in the map and any earlier tools
in the global registry, owned by nothing; a second `Register` with the
same name then silently overwrote the first, and a nil plugin or a nil
tool entry panicked instead of returning an error. `Register` now
rejects a nil/duplicate plugin, validates every tool (non-nil, named,
handler set, no duplicate or already-registered tool name) before any
mutation, rolls its tools back on a registration or `OnLoad` failure,
and records the plugin only after `OnLoad` succeeds. Tests in the new
`pkg/plugin/manager_test.go`: nil plugin, `OnLoad` rollback, invalid
tool leaving nothing behind, duplicate rejection keeping the first
plugin, and success followed by `Unload` removing the tool. Still
needs a shell: `go vet ./pkg/plugin/...` and
`go test ./pkg/plugin/... -count=1`.

## Completed-call empty-ID fix (2026-12-14, read-back verified, not compiled)

Both Go agent loops deduplicated `tool_call_complete` events by ID
without guarding the empty case, so when a provider omitted tool-call
IDs (the `pkg/aiclient` OpenAI-compatible accumulator emits an empty
ID when the provider never sent one) every parallel call after the
first matched `"" == ""` and was silently dropped; its tool never ran
and the turn continued with partial results. Both loops now go
through `appendCompletedToolCall` in `pkg/agent/agent.go`, which only
deduplicates on a non-empty ID (the same guard `appendPartialToolCalls`
already used). Tests: `TestAppendCompletedToolCallKeepsDistinctEmptyIDs`
and `TestAppendCompletedToolCallDedupesSameID` in
`pkg/agent/agent_test.go`. Still needs a shell: `go vet ./pkg/agent/...`
and `go test ./pkg/agent/... -count=1`.

## Tool-dispatch panic recovery fix (2026-12-14, read-back verified, not compiled)

Every Go tool execution funnels through two dispatch points, and neither recovered a handler panic: `pkg/toolregistry` `Registry.Call` (used by both `pkg/agent` loops) and `pkg/mcp` `Server.CallTool` (network-facing on `:9090`). Tool arguments are model-supplied, so one handler panic crashed the agent process (or dropped the MCP connection) instead of becoming the tool error the agent already records via `NewToolResultMessage`. Prior cycles fixed individual panic sites (regex compile, negative list limit); this closes the class at dispatch. Both now recover and return `tool <name> panicked: <value>` as an error. Tests: new `pkg/toolregistry/registry_test.go` (result, handler error, panic recovery with registry still usable, unknown tool) and `TestCallToolRecoversHandlerPanic` plus `TestServeHTTPToolsCallPanicReturnsRPCError` in `pkg/mcp/mcp_test.go`. Still needs a shell: `go vet ./pkg/toolregistry/... ./pkg/mcp/...` and `go test ./pkg/toolregistry/... ./pkg/mcp/... -count=1`.

## VFS aliasing + disk-read cap fix (2026-12-14, read-back verified, not compiled)

`pkg/agent/vfs.go` `VirtualFileSystem` stored the caller's `[]byte` without copying in `WriteFile` and returned its internal slice without copying in `ReadFile`, so either side mutating its slice corrupted the buffered file that `Flush` later writes to disk; the disk fallback also used unbounded `os.ReadFile`. No caller was found in `pkg/`, `cmd/`, or `internal/` (scoped search), so this is dead-but-exported code hardened in place, like the earlier `AutoCommit` fix. `WriteFile` and a buffered `ReadFile` now copy, and the disk fallback streams via `io.LimitReader` capped at 2 MiB (`MaxVFSFileBytes`, mirroring `pkg/tools`/`pkg/repomap`), erroring over the cap. Tests in the new `pkg/agent/vfs_test.go`: write-copy, read-copy, reused-handle re-store under the same name then mutate, oversized disk rejection, and small disk read plus `Flush`. Still needs a shell: `go vet ./pkg/agent/...` and `go test ./pkg/agent/... -count=1`.

## Session-ID path-traversal fix (2026-12-14, read-back verified, not compiled)

`pkg/sessionruntime` built every session file path as `filepath.Join(sessionsDir, id+".json")` with no validation of `id`. An ID such as `../escape` therefore made `Create`/`Fork` (via `saveSession` under `autoSave`) write a JSON file outside the sessions directory, and `Delete` remove `../victim.json` outside it — the same caller-supplied-path class capped in `pkg/tools`, missed here because the path is built from an ID, not passed as a path. A new `validSessionID` helper rejects empty, `.`/`..`, any `/`, `\` or `:` (the colon also blocks Windows drive-relative and alternate-data-stream names), and `NUL`; `Create`, `Fork` (new ID), and `Delete` return an `invalid session id` error for it, `saveSession` refuses to write it as defense in depth, and `loadSessions` skips on-disk names that fail it. Normal IDs (`ok-session_1`) still work. Tests: `TestCreateRejectsTraversalSessionID` (also asserts no `escape.json` appears beside the sessions dir) and `TestForkAndDeleteRejectTraversalSessionID` (asserts an outside `victim.json` is left untouched) in `pkg/sessionruntime/runtime_test.go`. Still needs a shell: `go vet ./pkg/sessionruntime/...` and `go test ./pkg/sessionruntime/... -count=1`.

## Truncate/compaction non-positive-keep panic fix (2026-12-14, read-back verified, not compiled)

`pkg/sessionruntime` `Truncate` on a non-empty session panicked for `keep <= 0`: it clamped a negative keep to 0, computed `keepStart = len(messages)`, then indexed `messages[keepStart]` in the tool-result walk-back. The existing empty-session test could not catch it because it returns before that line. `Truncate` now keeps only the first (system) message for `keep <= 0` and guards the walk-back with `keepStart < len(messages)`. The same bounds class in `pkg/compaction` `Compact` is fixed: a directly constructed `Compactor` with `KeepRecent <= 0` (bypassing `New`) clamped to 0 and guards the same index. Tests: `TestTruncateZeroAndNegativeKeepOnNonEmptyDoesNotPanic` in `pkg/sessionruntime/runtime_test.go` and `TestCompactNonPositiveKeepRecentDoesNotPanic` in `pkg/compaction/compaction_test.go`. Still needs a shell: `go vet ./pkg/sessionruntime/... ./pkg/compaction/...` and `go test ./pkg/sessionruntime/... ./pkg/compaction/... -count=1`.

## MCP adapter status descriptor-leak fix (2026-12-14, read-back verified, not compiled)

`pkg/adapters` `MCPAdapter.status` called `loadConfig` on every
`Status` call; that helper opened `.mcp.json` and returned the
`*os.File` only so the caller could check it was non-nil, and no
caller ever closed it. Every status check therefore leaked one file
descriptor when a config file existed (and on Windows left the
config file undeletable while the handle lived). `loadConfig` is
gone: `hasConfig` now stats the path, returns false for a directory,
and `status` computes it before taking the lock. Tests in
`pkg/adapters/adapters_test.go`:
`TestMCPAdapterStatusReportsConfigPresence` (absent, present, and
directory cases) and `TestMCPAdapterStatusDoesNotLeakConfigFile`
(50 status calls, then the file must be removable). Still needs a
shell: `go vet ./pkg/adapters/...` and
`go test ./pkg/adapters/... -count=1`.

## Session message-aliasing fix (2026-12-14, read-back verified, not compiled)

`pkg/sessionruntime` stored caller-owned message state by reference:
`AppendMessage` appended the caller's `ai.Message` as-is (its `Content`
slice and tool-call `Arguments` maps stayed shared with the caller),
`Fork` copied only the message slice header (`copy` of `[]ai.Message`,
so every `Content` slice and argument map stayed shared with the
source session), and `Search` returned messages sharing the same
slices. Mutating any of those handles — a caller editing its message
after appending, or code editing a fork — silently rewrote stored
history in the other session, the same aliasing class fixed earlier
in `pkg/agent/vfs.go`. `AppendMessage` now stores `cloneMessage(msg)`,
`Fork` uses `cloneMessages`, and `Search` returns `cloneMessage`
copies; the helper copies the `Content` slice and each `Arguments`
map (nested argument values stay shared, matching the JSON-like
argument shape). `Get`/`List` still return the live session pointer,
as the existing tests use them. Tests in
`pkg/sessionruntime/runtime_test.go`: `TestAppendMessageCopiesCallerMessage`,
`TestForkDeepCopiesMessages` (including a fork-of-a-fork chain where
the newest copy is mutated and the intermediate fork is unchanged),
and `TestSearchReturnsCopies`. Still needs a shell:
`go vet ./pkg/sessionruntime/...` and
`go test ./pkg/sessionruntime/... -count=1`.

## Skill-repository nil-panic + aliasing fix (2026-12-15, read-back verified, not compiled)

`pkg/skill` `Repository.Register` dereferenced its argument with no
nil check, so `Register(nil)` panicked instead of returning an error
(the same guard `pkg/plugin.Register`, `pkg/scheduler.AddJob`, and
`pkg/toolregistry.Register` already have). It also stored the
caller's `*Skill` by reference, and `Lookup`/`List` returned those
live pointers, so any caller could rewrite stored skills (name,
code, usage count) without the repository lock — the same aliasing
class fixed in `pkg/agent/vfs.go` and `pkg/sessionruntime`. No caller
of `Repository` was found in `pkg/`, `cmd/`, or `internal/` (scoped
search), so this is dead-but-exported code hardened in place.
`Register` now returns an error for a nil skill or empty name (its
signature changed to match the sibling registries; no in-repo caller
used the old form), stores a copy, and `Lookup`/`List` return copies;
`List` is now sorted by name instead of map order. Tests in the new
`pkg/skill/skill_test.go`: nil/empty rejection, register-copy,
lookup/list copies including a reused lookup handle re-registered
under its own name then mutated, and missing lookup. Still needs a
shell: `go vet ./pkg/skill/...` and `go test ./pkg/skill/... -count=1`.

## Tool-registry aliasing fix (2026-12-14, read-back verified, not compiled)

`pkg/toolregistry` `Registry` stored the caller's `*Tool` by
reference in `Register` and returned those live pointers from `Get`
and `List`, so any holder could rewrite a stored tool — swapping its
handler or editing the nested parameter schema that
`pkg/agent` `buildToolDefinitionsFromTools` sends to providers —
without the registry lock. This is the same aliasing class fixed in
`pkg/agent/vfs.go`, `pkg/sessionruntime`, and `pkg/skill`, missed
here because the registry is the dispatch hub for every Go tool.
`Register` now stores a `cloneTool` copy (the `Parameters` map and
its nested `map[string]string` / `map[string]any` values are cloned
recursively, preserving their concrete types so the schema converter
still reads them), and `Get`/`List` return copies. Overwrite-on-
re-register semantics are unchanged. Tests in
`pkg/toolregistry/registry_test.go`: `TestRegisterCopiesCallerTool`
(caller mutation of description, nested schema, and handler after
registration; `Call` still runs the original handler),
`TestGetAndListReturnCopies`, and
`TestReusedHandleRestoredUnderSameNameStaysIsolated` (a fetched
handle re-registered under its own name, then mutated). Still needs
a shell: `go vet ./pkg/toolregistry/...` and
`go test ./pkg/toolregistry/... -count=1`.

## SQL rows.Err() fix (2026-12-15, read-back verified, not compiled)

Every SQL row loop in the Go tree dropped the iteration error: none of the four `for rows.Next()` loops checked `rows.Err()` (scoped search for `rows.Err()` in `pkg/` returned zero matches), so a mid-iteration failure (connection loss, driver error) returned the partial slice with a nil error — the silent-partial-success class fixed earlier for provider streams. All four loops are in `pkg/memory`: `sqliteDB.loadMessages`, `GraphStore.Query` (both patterns), and the edge scan inside `GraphStore.FindRelated`. Each now returns `rows.Err()` after its loop; `FindRelated` captures it before closing the rows. `loadMessages` keeps no count cap: it is full session history by contract, and its only in-repo caller chain is the dead-but-exported `Store.LoadMessages`. Tests: new `pkg/memory/sqlite_store_test.go` `TestLoadMessagesRoundTrip` (save/load order plus empty session) and `TestGraphQueryCorruptPayloadReturnsError` in `pkg/memory/graph_test.go` (corrupt stored payload errors from both `Query` and `FindRelated` instead of returning partial results). The `rows.Err()` branch itself has no deterministic hermetic trigger with the SQLite driver and is verified by reading. Still needs a shell: `go vet ./pkg/memory/...` and `go test ./pkg/memory/... -count=1`.

## Scheduler job-aliasing fix (2026-12-15, read-back verified, not compiled)

`pkg/scheduler` stored and returned caller-owned jobs by reference: `AddJob` saved the caller's `*Job` and mutated it in place (`NextRun`/`Interval`/`OneShot`/`Paused`), and `ListJobs` returned the live stored pointers, so any holder could rewrite a stored job (pause flag, next run, handler) without the scheduler lock and race `tickJobs`/`executeJob` — the same aliasing class fixed in `pkg/agent/vfs.go`, `pkg/sessionruntime`, `pkg/skill`, and `pkg/toolregistry`, missed here because the scheduler map is the dispatch state. `AddJob` now stores a `cloneJob` copy (schedule fields set on the copy, `running` reset), and `ListJobs` returns copies sorted by name; `Job` carries no slices or maps, so a shallow copy (handler func value shared) fully isolates the state. Tests in `pkg/scheduler/scheduler_test.go`: `TestAddJobCopiesCallerJob`, `TestListJobsReturnsCopies`, and `TestReusedListHandleReRegisteredStaysIsolated` (a fetched handle re-registered under its own name, then mutated). Still needs a shell: `go vet ./pkg/scheduler/...` and `go test ./pkg/scheduler/... -count=1`.

## Model-registry EnvVars aliasing fix (2026-12-15, read-back verified, not compiled)

`pkg/modelregistry` stored and returned provider info by struct value, but `ProviderInfo.EnvVars` is a slice, so the stored names were shared both ways: `RegisterProvider` kept the caller's slice, and `GetProviderInfo`/`GetAllProviders` (hence `GetAvailableProviders`) returned structs sharing it, so any holder could rewrite a stored provider's env-var names without the registry lock and redirect `HasAPIKey`/`GetAPIKey` to a different variable — the same aliasing class fixed in `pkg/agent/vfs.go`, `pkg/sessionruntime`, `pkg/skill`, `pkg/toolregistry`, and `pkg/scheduler`, missed here because the sharing is via a nested slice in a value type. `RegisterProvider` now stores `cloneProviderInfo`, and `GetProviderInfo`/`GetAllProviders` return clones. `ai.ModelInfo` carries no slices or maps, so the existing `GetAllModels` slice copy already isolates models and was left alone. Tests in the new `pkg/modelregistry/registry_test.go`: `TestRegisterProviderCopiesCallerEnvVars`, `TestGetProviderInfoReturnsCopy`, `TestGetAllProvidersReturnsCopies`, `TestReusedHandleReRegisteredStaysIsolated` (a fetched handle re-registered under its own name, then mutated), and `TestGetProviderInfoMissing`. Still needs a shell: `go vet ./pkg/modelregistry/...` and `go test ./pkg/modelregistry/... -count=1`.

## Compaction UTF-8 truncation fix (2026-12-15, read-back verified, not compiled)

Both Go compaction summaries truncated message text with a plain byte slice (`text[:300]` in `pkg/compaction`, `content[:200]` in `pkg/agent` `compactMessages`), so a multi-byte rune straddling the limit was split and the summary carried invalid UTF-8, which JSON encoding replaces and providers corrupt. Both now use the shared `ai.TruncateText` helper in `pkg/ai/helpers.go`, which cuts on a rune boundary and adds the ellipsis. Tests: `TestTruncateTextShortTextUnchanged` and `TestTruncateTextCutsOnRuneBoundary` in `pkg/ai/helpers_test.go`, `TestSummarizeMessagesKeepsValidUTF8` in `pkg/compaction/compaction_test.go`, and `TestCompactMessagesKeepsValidUTF8` in `pkg/agent/compaction_test.go` (each crosses the limit inside a 4-byte emoji). Still needs a shell: `go vet ./pkg/ai/... ./pkg/agent/... ./pkg/compaction/...` and `go test ./pkg/ai/... ./pkg/agent/... ./pkg/compaction/... -count=1`.

## Plugin-manager aliasing fix (2026-12-15, read-back verified, not compiled)

`pkg/plugin` `Manager.Register` stored the caller's `*Plugin` by reference and `Get`/`List` returned those live pointers, so any holder could rewrite a stored plugin — renaming it away from its map key, renaming its tools so `Unload` removed the wrong names and leaked the registered ones, or swapping its hooks — without the manager lock. The same aliasing class was fixed earlier in `pkg/agent/vfs.go`, `pkg/sessionruntime`, `pkg/skill`, `pkg/toolregistry`, `pkg/scheduler`, and `pkg/modelregistry`, missed here because the manager map is the plugin dispatch state. `Register` now stores a `clonePlugin` copy (Tools slice, tool entries, and top-level Parameters maps copied; handler and hook func values shared), and `Get`/`List` return copies, with `List` sorted by name. Tests in `pkg/plugin/manager_test.go`: `TestRegisterCopiesCallerPlugin` (caller rename, then `Unload` still removes the tool under its registered name), `TestGetAndListReturnCopies`, and `TestReusedHandleReRegisteredStaysIsolated` (a fetched handle re-registered under its own name in a second manager, then mutated). The duplicate-registration test now asserts the copy by name instead of pointer identity. Still needs a shell: `go vet ./pkg/plugin/...` and `go test ./pkg/plugin/... -count=1`.

## Duplicate tool-start fix (2026-12-14, read-back verified, not compiled)

`pkg/agent` `handleMessageStreamImpl` emitted `EventToolStart` twice for a streamed tool call: once when the first `tool_call_delta` created the partial, and again unconditionally in the execution loop (whose comment said "if not already emitted" but tracked nothing). The only consumer, `internal/tui/model.go`, adds one transcript line per start, so every delta-announced call showed two tool-start lines. Both emission sites now go through `shouldEmitToolStart(emitted, id)` in `pkg/agent/agent.go`, which records non-empty IDs per turn and suppresses the repeat; empty-ID calls always emit because `pkg/aiclient` only announces delta calls that carry an ID, so an empty-ID execution event is not a repeat. Tests: `TestShouldEmitToolStartOnlyOncePerID` and `TestShouldEmitToolStartEmptyIDAlwaysEmits` in `pkg/agent/agent_test.go`. Still needs a shell: `go vet ./pkg/agent/...` and `go test ./pkg/agent/... -count=1`.

## MCP definition aliasing fix (2026-12-15, read-back verified, not compiled)

`pkg/mcp` `Server.RegisterToolWithDefinition` stored the caller's `ToolDefinition` as-is and `ListTools` returned those values, but `Parameters` is an `interface{}` holding a map or slice, so either handle could rewrite the stored schema — served to network clients via `tools/list` on `:9090` — without the server lock. This is the same aliasing class fixed in `pkg/toolregistry`, `pkg/skill`, `pkg/scheduler`, `pkg/modelregistry`, and `pkg/plugin`, missed here because the sharing is via a nested value behind an interface. `RegisterToolWithDefinition` now stores `cloneDefinition`, `ListTools` returns clones sorted by name (it previously used map order), and the clone deep-copies `map[string]interface{}`, `map[string]string`, slices, and byte slices. Tests in `pkg/mcp/mcp_test.go`: `TestRegisterToolWithDefinitionCopiesCallerParameters`, `TestListToolsReturnsCopies`, `TestListToolsSortedByName`, and `TestReusedListHandleReRegisteredStaysIsolated` (a fetched handle re-registered under its own name, then mutated). Still needs a shell: `go vet ./pkg/mcp/...` and `go test ./pkg/mcp/... -count=1`.

## Compat Summary recursive-lock fix (2026-12-15, read-back verified, not compiled)

`pkg/compat` `Catalog.Summary` held its `RWMutex` read lock while calling `Sources`, `ContractsBySource`, and `Count`, each of which takes the same read lock again. Go forbids recursive read locking: once a writer (`Register`) is queued, a recursive reader can deadlock against that writer, so a catalog summarized while another goroutine registers can hang. `Summary` now holds one read lock and uses the new `sourcesLocked`, `contractsBySourceLocked`, and `countLocked` helpers, and the public methods wrap those same helpers. Tests in the new `pkg/compat/compat_test.go`: summary content, register-copy, lookup-copy including a reused lookup handle re-registered under its own name, and `TestSummaryConcurrentWithRegister` (concurrent `Register` plus a `Summary` loop). Still needs a shell: `go vet ./pkg/compat/...` and `go test ./pkg/compat/... -count=1`.

## Recursive-glob fix (2026-12-15, read-back verified, not compiled)

`pkg/tools` advertised recursive globs that could never match: `find_files` described its pattern as supporting `**/*.ts` and `src/**/*.py`, and `search_content` accepted a `glob` filter, but both matched with `filepath.Match`, which treats `**` as two ordinary wildcards and uses the OS separator — so a separator pattern matched no nested file, and on Windows matched nothing with `/` in it at all. Both handlers now use `matchesGlobFilter` in `pkg/tools/search_tools.go`: a separator-free pattern still matches the base name at any depth, and a separator pattern matches the slash-normalized relative path segment by segment with `**` consuming zero or more segments. Tests in `pkg/tools/search_tools_test.go`: `TestMatchesGlobFilterRecursivePatterns` (root, nested, anchored, Windows-separator, and bad-pattern cases), `TestFindFilesRecursiveGlob`, and `TestSearchContentRecursiveGlobFilter`. Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Repomap walk-error + AST path-escape fix (2026-12-15, read-back verified, not compiled)

`pkg/repomap.Generate` ignored the `filepath.Walk` result and its
walk function returned nil on every error, so a missing or unreadable
base directory produced an empty map with a nil error — silent empty
success, the same class fixed for SQL `rows.Err()` and provider
streams. Its caller `pkg/orchestration.BuildPlan` then marked the
empty map as included. `Generate` now returns the root walk failure
wrapped as `walking base dir`, while per-entry failures still skip
that entry as before. In the same package, `GenerateASTMap` joined
caller-supplied relative paths without a containment check, so
`../outside.go` read and summarized a file outside the base
directory; escaping paths are now skipped (empty base dir defaults
to `.`). Symlinked directories are not followed by `filepath.Walk`
and stay out of scope. Tests in `pkg/repomap/ast_map_test.go`:
`TestGenerateMissingBaseDirReturnsError` and
`TestGenerateASTMapSkipsEscapingPath` (outside declaration absent,
inside file still mapped). Still needs a shell:
`go vet ./pkg/repomap/...` and `go test ./pkg/repomap/... -count=1`.

## Session-runtime return-aliasing fix (2026-12-15, read-back verified, not compiled)

`pkg/sessionruntime` was the last store in the aliasing sweep that still returned live pointers: `Create` and `Fork` returned the stored `*Session`, and `Get`/`List` returned the same pointers, so any holder could rewrite stored messages or metadata without the runtime lock — the same class fixed in `pkg/agent/vfs.go`, `pkg/skill`, `pkg/toolregistry`, `pkg/scheduler`, `pkg/modelregistry`, `pkg/plugin`, and `pkg/mcp`. No caller outside `pkg/sessionruntime` was found in `pkg/`, `cmd/`, or `internal/` (scoped search), so this is dead-but-exported code hardened in place. `Create`/`Fork`/`Get`/`List` now return `cloneSession` copies (messages via the existing `cloneMessages`, plus the `Metadata` map). Tests in `pkg/sessionruntime/runtime_test.go`: `TestForkDeepCopiesMessages` updated (its second half encoded the old live-return semantics; a returned fork mutation must now leave the stored fork unchanged), plus new `TestCreateGetAndListReturnCopies` (create/get/list copies, and a mutated Get handle does not affect a later Fork). Still needs a shell: `go vet ./pkg/sessionruntime/...` and `go test ./pkg/sessionruntime/... -count=1`.

## Planner TaskType fix (2026-12-15, read-back verified, not compiled)

`pkg/orchestration` `BuildPlan` stored the provider route reason in
`PlanResult.TaskType` (`TaskType: route.Reason`) and derived steps from
that reason string, so the JSON field, `FormatPlan`'s "Task Type:" line,
and any caller reading the plan saw prose such as "fast and
cost-effective for code" where a task type belonged, and step selection
broke silently if a route reason was ever reworded. `BuildPlan` now
normalizes the request task type the same way `SelectProvider` does
(empty or unknown becomes `coding`), stores that value in
`PlanResult.TaskType`, and `deriveSteps` switches on the task type
itself. Tests in the new `pkg/orchestration/planner_test.go` cover the
reason not leaking into `TaskType`, normalization (empty, unknown,
analysis, chat), and per-type step derivation. The only caller,
`cmd/hermes` foundation mode, prints via `FormatPlan` and benefits
directly. Still needs a shell: `go vet ./pkg/orchestration/...` and
`go test ./pkg/orchestration/... -count=1`.

## Search/find walk root-error fix (2026-12-15, read-back verified, not compiled)

`pkg/tools` `searchContentHandler` and `findFilesHandler` both swallowed every `filepath.Walk` error, including the root: a missing or unreadable search directory therefore returned `count: 0` with a nil error, so a model that typo'd a path saw a successful empty search instead of a failure — the same silent-empty-success class fixed in `pkg/repomap.Generate`. Both walk functions now return the error when the failing path is the cleaned search root, while per-entry failures below the root still skip that entry as before. Tests in `pkg/tools/search_tools_test.go`: `TestSearchContentMissingPathReturnsError` and `TestFindFilesMissingPathReturnsError`. Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Dashboard false-ready fix (2026-12-15, read-back verified, not compiled)

`cmd/hermes` dashboard mode probed the dashboard with bare `http.Get` (no timeout, so a listener that accepts but never responds hangs the launcher) and, after 60 failed probes, still printed `dashboard ready` and opened the browser — silent false success in the live launcher path. Probes now go through `dashboardProbeClient` (2s timeout) via `dashboardReadyAt`, and `waitForDashboard` returns whether readiness was ever reached; `main` now `log.Fatalf`s instead of claiming ready when it was not. Tests in the new `cmd/hermes/main_test.go` (`httptest`-only): ready on 200, not ready on 500/closed, wait succeeds after retries, wait returns false when never ready. Still needs a shell: `go vet ./cmd/hermes/...` and `go test ./cmd/hermes/... -count=1`.

## Memory-store false-persistence fix (2026-12-15, read-back verified, not compiled)

`pkg/memory` `Store.SaveMessage` returned `nil` when its SQLite backend had failed to initialize (`NewStore` ignores that failure), so a dropped write looked persisted; `LoadMessages` returned `nil, nil` in the same case, indistinguishable from an empty session — the silent-false-success class fixed earlier for provider streams, SQL `rows.Err()`, and repo/search walks. Scoped search found no caller of either method in `pkg/`, `cmd/`, or `internal/` outside the definition. Both now return the new sentinel `ErrNoPersistenceBackend`; the backend-present path is unchanged. Tests in the new `pkg/memory/memory_test.go`: `TestSaveAndLoadWithoutBackendReturnError` (both methods, `errors.Is`) and `TestSaveAndLoadWithBackendRoundTrip` (real SQLite in a temp home, plus empty-session still `nil` error). Still needs a shell: `go vet ./pkg/memory/...` and `go test ./pkg/memory/... -count=1`.

## Diff-block empty-search fix (2026-12-15, read-back verified, not compiled)

`pkg/agent` `ApplyDiffBlock` treated an empty search block as an exact match, because `strings.Contains(content, "")` is always true, and then inserted the replacement at the start of the file and returned success. A whitespace-only search had the same silent-corruption shape when that whitespace occurred in the content. It now rejects any search block whose trimmed form is empty before matching. No caller was found in `pkg/`, `cmd/`, or `internal/` outside its tests (scoped search), so this is dead-but-exported code hardened in place. Test: `TestApplyDiffBlockRejectsEmptySearch` in `pkg/agent/patch_test.go` covers empty, spaces-only, and mixed-whitespace searches and asserts no result is returned. Still needs a shell: `go vet ./pkg/agent/...` and `go test ./pkg/agent/... -count=1`.

## Web-search invalid-JSON fix (2026-12-15, read-back verified, not compiled)

`pkg/tools` `webSearchHandler` ignored the `json.Unmarshal` error on the DuckDuckGo response, so a non-JSON body (for example an HTML error page served with 200) returned an empty `WebSearchResult` with a nil error — a broken search looked like a search that found nothing, the silent-empty-success class fixed earlier for provider streams, `pkg/repomap.Generate`, and the search tools. Parsing is now in `parseWebSearchResults`, which returns `parsing search response: ...` on invalid JSON; a valid empty response (`{}`) still returns no results and no error. Tests in `pkg/tools/web_tool_test.go`: `TestParseWebSearchResultsRejectsInvalidJSON`, `TestParseWebSearchResultsParsesAbstractAndTopics`, and `TestParseWebSearchResultsValidEmptyIsNotError`. Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Session-runtime false-persistence fix (2026-12-15, read-back verified, not compiled)

`pkg/sessionruntime` `saveSession` discarded every failure: a nil or invalid session, a marshal error, and the `os.WriteFile` result all returned silently, and `Delete` ignored its `os.Remove` result. With `autoSave` on, `Create`, `AppendMessage`, `Truncate`, and `Fork` therefore reported success for writes that never reached disk, and a failed `Delete` removed the session from memory while its file stayed behind to resurrect on the next `NewRuntime` — the same silent-false-success class fixed in `pkg/memory`. `saveSession` now returns a wrapped error; each caller rolls back its in-memory change (create/fork record removed, appended message popped, truncation restored) and returns that error, and `Delete` returns the removal error and keeps the session unless the file is already gone. Tests in `pkg/sessionruntime/runtime_test.go`: `TestCreateSaveFailureReturnsErrorAndLeavesNoSession` (sessions dir is a regular file), `TestAppendMessageSaveFailureRollsBack` (dir replaced by a file after create), and `TestDeleteRemoveFailureKeepsSession` (session path is a non-empty directory). Still needs a shell: `go vet ./pkg/sessionruntime/...` and `go test ./pkg/sessionruntime/... -count=1`.

## Gateway start rollback fix (2026-12-15, read-back verified, not compiled)

`pkg/gateway` `Gateway.Start` returned on the first platform that
failed to start and left every platform started before it running;
the launcher's gateway path (`cmd/hermes`) then only logged the
warning and kept waiting, so a partial start stayed up until
shutdown. `Start` now tracks the platforms it started and stops
them in reverse order before returning the error, so a failed
`Start` leaves nothing running. Tests in the new
`pkg/gateway/gateway_test.go`: rollback in reverse order with the
platform after the failure never touched, success stops nothing,
and a first-platform failure stops nothing. Still needs a shell:
`go vet ./pkg/gateway/...` and `go test ./pkg/gateway/... -count=1`.

## Agent REPL long-line fix (2026-12-15, read-back verified, not compiled)

`cmd/hermes` agent mode read stdin with a default `bufio.Scanner` (64 KiB token limit) and never checked `Scanner.Err()`, so a pasted prompt over 64 KiB made `Scan` return false and the REPL exited silently, as if EOF. It now uses `newStdinScanner` with a 1 MiB cap (matching the `pkg/aiclient` SSE scanners) and prints `input error: ...` when the scanner fails. Tests in `cmd/hermes/main_test.go`: `TestNewStdinScannerReadsLongLine` (100 KiB line) and `TestNewStdinScannerReportsTooLongLine` (over-cap line fails with a non-nil error). Still needs a shell: `go vet ./cmd/hermes/...` and `go test ./cmd/hermes/... -count=1`.

## Session Fork partial-result fix (2026-12-15, read-back verified, not compiled)

`pkg/sessionruntime.Runtime.Fork` only repaired a fork that ended
exactly on an assistant tool call. A fork cut after some but not all
parallel tool results — or a source that itself ends with a partial
set — kept the call with a missing result, which OpenAI, Anthropic,
and Google reject on the next request. `Fork` now finds the call
governing any trailing result run, extends over every consecutive
result in the source, and drops the call with its partial results
when the source has no complete set; trailing results with no call
in the prefix are dropped as orphans. Tests in
`pkg/sessionruntime/runtime_test.go`:
`TestForkExtendsPastPartialToolResults` and
`TestForkDropsCallWithOnlyPartialResultsInSource`. Still needs a
shell: `go vet ./pkg/sessionruntime/...` and
`go test ./pkg/sessionruntime/... -count=1`.

## Gateway Stop lifecycle fix (2026-12-15, read-back verified, not compiled)

`pkg/gateway` `Gateway.Stop` stopped every platform in the list regardless of whether `Start` had run, so a `Stop` before `Start` stopped never-started platforms, a `Stop` after a failed `Start` stopped the already rolled-back platforms a second time (and the failing and never-started ones), and a repeated `Stop` stopped everything again; a second `Start` also re-started running platforms. `Start` now records the platforms it started in `Gateway.started` only on success (rollback leaves it empty), returns without re-starting when already started, and `Stop` stops only the recorded platforms and clears the record. Tests in `pkg/gateway/gateway_test.go`: `TestStopBeforeStartStopsNothing`, `TestStopAfterFailedStartDoesNotStopAgain`, `TestStopAfterSuccessStopsEachOnceAndSecondStopIsNoOp`, and `TestSecondStartDoesNotRestartPlatforms` (the fake platform now counts stops). Still needs a shell: `go vet ./pkg/gateway/...` and `go test ./pkg/gateway/... -count=1`.

## Provider cost-preference fix (2026-12-15, read-back verified, not compiled)

`pkg/adapters` `SelectProvider` only honored `CostPreference == "budget"` and otherwise returned `candidates[0]`, so a `quality` request for coding silently got the budget route (`openai/gpt-4o-mini`) instead of the quality route (`anthropic/claude-sonnet-4-20250514`) — the caller's stated preference, passed through from `pkg/orchestration.BuildPlan` (`PlanRequest.Cost`), had no effect. It now matches any non-empty preference case-insensitively (trimmed) against each route's `Cost`, falling back to the first route when no route matches (for example `quality` for chat, which has no quality route) or when no preference is set. Tests in `pkg/adapters/adapters_test.go`: `TestSelectProviderHonorsQualityPreference` and `TestSelectProviderHonorsBudgetAndFallbacks` (budget with surrounding space/case, chat quality fallback, and no-preference first route). Still needs a shell: `go vet ./pkg/adapters/...` and `go test ./pkg/adapters/... -count=1`.

## Task-type normalization fix (2026-12-15, read-back verified, not compiled)

`pkg/adapters` `SelectProvider` normalized `CostPreference` (trimmed, lowercased) but not `TaskType`, and `pkg/orchestration` `BuildPlan` trimmed `TaskType` without lowercasing it, so `" Analysis "`, `"ANALYSIS"`, or `"CHAT"` silently fell back to the coding routes and coding steps instead of the requested task type. Both now normalize with `strings.ToLower(strings.TrimSpace(...))` (empty still defaults to `coding`, unknown still falls back to `coding`), and `BuildPlan` passes its normalized value to `SelectProvider` so the reported type, the steps, and the route agree. Tests: `TestSelectProviderNormalizesTaskTypeCaseAndSpace` in `pkg/adapters/adapters_test.go`, plus spaced/uppercase cases in `TestBuildPlanNormalizesTaskType` and `TestBuildPlanNormalizedTaskTypeRoutesAsAnalysis` (budget analysis route is google, with the synthesis step) in `pkg/orchestration/planner_test.go`. Still needs a shell: `go vet ./pkg/adapters/... ./pkg/orchestration/...` and `go test ./pkg/adapters/... ./pkg/orchestration/... -count=1`.

## MCP registration/params fix (2026-12-15, read-back verified, not compiled)

`pkg/mcp` had two linked contract defects. `Server.RegisterTool`
recorded only the handler, while `ListTools` serves only the separate
`definitions` map, so a tool registered through the plain API was
callable via `tools/call` but never appeared in `tools/list` — MCP
clients discover before they call, so such a tool was undiscoverable.
`RegisterTool` now records a bare `ToolDefinition{Name: name}` when
none exists and keeps an existing definition. In the same file,
`ServeHTTP` `tools/call` ignored the `json.Unmarshal` error on
`params`, so a wrong-typed or missing name (or a non-object `params`)
fell through to `CallTool("")` and reported a misleading
`tool not found` instead of a bad-params error; it now returns
JSON-RPC `-32602 Invalid params` and never calls the handler. Tests
in `pkg/mcp/mcp_test.go`: `TestRegisterToolIsListed` (plain tool is
listed, existing definition is not erased) and
`TestServeHTTPToolsCallRejectsInvalidParams` (`httptest`-only:
wrong-typed name, missing name, and non-object params each yield
Invalid params, no `tool not found`, handler not called). Still
needs a shell: `go vet ./pkg/mcp/...` and
`go test ./pkg/mcp/... -count=1`.

## TUI command-registry aliasing fix (2026-12-15, read-back verified, not compiled)

`internal/tui` `CommandRegistry` is a global store that the earlier aliasing sweep missed because it lives outside `pkg/`. `FilterCommands("")` returned that slice directly, so a caller could rewrite a stored command's name, description, or handler for every later lookup; filtered results and `FindCommand` results were struct copies that still shared the `Aliases` slice, so mutating a returned alias rewrote the registry entry that alias lookup depends on — the same class fixed in `pkg/toolregistry`, `pkg/skill`, `pkg/scheduler`, `pkg/modelregistry`, `pkg/plugin`, `pkg/mcp`, and `pkg/sessionruntime`. `FindCommand` and `FilterCommands` now return `cloneCommandDef` copies (Aliases cloned; Handler func values shared, as in the sibling clones). Tests in the new `internal/tui/commands_test.go`: `TestFindCommandReturnsCopy` (name/alias mutation, `/HELP` and `?` lookups), `TestFindCommandMissingReturnsNil`, `TestFilterCommandsEmptyReturnsCopies`, and `TestFilterCommandsFilteredReturnsCopies` (including a reused `cls` alias lookup after mutation). Still needs a shell: `go vet ./internal/tui/...` and `go test ./internal/tui/... -count=1`.

## Bash cross-platform shell fix (2026-12-15, read-back verified, not compiled)

`pkg/tools` `bashHandler` hardcoded `cmd /c` in both the foreground
and background paths, so on Linux and macOS — platforms Hermes
supports — the `bash` tool could only fail to start (`cmd` does not
exist), returning `BashResult{ExitCode: -1}` with empty output and a
nil error. It also accepted an empty or whitespace-only command as a
successful no-op run. Both paths now go through
`shellCommand`/`shellCommandFor` (`cmd /c` on Windows, `sh -c`
elsewhere), and an empty command is rejected before any process
starts. Windows behavior is unchanged. Tests in
`pkg/tools/bash_tool_test.go`: `TestShellCommandForPlatform`
(windows, linux, darwin, freebsd, empty GOOS, plus the live helper)
and `TestBashHandlerRejectsEmptyCommand`. Still needs a shell:
`go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Scheduler restart-after-cancel fix (2026-12-15, read-back verified, not compiled)

`pkg/scheduler` `runLoop` returned on context cancellation without
clearing `Scheduler.running`, so every later `Start` saw the flag set
and refused to restart: one cancelled context permanently killed the
scheduler for the process. It also read `s.stopCh` in its select
without the lock while `Start` replaced that channel, a data race.
`Start` now captures the channel it created and passes it to
`runLoop`; the loop selects on that captured channel and, on exit,
clears `running` only if its channel is still the current one, so a
stopped-and-replaced loop cannot clear its successor's flag. Tests
in `pkg/scheduler/scheduler_test.go`:
`TestSchedulerRestartsAfterContextCancel` (cancel, flag clears,
restart runs the job) and `TestSchedulerRestartAfterStopRunsAgain`
(Stop/Start cycle runs again and the replaced loop does not clear
the new flag). Still needs a shell: `go vet ./pkg/scheduler/...`
and `go test ./pkg/scheduler/... -count=1` (ideally also `-race`).

## Browser-opener platform fix (2026-12-15, read-back verified, not compiled)

`cmd/hermes` `openBrowser` chose its opener from the `OS` environment
variable and used `xdg-open` for everything else, discarding the
`Start` error. On macOS there is no `xdg-open` (the opener is `open`)
and `OS` is usually unset, so dashboard mode printed ready and then
silently never opened the browser; the same fallback could fire on
Windows when `OS` was unset. It now switches on `runtime.GOOS` via
`browserCommandFor` (`rundll32` on Windows, `open` on darwin,
`xdg-open` otherwise; Windows behavior unchanged) and logs a failure
with the URL instead of discarding it. Test:
`TestBrowserCommandForPlatform` in `cmd/hermes/main_test.go`. Still
needs a shell: `go vet ./cmd/hermes/...` and
`go test ./cmd/hermes/... -count=1`.

## TUI bare-q quit fix (2026-12-15, read-back verified, not compiled)

`internal/tui` `Model.Update` treated a bare `q` keystroke as quit (`case "ctrl+c", "q"`) before the prompt input saw it, so any prompt containing the letter q — starting with `q` or later, e.g. `qu` — quit the TUI instead of typing. Quitting now requires Ctrl-C, and `/quit` (alias `/q`) remains available through the slash palette; the footer text matches. Tests in the new `internal/tui/model_test.go`: `TestTypingQDoesNotQuit` (q then u type through as `qu`, no quit) and `TestCtrlCStillQuits`. Still needs a shell: `go vet ./internal/tui/...` and `go test ./internal/tui/... -count=1`.

## Launcher Python/root gating fix (2026-12-15, read-back verified, not compiled)

`cmd/hermes` `main` resolved the project root and Python interpreter
unconditionally before dispatching on mode, and exited with
`log.Fatal` when either was missing. But two of the five modes never
use them: agent mode (the default) only constructs the Go agent and
reads stdin, and gateway mode only falls through to the common Go
subsystem init (memory, MCP, plugin, gateway); foundation mode uses
`root` for its repomap but never launches Python. A copied desktop
binary run outside a checkout, or agent/gateway mode on a machine
with no Python, therefore died before doing work it could have done.
`main` now resolves each only when the mode needs it, via
`modeNeedsProjectRoot` (dashboard, cli, foundation) and
`modeNeedsPython` (dashboard, cli); dashboard and CLI modes still
fail fast when the checkout or Python is missing, and the
project/python banner lines print only for modes that resolved them.
Every `root`/`py` use site was re-traced by reading: dashboard and
CLI use both, foundation uses only `root`, agent and the common
subsystem init use neither. Test: `TestModeNeedsProjectRootAndPython`
in `cmd/hermes/main_test.go` covers all five modes plus help, empty,
and unknown. Still needs a shell: `go vet ./cmd/hermes/...` and
`go test ./cmd/hermes/... -count=1`.

## Assimilation inventory category fix (2026-12-15, read-back verified, not compiled)

`pkg/assimilation` `FormatInventory` grouped items by category but iterated only a hardcoded category list that omitted `provider-router`, so LiteLLM was counted in `Total systems: 15` but never listed in any section — foundation mode (`cmd/hermes` calls `FormatInventory`) printed a total its own sections did not add up to, and any future category would vanish the same way. It now appends any category not in the preferred list, sorted, after the preferred order. Tests in new `pkg/assimilation/inventory_test.go`: `TestFormatInventoryListsEveryItem` (every inventory ID appears), `TestFormatInventoryListsProviderRouterCategory`, and `TestInventorySortedByID`. Still needs a shell: `go vet ./pkg/assimilation/...` and `go test ./pkg/assimilation/... -count=1`.

## Provider-name normalization fix (2026-12-15, read-back verified, not compiled)

`pkg/aiclient` matched provider names exactly: `NewClient` stored the name verbatim, `getDefaultBaseURL` switched on it verbatim, and `Stream` routed on it verbatim. A caller passing `Anthropic`, `OPENAI`, or ` anthropic ` (case or surrounding space, the same input class normalized in `pkg/adapters`/`pkg/orchestration` for task types) therefore missed every known case and silently fell through to the OpenAI-compatible stream and the OpenAI default URL — the wrong provider endpoint, carrying that provider's key and model name. `NewClient` now stores `normalizeProvider` (`strings.ToLower(strings.TrimSpace(...))`), and `getDefaultBaseURL` normalizes its argument as well; unknown providers still fall back to OpenAI-compatible as before. Tests in `pkg/aiclient/aiclient_test.go`: `TestNewClientNormalizesProvider` (table, including default URLs) and `TestStreamNormalizesProviderCaseAndSpace` (`httptest`-only; ` Anthropic ` reaches `/messages`, not `/chat/completions`). Still needs a shell: `go vet ./pkg/aiclient/...` and `go test ./pkg/aiclient/... -count=1`.

## TUI slash mid-prompt fix (2026-12-15, read-back verified, not compiled)

`internal/tui` `Model.Update` treated every `/` keystroke as opening the slash-command palette, before the prompt input saw it, so typing a prompt containing a slash (a path, `a/b`, `and/or`) hijacked the prompt into the palette and lost the slash — the same keystroke-hijack class as the bare-`q` quit fix, missed for `/`. It now opens the palette only when the prompt is empty (trimmed); a mid-prompt slash goes through the normal text-input path. Tests in `internal/tui/model_test.go`: `TestSlashMidPromptDoesNotOpenPalette` (`a` then `/` then `b` types through as `a/b`, palette stays closed) and `TestSlashOnEmptyPromptOpensPalette`. Still needs a shell: `go vet ./internal/tui/...` and `go test ./internal/tui/... -count=1`.

## TUI window-size fix (2026-12-15, read-back verified, not compiled)

`internal/tui` `Model` built its transcript list at 0x0 and never handled `tea.WindowSizeMsg` (scoped search found no `WindowSizeMsg`/`SetSize` in `internal/tui` or `cmd/hermes-tui`), so the bubbles list never received a size and the transcript could not render at its terminal size; the prompt and palette inputs also kept their fixed 80/40 widths on any terminal. `Update` now handles `tea.WindowSizeMsg`: transcript gets full width and height minus the 5 lines `View` renders below it (clamped to at least 1), the palette gets full width and one third of the height capped at 10, and both inputs get width minus the `> ` prefix (clamped to at least 1); non-positive sizes are ignored. Test: `TestWindowSizeResizesTranscriptAndInputs` in `internal/tui/model_test.go` (120x40 sizing plus a tiny-terminal clamp case). Still needs a shell: `go vet ./internal/tui/...` and `go test ./internal/tui/... -count=1`.

## TUI clear/new size fix (2026-12-15, read-back verified, not compiled)

`internal/tui` `Model.Update` handled the palette `clear` and `new` commands by replacing the transcript list with a fresh `list.NewModel(..., 0, 0)`, so after either command the transcript had zero size (and a default delegate with status-bar/help settings unlike the configured one) until the terminal happened to emit another `WindowSizeMsg` — in practice the cleared/new-session line and any later lines rendered into a 0-height list and looked blank. Both branches now clear in place with `m.transcriptList.SetItems([]list.Item{})`, keeping the size set by the window-size handler and the original delegate settings. Tests in `internal/tui/model_test.go`: `TestClearKeepsTranscriptSize` and `TestNewKeepsTranscriptSize` (120x40 window, one line before, palette Enter through the real `Update` path, size stays 120x35 and exactly the confirmation line remains). Still needs a shell: `go vet ./internal/tui/...` and `go test ./internal/tui/... -count=1`.

## Memory search substring fix (2026-12-15, read-back verified, not compiled)

`pkg/memory` `Store.Search` documented itself as full-text search but compared the query for exact equality against key and value only (`k == query || v == query`), so a substring query such as "milk" found nothing in a memory stored as "buy milk and eggs", and the result order followed Go map iteration. It now matches the trimmed query as a case-insensitive substring of key or value, returns nothing for an empty or blank query, and returns values in sorted key order. No caller was found in `pkg/`, `cmd/`, or `internal/` outside the definition (scoped search), so this is dead-but-exported code hardened in place, like the earlier aliasing fixes. Test: `TestSearchMatchesSubstringCaseInsensitively` in `pkg/memory/memory_test.go` (substring, case, key match, missing, empty, and blank cases). Still needs a shell: `go vet ./pkg/memory/...` and `go test ./pkg/memory/... -count=1`.

## TUI palette visibility + alias-filter fix (2026-12-16, read-back verified, not compiled)

`internal/tui` `Model.View` never rendered the slash palette: `Update` maintained `showPalette`, `paletteInput`, and `paletteList` (including sizing them on `WindowSizeMsg`), but `View` always rendered only the transcript, the normal prompt, and the footer, so pressing `/` on an empty prompt appeared to do nothing and the user could not see which command Enter would run. `View` now renders the palette filter input and command list (with Esc/Enter guidance) when `showPalette` is set. In the same palette flow, `FilterCommands` matched only name, description, and category while `FindCommand` also resolves aliases, so typing `exit`, `cls`, or `?` in the palette found nothing; the filter now matches aliases too. Tests in `internal/tui/model_test.go`: `TestViewShowsPaletteWhenOpen` (real `/` key path, view lists `/help` and `/clear`) and `TestViewHidesPaletteWhenClosed`; alias cases (`exit`, `cls`, `?`, `EXIT`) in `TestFilterCommandsMatchesAliases` in `internal/tui/commands_test.go`. Still needs a shell: `go vet ./internal/tui/...` and `go test ./internal/tui/... -count=1`.

## TUI streamed-text duplication fix (2026-12-16, read-back verified, not compiled)

`internal/tui` rendered every `agent.EventText` as its own transcript
line, but `pkg/agent.handleMessageStreamImpl` emits that event per
provider text delta (token fragments, not lines) and then repeats the
whole answer as `EventOutcome`. A streamed reply therefore showed one
`**Assistant:**` line per fragment plus the full answer again as
`**Assistant (final):** ...`. The TUI is the only `EventText` consumer
(scoped search of `internal/`, `cmd/`, `pkg/agent`). `Model` now
accumulates fragments into one pending transcript item
(`appendStreamText`, updated in place via `SetItem`), `EventOutcome`
settles that same item (`finishStreamText`), and tool start/done,
done, error, `/clear`, and `/new` reset the pending state so text
after a tool call starts a fresh item; the shared `renderLine` helper
keeps the previous glamour/skin rendering. Tests in
`internal/tui/model_test.go`: `TestStreamedTextAccumulatesIntoOneLine`
(fragments plus outcome stay one item), `TestStreamedTextAfterToolStartsNewLine`
(4 items: text, tool start, tool result, final text), and
`TestOutcomeWithoutStreamAddsOneLine`. Still needs a shell:
`go vet ./internal/tui/...` and `go test ./internal/tui/... -count=1`.

## TUI skin config + palette-args fix (2026-12-16, read-back verified, not compiled)

`internal/tui` could neither load nor save the skin it offered to change, and `/skin <name>` could not be typed at all. `NewModel` scanned `config.yaml` for a flat `display.skin:` line, but the real config nests the value (`display:` then an indented `skin:`, verified in `cli-config.yaml.example:1970` and `:2161` and in `hermes_cli/config_defaults.py`), so a configured skin never loaded; the palette `/skin` branch then wrote that same flat form back and discarded the write error, so the Python loader never saw the change either. In the same flow, the palette filtered on the whole input, so typing `skin mono` matched no command, and Enter always called handlers with `""`. All are now fixed: `skinNameFromConfig` reads the nested form (legacy flat lines still load), `updateSkinConfig` replaces/inserts/creates the nested value and drops flat lines, a failed save now reports an error instead of claiming success, `FilterCommands` matches on the command token, and `paletteArgs` passes the typed remainder to the handler. Tests in `internal/tui/model_test.go` (`TestSkinNameFromConfigNestedAndFlat`, `TestUpdateSkinConfigNestedForms`, `TestPaletteSkinWithArgsChangesAndPersistsSkin` — real palette key path, persisted nested value reloaded by a fresh model) and `internal/tui/commands_test.go` (`TestFilterCommandsWithArgsMatchesCommand`). Still needs a shell: `go vet ./internal/tui/...` and `go test ./internal/tui/... -count=1`.

## TUI prompt truncation fix (2026-12-16, read-back verified, not compiled)

`internal/tui` `NewModel` set the prompt textinput `CharLimit` to 256
and the palette input to 50. Bubbles then silently stops accepting
runes past the cap, so a pasted prompt over 256 characters reached
the agent truncated to its first 256 characters with no sign
anything was lost, and a palette argument could be cut the same
way. The non-TUI REPL in `cmd/hermes` already accepts up to 1 MiB
per line (agent REPL long-line fix). Both inputs now set
`CharLimit = 0` (no limit in bubbles textinput). Test:
`TestPromptAcceptsLongInputWithoutTruncation` in
`internal/tui/model_test.go` (asserts both caps are 0 and types a
300-rune prompt through the real `Update` path). Still needs a
shell: `go vet ./internal/tui/...` and
`go test ./internal/tui/... -count=1`.

## Text tool-call shape fix (2026-12-16, read-back verified, not compiled)

`pkg/agent` `detectTextToolCall` pattern 1 treated any JSON object
carrying a `name` string as a tool call: with no `parameters` object
it fell back to the rest of the object as arguments, so a name-only
object (`{"name":"Detroit"}`, `{"name":"get_weather"}`) became an
empty-argument dispatch, and a plain JSON final answer with a `name`
field was executed as an unknown tool instead of returned. Both
agent loops record that call and burn iterations on its error
result. Pattern 1 now requires an arguments shape — a `parameters`
or `arguments` object (the `arguments` form previously leaked in as
a nested argument instead of being unwrapped), a `function`
string, or flat argument keys beside `name`/`id`; name-only and
non-object-`parameters` JSON falls through as final text. The flat
form (`{"name":"get_weather","city":"Detroit"}`) and the existing
`parameters` form keep working. Tests in `pkg/agent/agent_test.go`:
`TestDetectTextToolCallRejectsNameOnlyJSON`,
`TestDetectTextToolCallReadsArgumentsObject`, and
`TestDetectTextToolCallKeepsFlatArguments`. Still needs a shell:
`go vet ./pkg/agent/...` and `go test ./pkg/agent/... -count=1`.

## LSP position validation fix (2026-12-16, read-back verified, not compiled)

`pkg/tools` `lspHandler` converted the `definition` line/character with `int(f)` on the JSON float64, so a fractional position silently truncated (1.9 became 1) and a negative position passed straight through — gopls then answered for a different location than the model asked for, instead of the tool reporting bad input. Both components now go through `parseLSPPosition` in `pkg/tools/lsp_tool.go`, which accepts `int`/`int64`/integral `float64` and rejects fractional, negative, NaN/Inf, overflowing, and non-number values before `OpenDocument` is called. Tests in the new `pkg/tools/lsp_tool_test.go`: `TestParseLSPPositionAcceptsIntegralValues`, `TestParseLSPPositionRejectsFractionalAndNegative`, `TestParseLSPPositionRejectsNonNumbers`, and `TestLSPHandlerRejectsBadPositionWithoutCallingServer` (validation precedes any gopls call). Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Session-search empty-query fix (2026-12-16, read-back verified, not compiled)

`pkg/sessionruntime` `Runtime.Search` matched with
`strings.Contains(text, q)` where `q` was only lowercased, so an
empty query matched every message (`Contains` with an empty needle
is always true) and a blank query matched any text containing those
spaces — a no-op search returned the first `limit` messages in the
store instead of none, the same empty-needle class fixed for
`pkg/memory` `Store.Search`. It also ranged the sessions map
directly, so result order and the limit cut followed Go map
iteration and changed from call to call. `Search` now trims the
query and returns the empty result for an empty/blank query, and
visits sessions in sorted ID order (messages in stored order). No
production caller was found in `pkg/`, `cmd/`, or `internal/`
(scoped search), so this is dead-but-exported code hardened in
place. Tests in `pkg/sessionruntime/runtime_test.go`:
`TestSearchEmptyAndBlankQueryReturnsEmpty`,
`TestSearchTrimsQueryAndMatchesCaseInsensitively`, and
`TestSearchVisitsSessionsInSortedOrder` (sorted order plus the
limit cut). Still needs a shell: `go vet ./pkg/sessionruntime/...`
and `go test ./pkg/sessionruntime/... -count=1`.

## Persona list order fix (2026-12-16, read-back verified, not compiled)

`pkg/agent` `PersonaManager.List` returned persona names in Go map
iteration order, so the order changed from call to call — the same
nondeterminism fixed earlier for `pkg/skill`, `pkg/toolregistry`,
`pkg/scheduler`, `pkg/modelregistry`, `pkg/plugin`, `pkg/mcp`, and
`pkg/sessionruntime` listings, missed here because the manager lives
inside `pkg/agent`. It now returns the names sorted (and an empty
slice instead of nil when no persona is registered). Tests in the
new `pkg/agent/persona_test.go`: `TestPersonaListSorted` and
`TestPersonaListStableAcrossCalls` (20 repeated calls). Still needs
a shell: `go vet ./pkg/agent/...` and `go test ./pkg/agent/... -count=1`.

## Bash background false-start fix (2026-12-16, read-back verified, not compiled)

`pkg/tools` `bashHandler` background mode launched the child inside a goroutine and returned `status: started` unconditionally, so a start failure (missing workdir, missing shell) was swallowed by the goroutine and the caller was told a command that never launched had started — the silent false-success class fixed earlier for dashboard readiness and session persistence. The background path now calls `cmd.Start()` synchronously and returns `failed to start background command: ...` on error; only the `Wait` reap runs in the goroutine. Tests in `pkg/tools/bash_tool_test.go`: `TestBashHandlerBackgroundBadWorkdirReturnsError` (missing workdir surfaces the start error) and `TestBashHandlerBackgroundValidCommandStarts` (valid workdir still reports started). Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Launcher unknown-mode fix (2026-12-16, read-back verified, not compiled)

`cmd/hermes` `main` resolved the launcher mode with a `switch` whose
`default` case selected agent mode, so any unrecognized first
argument — a typo such as `--dashbord`, a bare `dashboard`, or a
stray `-x` — silently started the interactive Go agent instead of
the mode the user asked for, with no hint the flag was ignored. The
mode resolution now lives in `parseMode` (same extracted-helper
pattern as `modeNeedsProjectRoot`/`modeNeedsPython`): no argument
still defaults to agent, the known flags map exactly as before
(`--tui` still aliases dashboard), `--help`/`-h` still print usage
and exit 0, and an unknown argument prints `hermes-desktop: unknown
mode ...` plus usage to stderr and exits 2. The usage text itself
moved to `printUsage(io.Writer)` so help and error paths share one
source. Tests in `cmd/hermes/main_test.go`:
`TestParseModeDefaultsToAgent`, `TestParseModeKnownModes`,
`TestParseModeHelp`, `TestParseModeRejectsUnknownMode` (typo, bogus
flag, bare word, short flag), and `TestPrintUsageListsModes`. Still
needs a shell: `go vet ./cmd/hermes/...` and
`go test ./cmd/hermes/... -count=1`.

## Provider-info order fix (2026-12-16, read-back verified, not compiled)

`pkg/adapters` `FormatProviderInfo` ranged `DefaultProviderRoutes()`
directly, so its provider table rows followed Go map iteration order
and changed from call to call — the same nondeterminism fixed for
`pkg/agent` persona listing and the other registry listings. It now
collects the task names, sorts them, and emits rows in that order
(analysis, chat, coding); route order within a task is unchanged. No
production caller was found (scoped search), so this is
dead-but-exported code hardened in place. Test:
`TestFormatProviderInfoSortedAndStable` in
`pkg/adapters/adapters_test.go` (20 repeated calls identical, 8 route
rows in sorted task order). Still needs a shell:
`go vet ./pkg/adapters/...` and `go test ./pkg/adapters/... -count=1`.

## Token-estimator per-block truncation fix (2026-12-16, read-back verified, not compiled)

`pkg/ai` `EstimateTokenCount` converted characters to tokens inside
the per-content-block loop (`total += chars / 4`) and did the same for
each tool name, so every block lost its remainder: a block of 1-3
characters counted as zero tokens no matter how many such blocks the
history held. A long conversation of short turns — the normal chat
shape — therefore estimated at near zero. Both compaction gates use
only this estimator (`pkg/agent` `maybeCompact` and
`pkg/compaction` `ShouldCompact`), so such histories never triggered
compaction and could grow past the provider context window; this is
the remainder-loss counterpart of the earlier tool-payload fix in the
same function, which added argument/thinking counting but kept the
per-block division. Characters (text, thinking, tool name/ID,
marshaled arguments, the flat per-image allowance, and the message
tool name) are now summed across the whole history and divided once.
Existing expectations are unchanged (400 chars still estimates 100;
the 4000-char tool argument still estimates at least 1000). New
tests in `pkg/ai/helpers_test.go`:
`TestEstimateTokenCountCountsManyShortMessages` (40 messages of 3
chars estimate 30, previously 0) and
`TestEstimateTokenCountCountsFragmentsWithinOneMessage` (four 3-char
blocks in one message estimate 3, previously 0). Still needs a shell:
`go vet ./pkg/ai/... ./pkg/agent/... ./pkg/compaction/...` and
`go test ./pkg/ai/... ./pkg/agent/... ./pkg/compaction/... -count=1`.

## Repomap IncludeTests fix (2026-12-16, read-back verified, not compiled)

`pkg/repomap` `Options.IncludeTests` was declared but never consulted,
so `Generate` mapped every test file even though the default is false
and both callers (`pkg/orchestration.BuildPlan`, `cmd/hermes`
foundation mode) leave it unset. The ranked map therefore spent its
`MaxFiles` budget on tests the caller asked to leave out. `Generate`
now skips test files (counted in `Stats.Skipped`) unless
`IncludeTests` is set, via `isTestFile`: a `test`/`tests`/`__tests__`
directory at any depth, Go/Python `*_test.*`, Python `test_*.py`, and
JS/TS `*.test.*`/`*.spec.*`. Tests in `pkg/repomap/ast_map_test.go`:
`TestGenerateExcludesTestsByDefault`, `TestGenerateIncludeTestsKeepsTests`,
and `TestIsTestFile` (including non-tests such as `contest.go` and
`test_util.go`). Still needs a shell: `go vet ./pkg/repomap/...` and
`go test ./pkg/repomap/... -count=1`.

## Session-load filename-ID fix (2026-12-16, read-back verified, not compiled)

`pkg/sessionruntime` `loadSessions` keyed each loaded session by its
file name but kept the file's stored `ID`. When the two disagreed — a
renamed session file, hand-edited JSON, or a missing `id` — every later
address split: `Get`/`AppendMessage` reached the session through the
file-name key, but `saveSession` writes through `session.ID`, so an
append created a second file under the stored ID while the loaded file
went stale (and the pair reloaded as two sessions), and an empty stored
ID made `saveSession` reject every autoSave append. `loadSessions` now
sets `session.ID = id` after a successful unmarshal; the file name is
authoritative because it is how `Create`, `saveSession`, and `Delete`
already address the file. Tests in `pkg/sessionruntime/runtime_test.go`:
`TestLoadSessionsUsesFilenameID` (renamed file loads under its name,
append updates that file, no second file, reload sees one session) and
`TestLoadSessionsMissingIDStillSaves` (id-less file loads and appends
under autoSave). Still needs a shell: `go vet ./pkg/sessionruntime/...`
and `go test ./pkg/sessionruntime/... -count=1`.

## Ollama native in-stream error fix (2026-12-16, read-back verified, not compiled)

`pkg/tools` `ollamaRunNativeHandler` ignored Ollama's in-stream error form: `/api/generate` can answer HTTP 200 and then emit `{"error": "..."}` (for example model not found), which unmarshaled into an empty `Response`/`Done` chunk and fell through to empty success; a stream that ended without `done:true` (dropped connection) likewise returned its partial text as success — the silent-partial-success class fixed earlier for provider streams. The chunk type now carries `Error`, a non-empty value returns `ollama error: ...`, and EOF without `done` returns an error naming the partial size. Tests in `pkg/tools/ollama_native_tool_test.go`: `TestOllamaRunNativeInStreamError` and `TestOllamaRunNativeStreamWithoutDone` (`httptest`-only). Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Web-search grouped-topics fix (2026-12-16, read-back verified, not compiled)

`pkg/tools` `parseWebSearchResults` read DuckDuckGo `RelatedTopics` as plain topics only, so group entries — a `Name` with a nested `Topics` array and no `Text`, the disambiguation/category form the API returns (confirmed against the documented response shape this cycle) — contributed nothing, and a grouped-only response returned an empty result set even though it carried results. The topic type is now the recursive `ddgTopic`, and `flattenDDGTopics` expands groups depth-first in document order before the existing `maxResults` cut and empty-text skip; a topic carrying both text and nested topics keeps its own text first. Tests in `pkg/tools/web_tool_test.go`: `TestParseWebSearchResultsFlattensGroupedTopics`, `TestParseWebSearchResultsGroupedTopicsRespectLimit`, and `TestFlattenDDGTopicsNestedGroups` (doubly nested group, plain topic, empty entry). Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Repomap ignored-files fix (2026-12-16, read-back verified, not compiled)

`pkg/repomap` `Generate` consulted `DefaultIgnoredPatterns` only for directories, although the list also names files (`uv.lock`, `pnpm-lock.yaml`, `package-lock.json`), so lockfiles were read, line-counted, ranked, and spent the `MaxFiles` budget (40 by default) in both callers (`pkg/orchestration.BuildPlan`, `cmd/hermes` foundation mode). Files whose name is in the list are now skipped and counted in `Stats.Skipped`, in the same position and style as the existing test-file skip. New test in `pkg/repomap/ast_map_test.go`: `TestGenerateSkipsIgnoredFiles` (three lockfiles skipped, `main.go` kept, no lockfile name in the map text). Still needs a shell: `go vet ./pkg/repomap/...` and `go test ./pkg/repomap/... -count=1`.

## MCP config enabled-flag fix (2026-12-16, read-back verified, not compiled)

`pkg/adapters` `DiscoverMCPConfigs` unmarshaled each `.mcp.json`/`mcp.json` into `MCPConfig` and then unconditionally set `cfg.Enabled = true`, so a server its operator had explicitly written as `"enabled": false` was reported (and, by any caller trusting the flag, treated) as enabled — the operator's only off switch in that file was silently discarded. Discovery now unmarshals through a `*bool` so an omitted `enabled` still defaults to true (preserving the existing discovered-is-enabled behavior and `TestDiscoverMCPConfigsSmall`) while an explicit false stays false. Test: `TestDiscoverMCPConfigsRespectsExplicitEnabled` in `pkg/adapters/adapters_test.go` (omitted, explicit true, and explicit false cases). No production caller was found in `pkg/`, `cmd/`, or `internal/` (scoped search returned no matches outside the definition), so this is dead-but-exported code hardened in place, like the earlier aliasing fixes. Still needs a shell: `go vet ./pkg/adapters/...` and `go test ./pkg/adapters/... -count=1`.

## Skin-name path-traversal fix (2026-12-16, read-back verified, not compiled)

`hermes_cli/skin` `Load` built the user-skin path as `filepath.Join(home, "skins", name+".yaml")` with no validation of the name, so a name such as `../outside` read a YAML file outside the skins directory (and `../../...` further out) — the same path-traversal class fixed for `pkg/sessionruntime` session IDs. `Load` now rejects empty, `.`/`..`, separator (`/` or `\`), colon, and NUL names via `validSkinName` before building the path; built-in and in-directory user skins are unchanged. New tests in `hermes_cli/skin/skin_test.go`: `TestLoadRejectsTraversalSkinNames` (an outside file that the old code would have loaded, plus separator/colon/empty variants), `TestLoadUserSkinInsideSkinsDir`, and `TestLoadBuiltinSkinStillWorks`. Still needs a shell: `go vet ./hermes_cli/skin/...` and `go test ./hermes_cli/skin/... -count=1`.

## Scheduler AddJob name/Paused fix (2026-12-16, read-back verified, not compiled)

`pkg/scheduler` `AddJob` accepted an empty or blank job name (stored under `""`, where duplicate checks and Pause/Resume/Remove lookups by any real name could not address it the way callers expect) and unconditionally stored `Paused = false`, so a job registered with `Paused: true` silently started running on schedule — the silent-override class fixed for the MCP `enabled` flag in `pkg/adapters`. The skill, tool, and compat registries already reject empty names; the scheduler was the outlier. `AddJob` now rejects empty/blank names, stores the trimmed name (a padded duplicate is still a duplicate), and preserves the caller's `Paused` value; `RemoveJob`/`PauseJob`/`ResumeJob` trim their lookup name to match. New tests in `pkg/scheduler/scheduler_test.go`: `TestAddJobRejectsEmptyAndBlankName` and `TestAddJobTrimsNameAndPreservesPaused`. Existing copy-isolation tests (`TestAddJobCopiesCallerJob`, `TestReusedListHandleReRegisteredStaysIsolated`) still hold by reading: cloning on the way in is unchanged, only the forced unpause is gone. Still needs a shell: `go vet ./pkg/scheduler/...` and `go test ./pkg/scheduler/... -count=1`.

## MCP lifecycle handshake fix (2026-12-16, read-back verified, not compiled)

`pkg/mcp` `ServeHTTP` answered every method except `tools/list`/`tools/call` with `-32601 Method not found`, including `initialize` and `ping`, and it sent that error (with a null id) in reply to `notifications/*`, which JSON-RPC forbids answering. A spec-following MCP client therefore could not complete its handshake against the `:9090` server even though discovery and calls worked — the discoverability class fixed for plain-registered tools, one layer earlier in the same conversation. `ServeHTTP` now answers `initialize` with the requested `protocolVersion` (default `2025-03-26`), `tools` capability, and the server's name/version; answers `ping` with an empty result; and returns `202 Accepted` with no body for any `notifications/` method. Unknown non-notification methods still get `-32601`, and no existing test's request shape changes. New `httptest`-only tests in `pkg/mcp/mcp_test.go`: `TestServeHTTPInitializeHandshake` (requested version echoed, default fallback), `TestServeHTTPPing`, `TestServeHTTPNotificationGetsNoRPCResponse` (`notifications/initialized` and `notifications/cancelled`). Still needs a shell: `go vet ./pkg/mcp/...` and `go test ./pkg/mcp/... -count=1`.

## Tool integer-argument truncation fix (2026-12-16, read-back verified, not compiled)

`pkg/tools` shared `getArgInt` (used by `search_content` for context/limit, `find_files` and `list_directory` for limit) converted JSON floats with `int(val)`, silently truncating 1.9 to 1 and mapping NaN/Inf to implementation-defined values, and parsed strings with `fmt.Sscanf("%d")`, so `"10abc"` yielded 10 — the same fractional-truncation class fixed for LSP positions in `pkg/tools/lsp_tool.go`, at the shared funnel instead of per-handler. `web_search` had its own copy (`int(mFloat)` on `max_results`). `getArgInt` now requires a finite, integral, in-range float, accepts `int`/`int64`, and parses strings in full via `strconv.Atoi`; invalid shapes fall back to the caller's documented default (the existing fallback semantics — negative integral values still pass through to the caller clamps, so `TestListDirectoryRejectsNegativeLimitWithoutPanic` and `TestFindFilesNegativeLimitUsesDefault` hold by reading). `web_search` now reads `max_results` through `clampWebMaxResults`, which reuses `getArgInt` and keeps the 1-20 clamp. Tests in `pkg/tools/search_tools_test.go`: `TestGetArgIntStrictParsing` (17 cases) and `TestSearchContentFractionalLimitUsesDefault` (1.9 falls back so both matches return; integral 1 still limits to one); `TestClampWebMaxResults` in `pkg/tools/web_tool_test.go`. Every other `pkg/tools` handler was re-read in full this cycle and does not use `getArgInt`. Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Model-registry provider-name normalization fix (2026-12-16, read-back verified, not compiled)

`pkg/modelregistry` stored and looked up provider names exactly, so `OpenAI`, ` anthropic `, or `OpenRouter/...` missed the canonical lowercase keys — the same normalization class fixed in `pkg/aiclient`, `pkg/adapters`, and `pkg/orchestration`, missed here because this registry backs `HasAPIKey`/`GetAPIKey`. `RegisterProvider` also accepted a blank name under `""`. It now normalizes (`ToLower(TrimSpace)`) on register and lookup, ignores blank registrations (its signature returns nothing, so no error channel exists), and `GetModelsForProvider`/`ResolveProvider` normalize their provider argument/prefix. Tests in `pkg/modelregistry/registry_test.go`: `TestProviderNameNormalization` and `TestRegisterProviderBlankNameIgnored`. Still needs a shell: `go vet ./pkg/modelregistry/...` and `go test ./pkg/modelregistry/... -count=1`.

## Registry blank-name fix (2026-12-16, read-back verified, not compiled)

`pkg/skill`, `pkg/toolregistry`, and `pkg/plugin` were the last registries that validated names with `Name == ""` only, so a blank (`"   "`) name was stored under whitespace and a padded name (`"  echo  "`) was stored padded, where a plain lookup could never address it — the same gap `pkg/scheduler` (AddJob name/Paused fix), `pkg/compat` (trims on register), and `pkg/modelregistry` (blank ignored) already closed. All three now store the trimmed name and reject blank: `skill.Repository.Register`/`Lookup` trim, `toolregistry.Registry.Register`/`Get`/`Remove` trim (so `Call`, which goes through `Get`, matches too), and `plugin.Manager.Register` trims the plugin name and every tool name (padded duplicates now collide in validation instead of slipping into the registry as two entries), stores trimmed names, and `Get`/`Unload` trim their lookup. Case is unchanged (no lowercasing — these names are case-sensitive, unlike provider names). Tests: `TestRegisterRejectsBlankNameAndTrims` in `pkg/skill/skill_test.go` and `pkg/toolregistry/registry_test.go` (blank rejected, padded register/get/call/remove), and `TestRegisterRejectsBlankNameAndTrims` plus `TestRegisterRejectsPaddedDuplicateTools` in `pkg/plugin/manager_test.go`. Still needs a shell: `go vet ./pkg/skill/... ./pkg/toolregistry/... ./pkg/plugin/...` and `go test ./pkg/skill/... ./pkg/toolregistry/... ./pkg/plugin/... -count=1`.

## MCP registry blank-name fix (2026-12-16, read-back verified, not compiled)

`pkg/mcp` `Server` was the registry the blank-name sweep missed: `RegisterTool` and `RegisterToolWithDefinition` stored names exactly, so a blank name was stored under `""`/whitespace and a padded name (`"  echo  "`) was stored padded, where a plain `CallTool("echo")` could never address it — the same gap closed in `pkg/skill`, `pkg/toolregistry`, `pkg/plugin`, `pkg/scheduler`, and `pkg/modelregistry`. Both also stored a nil handler, so the tool listed in `tools/list` on `:9090` but only failed (via the panic recovery) when called. Both register paths now trim the name and ignore a blank name or nil handler (their signatures return nothing, so ignoring matches `pkg/modelregistry`'s blank handling; no in-repo caller registers blank or nil, verified by scoped search), `CallTool` trims its lookup name, and `ServeHTTP` `tools/call` now treats a whitespace-only name as `-32602 Invalid params` instead of falling through to a misleading `tool not found`. Tests in `pkg/mcp/mcp_test.go`: `TestRegisterToolTrimsNameAndIgnoresBlankAndNil`, `TestRegisterToolWithDefinitionTrimsNameAndIgnoresBlankAndNil`, and `TestServeHTTPToolsCallRejectsBlankName` (`httptest`-only for the last). Still needs a shell: `go vet ./pkg/mcp/...` and `go test ./pkg/mcp/... -count=1`.

## Memory graph padded-name fix (2026-12-16, read-back verified, not compiled)

`pkg/memory` `GraphStore` validated node/edge names with `TrimSpace(...) == ""` but stored the original padded strings, so `AddNode(" A ")` created a node a plain `FindRelated("A")` could not reach and `AddEdge(" A ", " B ", " depends ")` created an edge neither traversal nor the `Query` DSL (which compared `rel`/`id` exactly) could match — the same blank/padded gap closed in `pkg/skill`, `pkg/toolregistry`, `pkg/plugin`, `pkg/scheduler`, `pkg/modelregistry`, and `pkg/mcp`, missed here because the graph store is SQLite-backed rather than a map registry. `AddNode`/`AddEdge` now store trimmed names (blank still rejected), `FindRelated` trims its start ID, and `Query` pattern 2 trims the extracted relationship and source ID. Internal spaces in IDs are unchanged. Test: `TestGraphStoreTrimsNodeAndEdgeNames` in `pkg/memory/graph_test.go` (padded add + plain/padded traversal and DSL query, plus blank rejection). Still needs a shell: `go vet ./pkg/memory/...` and `go test ./pkg/memory/... -count=1`.

## Model-search empty-pattern fix (2026-12-16, read-back verified, not compiled)

`pkg/modelregistry` `SearchModels` lowercased its pattern but never trimmed it and never guarded the empty case, so `SearchModels("")` matched every model (`strings.Contains` with an empty needle is always true) and a padded pattern such as `" GPT-4O "` matched nothing — the same empty-needle class fixed for `pkg/memory` `Store.Search` and `pkg/sessionruntime` `Runtime.Search`, missed here because this search lives in the model registry rather than a store. It now trims and lowercases the pattern and returns nil for an empty or blank pattern. No production caller was found in `pkg/`, `cmd/`, or `internal/` (scoped search returned only the definition), so this is dead-but-exported code hardened in place. Tests in `pkg/modelregistry/registry_test.go`: `TestSearchModelsEmptyAndBlankReturnNothing` and `TestSearchModelsTrimsAndMatchesCaseInsensitively` (padded uppercase match plus a no-match case). Still needs a shell: `go vet ./pkg/modelregistry/...` and `go test ./pkg/modelregistry/... -count=1`.

## REPL final-line EOF fix (2026-12-16, read-back verified, not compiled)

`internal/agent` `StartRepl` checked the `ReadString` error before looking at the text, so a final prompt without a trailing newline (piped input, or Ctrl-D after typing) came back as text plus `io.EOF` and was dropped with an `Error reading input: EOF` line — the user lost their last prompt in the `go/main.go` `chat` path, the only caller (scoped search). The loop is now `runRepl(in, out, handle)` in `internal/agent/loop.go`: it handles any non-empty (or `exit`/`quit`) line first, ends quietly on EOF, and reports other read errors after the partial line. `StartRepl` keeps its signature and banner. New tests in `internal/agent/loop_test.go`: `TestRunReplAnswersFinalLineWithoutNewline`, `TestRunReplAnswersEachLineAndStopsAtQuit`, `TestRunReplSkipsBlankLinesAndReportsHandlerError`, and `TestRunReplEmptyInputEndsQuietly`. Still needs a shell: `go vet ./internal/agent/...` and `go test ./internal/agent/... -count=1`.

## Planner repo-map substring fix (2026-12-16, read-back verified, not compiled)

`pkg/orchestration` `shouldIncludeRepoMap` matched its keywords with `strings.Contains`, so a prompt such as "write a report on my profile" triggered a repo-map walk (`repo` inside `report`, `file` inside `profile`, `search` inside `research`) and `BuildPlan` attached a repo map the user never asked for. It now tokenises the lowercased prompt on non-letter/non-digit boundaries and matches a keyword only as a whole word or with a common inflection (`s`/`es`/`ing`/`ed`/`d`, so `searching`/`refactoring` still hit), with `repositories` added as an explicit keyword. Tests in `pkg/orchestration/planner_test.go`: `TestShouldIncludeRepoMapWordBoundaries` (true and false cases) and `TestBuildPlanDoesNotIncludeRepoMapForReportPrompt`. Still needs a shell: `go vet ./pkg/orchestration/...` and `go test ./pkg/orchestration/... -count=1`.

## Compaction-threshold env parsing fix (2026-12-16, read-back verified, not compiled)

`pkg/agent` `getEnvDefaultInt` (its only caller is `maybeCompact`, for `HERMES_COMPACT_THRESHOLD`) parsed with `fmt.Sscanf("%d")`, so a numeric prefix silently won (`8000abc` and `8000.5` became 8000) — the same partial-parse class fixed for `pkg/tools` `getArgInt` and `pkg/scheduler` — and it returned zero or negative values verbatim, so `HERMES_COMPACT_THRESHOLD=0` or a negative typo made `tokens <= threshold` always false and compacted on every turn. It now trims and parses the whole value with `strconv.Atoi` and falls back for invalid, overflowing, or non-positive values, matching `pkg/compaction.New`, which defaults a non-positive threshold. Test: `TestGetEnvDefaultIntStrictParsing` in `pkg/agent/agent_test.go` (valid, padded, prefix, fractional, non-numeric, zero, negative, empty, and overflow cases, with a fallback distinct from the parsed prefix so the old code would fail it). Still needs a shell: `go vet ./pkg/agent/...` and `go test ./pkg/agent/... -count=1`.

## Web-search empty-query fix (2026-12-16, read-back verified, not compiled)

`pkg/tools` `webSearchHandler` only rejected a missing or non-string `query`, so an empty or blank query went to DuckDuckGo with `q=` and returned an empty `WebSearchResult` with a nil error — a search that never ran looked like a search that found nothing, the same empty-needle class fixed for `pkg/memory` `Store.Search`, `pkg/sessionruntime` `Runtime.Search`, and `pkg/modelregistry` `SearchModels`. The handler now trims the query and rejects an empty/blank one with `'query' must be a non-empty string` before any network call; a padded query searches for (and reports in `WebSearchResult.Query`) the trimmed terms. Tests in `pkg/tools/web_tool_test.go`: `TestWebSearchRejectsBlankQueryWithoutNetwork` (empty/spaces/tab-newline, stub transport asserts no network call and the non-empty error, so the old code fails it even offline) and `TestWebSearchTrimsQuery` (stub transport captures the sent `q` param). Existing `TestWebSearchMissingQuery` still holds by reading. Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## Scheduler tick panic fix (2026-12-16, read-back verified, not compiled)

`pkg/scheduler` `NewWithTick` stored any interval verbatim, and `runLoop` passed it straight to `time.NewTicker`, which panics on zero or negative durations — inside the goroutine `Start` launches, so one bad constructor argument (`NewWithTick(0)` from an unset config value) crashed the whole process instead of degrading. A shared `defaultTick` (5s, the previous `New` literal) now backs `New`, `NewWithTick` keeps it for non-positive input, and `runLoop` falls back to it as defense in depth. Tests in `pkg/scheduler/scheduler_test.go`: `TestNewWithTickNonPositiveUsesDefault` (0/negative fall back, positive preserved) and `TestSchedulerNonPositiveTickDoesNotPanicOnStart` (a forced zero tick starts and stops; on the old code this crashes the test binary). Still needs a shell: `go vet ./pkg/scheduler/...` and `go test ./pkg/scheduler/... -count=1`.

## LLM tool blank-argument fix (2026-12-16, read-back verified, not compiled)

`pkg/tools` three LLM handlers accepted blank arguments the other tools reject: `ollamaRunHandler` and `ollamaRunNativeHandler` rejected an exactly-empty `model` but passed a whitespace-only model and any empty/blank `prompt` on to the Ollama CLI/server, and `adrenalineChatHandler` passed any empty/blank `prompt` to the Adrenaline CLI and silently ignored a non-string `model` — the same blank-input class fixed for `web_search` in `pkg/tools/web_tool.go`. All three now trim `model`/`prompt` and reject empty/blank values before any process or network call (the trimmed values are what is sent), and `adrenalineChatHandler` now errors on a non-string `model` instead of silently dropping it. Tests: `TestOllamaRunRejectsBlankModelAndPrompt` and `TestOllamaRunTrimsModelAndPrompt` in `pkg/tools/ollama_tool_test.go`, `TestOllamaRunNativeRejectsBlankModelAndPromptWithoutNetwork` (stub server asserts zero calls) and `TestOllamaRunNativeTrimsModelAndPrompt` in `pkg/tools/ollama_native_tool_test.go`, and `TestAdrenalineChatRejectsBlankPromptAndBadModel` and `TestAdrenalineChatTrimsPromptAndModel` in `pkg/tools/adrenaline_tool_test.go`. Still needs a shell: `go vet ./pkg/tools/...` and `go test ./pkg/tools/... -count=1`.

## What would close this triage

1. Shell restore, then `go test ./pkg/... ./cmd/...` and `just test tests/agent/`.
2. Robert's calls on: second `go/` module, multi-language bases, Jules blocks,
   sync cadence (weekly check, act at >500 behind recommended).
3. Full `5f978882` refresh commit message (needs git object access).
