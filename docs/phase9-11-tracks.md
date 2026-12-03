# Phases 9–11 wave: realtime in 20 parallel tracks (all Kiro)

Requirements 18–21 (SSE, streamed HTTP, WebSockets, topics/limits/lifecycle) are built by **one seams task, then 19 Kiro agents at once**, plus a closeout. Each agent runs in its own git worktree and branch cut from `realtime-seams`, and touches only the files its row owns. The spec is in `.kiro/specs/rip-basic/` (requirements 18–21, design §4.13, tasks 9.0–11.10).

The wave is wide because the features add **no grammar**. Every feature is a built-in function, and 9.0 registers all 24 of them up front with stub bodies. After that, each track only fills in its own `rt` file, test, goldens, example or doc.

## Schedule (WAT)

| When | What |
|---|---|
| Thu 3 Dec, evening | **9.0 seams** on `realtime-seams` (one agent, serial). Must be green before the wave starts. |
| Fri 4 Dec, 00:00 – 13:00 | **Wave**: tracks A–T below, up to 20 agents in parallel |
| Fri 4 Dec, 13:00 – 17:00 | Merge in the order below, run the full suite, then `realtime-closeout` |
| **Fri 4 Dec, 17:00** | **Cut-off.** Anything not merged stays on its branch and is listed in the README as in progress. |
| Fri 4 Dec, 17:00 – 23:00 | Phase 6 is protected: 6.4 video and 6.5 Devpost (deadline 23:00 WAT) |

## Seams (task 9.0, before the wave)

Branch `realtime-seams` from `main`. It is the only change allowed to touch the frozen shared files. See task 9.0 in `tasks.md` for the exact list. Once it lands, every built-in in the design §4.13 table compiles, and calling one panics with `?INTERNAL ERROR — <NAME> is not built yet` until its track replaces the stub.

**Interfaces the tracks code against, all defined by 9.0 in `rt/realtime.go` (read it first; it is short):**

```go
type streamKind uint8 // streamSSE, streamChunked, streamWS

type subscriber interface {
	deliver(topic string, v Value, event string) bool // false = queue full: hub evicts
	close(code int, reason string)
}

// name is the BASIC built-in, for error messages. Returns the existing stream
// if one of the same kind already started; ?HTTP ERROR for another kind;
// 503 TOO MANY OPEN STREAMS when acquireStreamSlot says no.
func (c *Ctx) beginStream(name string, kind streamKind, status int, headers *Map) *stream
func (c *Ctx) requireHandler(name string)   // ?HTTP ERROR outside a ROUTE handler
func (c *Ctx) currentStream() *stream        // nil before the stream starts
// c.w and c.r are the handler's http.ResponseWriter and *http.Request.

func (s *stream) Context() context.Context  // cancelled on disconnect, shutdown or end
func (s *stream) Write(p []byte) error      // SSE/chunked: locked write + flush, any goroutine
func (s *stream) Flush() error
func (s *stream) CountMessage()             // s.Messages() reads it, for the logs
func (s *stream) OnEnd(f func())            // runs once at the end, newest first
func (s *stream) Kind() streamKind; Status() int; Started() time.Time
// s.Sub subscriber: set by sse.go / ws.go. s.State any: kind-specific state.
// s.shutdown(): what closeStreams calls on each stream (Sub.close(1001), cancel).

// Hooks that tracks replace. The hook bodies are working no-ops, so nothing
// breaks before a track lands; the built-ins themselves panic "not built yet".
func acquireStreamSlot() (release func(), ok bool)        // hub.go      (B)
func registerConn(c *Ctx, s *stream) (unregister func())  // hub.go      (B)
func (a *App) closeStreams()                              // hub.go      (B)
func sseWriteError(c *Ctx, s *stream, requestID string)   // sse.go      (A)
func wsCloseError(c *Ctx, s *stream)                      // ws.go       (K)
func playgroundStreamDeadline(c *Ctx)                     // playground.go (D)
func playgroundStreamLimit() int                          // playground.go (D)
func wsAcceptOptions(r *http.Request, opts Value) (*websocket.AcceptOptions, error) // ws_policy.go (M)
func wsMaxMessageBytes() int64                            // ws_policy.go (M)
func wsKeepalive() (interval, timeout time.Duration)      // ws_policy.go (M)

// Done in 9.0 (sseparse.go): pass the previous event's ID as lastID.
func readSSE(r *bufio.Reader, maxItem int, lastID string) (sseEvent, error)
func (e sseEvent) Value() *Map // {"event", "data", "id"}
```

The Go signatures of the 24 built-ins are fixed by `internal/compiler/codegen/realtime.go`, and `TestRealtimeBuiltinsBuild` builds a program that calls each one. `rt/realtime_test.go`'s `TestRealtimeStubs` checks each stub names its task; it passes by itself once a stub is replaced, so leave that file alone.

## Tracks

| Track | Task | Branch | Owns (and nothing else) |
|---|---|---|---|
| **A: SSE writer** | 9.1 | `kiro/9.1-sse` | `rt/sse.go`, `rt/sse_test.go`, `testdata/golden/structured/sse_*` |
| **B: Topics & registry** | 9.2 | `kiro/9.2-hub` | `rt/hub.go`, `rt/hub_test.go`, `testdata/golden/structured/hub_*` |
| **C: Stream test helpers** | 9.3 | `kiro/9.3-streamtest` | `rt/expect_stream.go`, `rt/expect_stream_test.go`, `testdata/golden/structured/streamtest_*` |
| **D: Playground host** | 9.4 | `kiro/9.4-pg-host` | `internal/playground/proxy.go`, new `internal/playground/stream_test.go`, `rt/playground.go` (the two stream functions only), `rt/playground_test.go` |
| **E: Playground UI** | 9.5 | `kiro/9.5-pg-web` | new `playground/web/src/StreamPanel.tsx`, `playground/web/src/App.tsx`, `samples.ts`, `styles.css` |
| **F: Live orders example** | 9.6 | `kiro/9.6-live-orders` | `examples/live-orders/**` |
| **G: Streamed responses** | 10.1 | `kiro/10.1-stream` | `rt/stream.go`, `rt/stream_test.go`, `testdata/golden/structured/stream_*` |
| **H: Outbound streams** | 10.2 | `kiro/10.2-fetchstream` | `rt/fetchstream.go`, `rt/fetchstream_test.go`, `testdata/golden/structured/fetchstream_*` |
| **I: MCP server example** | 10.3 | `kiro/10.3-mcp` | `examples/mcp-server/**` |
| **J: Export & relay example** | 10.4 | `kiro/10.4-relay` | `examples/stream-relay/**` |
| **K: WebSocket core** | 11.1 | `kiro/11.1-ws` | `rt/ws.go`, `rt/ws_test.go`, `testdata/golden/structured/ws_*` |
| **L: WebSocket test client** | 11.2 | `kiro/11.2-wstest` | `rt/expect_ws.go`, `rt/expect_ws_test.go`, `testdata/golden/structured/wstest_*` |
| **M: WebSocket policy** | 11.3 | `kiro/11.3-ws-policy` | `rt/ws_policy.go`, `rt/ws_policy_test.go` |
| **N: Chat example** | 11.4 | `kiro/11.4-chat` | `examples/chat/**` |
| **O: Adversarial tests** | 11.5 | `kiro/11.5-security` | new `rt/realtime_security_test.go`, new `internal/playground/realtime_security_test.go` |
| **P: Fuzzing** | 11.6 | `kiro/11.6-fuzz` | new `rt/realtime_fuzz_test.go`, `.github/workflows/ci.yml` (fuzz matrix entries only), `rt/testdata/fuzz/Fuzz{SSE,NDJSON}*/**` |
| **Q: Editor** | 11.7 | `kiro/11.7-editor` | `editors/vscode/src/reference.json`, new `editors/vscode/snippets/realtime.json`, `editors/vscode/package.json` (`contributes.snippets` only), new `internal/lsp/realtime_test.go` |
| **R: Docs** | 11.8 | `kiro/11.8-docs` | `docs/language.md`, new `docs/realtime.md`, `README.md` (realtime section only), `.kiro/steering/language.md` (built-ins list only) |
| **S: Benchmarks** | 11.9 | `kiro/11.9-bench` | new `bench/realtime/**`, `docs/benchmarks.md` (new section only) |
| **T: Acceptance goldens** | 11.10 | `kiro/11.10-rtbash` | new `testdata/golden/*/rtbash_*`, `docs/bugbash.md` (new section only) |

That's 20 tracks, but O and T are written against the spec and only turn green as the others merge. With 19 agents, start T an hour late, or give O and T to one agent.

**Cross-track dependencies at runtime:**
- A, K and G need B's slot and registry to pass end-to-end tests. Until B merges, test them with the stubs swapped for test doubles in your own `_test.go`.
- C and L need A and K for their goldens.
- The examples (F, I, J, N) need their features merged.

So every track writes **unit tests that stand alone**, and goldens that may stay red until the merge. Say which goldens those are in your summary.

## Rules for every track
1. **Don't edit files you don't own.** If you need a change in someone else's file, write it under "Requests for other tracks" in your final summary.
2. **Frozen during the wave:** `go.mod`, `go.sum`, `internal/build/**`, `internal/compiler/**` (including `codegen/realtime.go` and the realtime block in `check/check.go`), `editors/vscode/src/reference.json` (Q only), `rt/realtime.go`, `rt/sseparse.go`, `rt/app.go`, `rt/ctx.go`, `rt/value.go`, `rt/fetch.go`, `rt/expect.go`, `rt/middleware.go`, `.kiro/specs/**`, `.kiro/steering/**` (except R's line), `docs/grammar.md`, `docs/kiro.md`. If a signature from 9.0 is wrong, stop and report it. Don't work around it.
3. **Follow `.kiro/steering/`**, especially `language.md` and `security.md`. Never invent syntax or built-ins: the 24 built-ins in design §4.13 are the whole surface. Where the spec leaves a choice open, pick the simplest option and list it under "Decisions to confirm".
4. **Commit to your own branch** in your own worktree. Don't merge, don't push, don't open PRs.
5. **Before every commit:**
   - `gofmt -l .` prints nothing, and `go vet ./...` passes;
   - `go test ./rt -run '<YourPrefix>'` (or your package) passes, with `-race` where cgo is available (it isn't on the Windows dev machine, so CI's Linux run is the race check);
   - for goldens, `go test ./internal/golden -run '<your prefix>'`.

   Don't run the full `go test ./...` (~25 min); closeout does.
6. **Don't tick boxes in `tasks.md`.** They're ticked at closeout.
7. **Kiro task log:** end your final commit message with your `docs/kiro.md` entry (how it started, what the spec and steering contributed, what hooks/tests caught, what was changed by hand). Closeout copies it in.
8. **Hooks:** with 20 worktrees, turn off `golden-tests-on-save` in your worktree (it runs the whole golden suite). Keep `rip-check-on-bas-save` and `example-tests-on-save` on.

## Setting up the worktrees

Run once `realtime-seams` is green:

```powershell
$tracks = 'kiro/9.1-sse','kiro/9.2-hub','kiro/9.3-streamtest','kiro/9.4-pg-host','kiro/9.5-pg-web','kiro/9.6-live-orders','kiro/10.1-stream','kiro/10.2-fetchstream','kiro/10.3-mcp','kiro/10.4-relay','kiro/11.1-ws','kiro/11.2-wstest','kiro/11.3-ws-policy','kiro/11.4-chat','kiro/11.5-security','kiro/11.6-fuzz','kiro/11.7-editor','kiro/11.8-docs','kiro/11.9-bench','kiro/11.10-rtbash'
foreach ($b in $tracks) { git worktree add "..\rip-wt\$($b -replace '/', '-')" -b $b realtime-seams }
```

Open each `..\rip-wt\kiro-*` folder in its own Kiro window and paste the prompt below.

## Kiro prompt (same for every track; change the first line)

```
You are track <LETTER> (<TASK>) of the realtime wave in RIP BASIC.

Read, in order: docs/phase9-11-tracks.md (your row and the rules), .kiro/specs/rip-basic/requirements.md
(Requirements 18–21), design.md §4.13, and task <TASK> in tasks.md. Steering in .kiro/steering/ always applies.

Build task <TASK> using only the files your row owns. Start from the TODO(task <TASK>) stubs
(grep -rn "TODO(task <TASK>)"). Keep the 9.0 signatures exactly. Write tests first from the acceptance
criteria you cover, then the implementation. Run the checks in rule 5 before every commit.

Finish with a summary: what you built, the criteria covered (by number), goldens still red and why,
Decisions to confirm, and Requests for other tracks. End the final commit message with your docs/kiro.md entry.
```

## Merge order (planned)
`realtime-seams` → B (hub) → M (ws policy) → A (sse) → G (stream) → K (ws) → H (fetchstream) → C (stream test) → L (ws test) → D (pg host) → E (pg web) → T (acceptance goldens) → O (adversarial) → P (fuzz) → F, J, I, N (examples) → S (bench) → Q (editor) → R (docs, refreshed last) → `realtime-closeout`.

**Closeout:**
- full `go test -race ./...`;
- tick 9.0–11.10;
- copy each Kiro log into `docs/kiro.md`;
- settle the "Decisions to confirm" in `requirements.md`;
- move the `REQUEST`-style `init()` registrations into the tables, if wanted.
