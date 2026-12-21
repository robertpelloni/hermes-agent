# Owner decisions needed — hermes-agent (one page, 2026-12-13)

Robert, these five calls are all that is left before the lane can move
past verification. Everything else is ready and waiting on the shell
sandbox fix. Details are in [fork-delta-triage.md](fork-delta-triage.md)
and [catchup-report.md](catchup-report.md).

| # | Decision | Recommendation | If you say nothing |
|---|---|---|---|
| 1 | Fix the Windows elevated sandbox (`windows_elevated setup_required`) | Machine-admin fix; it gates every test and drift claim | Lane stays read-only, cycles repeat with no new runtime evidence |
| 2 | Upstream sync cadence | Weekly drift check, act at more than 500 commits behind | Drift checker exists but nothing runs it; risk of another 67k-commit rescue |
| 3 | Second Go module `go/` (`code-cli`, server on :8080) | Retire or merge into the root module; it cannot build as-is (module mismatch plus missing `internal/shadowpilot` import; see triage addendum) | It stays as broken dead weight in every future port |
| 4 | Multi-language bases (`rust/`, `csharp/`, `java/`, `typescript/`) | Freeze as skeletons unless the 5-language parity goal is still live | Largest port surface stays in every sync |
| 5 | Stale checkboxes in `todo.md` and `roadmap.md` (agent loop, memory, scheduler, MCP marked undone but coded) | Trust the code and the later completed blocks; let the lane tick them | Docs keep disagreeing with the code |

Also flagged, lower priority: the Jules/Autopilot blocks in
`roadmap.md` and `handoff.md` look like another project's docs, and the
HyperNexus headers in `AGENTS.md` (lines 1-7) need a keep or drop call
before the next upstream sync.

Also flagged (2026-12-13): Go-side tool execution (`pkg/tools` bash
and file tools, dispatched directly by `pkg/agent`) has no approval
gate or allowlist at all — thinner than the Python side's heuristic
layer, though within `SECURITY.md` §2.2 (OS isolation is the only
boundary). Fine for today's local-only Go modes; needs a call before
any network-facing Go gateway mode ships. The same addendum now also
covers `pkg/tools/web_tool.go`: the timeout, body cap (2 MiB), 2xx
status check, http/https URL validation, and the `bash_tool.go`
background timeout/reap fix were applied on 2026-12-13 (read-back
verified, not yet compiled — shell still down). What still needs
your call is the allowlist: whether model-supplied URLs may reach
private or local addresses at all.
Detail in [fork-delta-triage.md](fork-delta-triage.md).

## First run after the sandbox fix

```powershell
powershell -File scripts/run-baseline-check.ps1
```

That runs git status and drift, the refresh-commit read, the drift
checker, `hermes --version`, `just check`, `just test tests/agent/`,
and `go test ./pkg/... ./cmd/...`, with a pass/fail summary. Both
scripts now set their own location to the repo root, so they work
from any folder. Neither has been executed yet; the shell is down.
