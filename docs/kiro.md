# How we used Kiro

## What was built with what

REST in Peace was built with more than one tool, and this document is upfront about which did what.

| Built with | What |
|---|---|
| **Kiro** | Tasks 2.3b/2.7b (built-in middleware: APIKEY, CORS, REQUESTLOG, RATELIMIT, BEARERJWT), 2.4 (ENV, LOG, redaction), 2.5 (DECIMAL), 3.3 (`rip migrate`), 3.6 (SQL injection warning), 3.7 (`FETCH`), and all of Phases 9–11 except the seams: SSE, streamed HTTP, WebSockets, topics, the playground's streaming, four examples, adversarial tests, fuzzing, editor support, docs, benchmarks and acceptance goldens (tasks 9.1–11.10, 20 tracks in parallel). Kiro also started 4.3 (`SHARED DIM`), 5.4 (playground CRT theme) and 6.2 (bug bash goldens). And the spec-driven workflow itself: the `.kiro/` specs, steering and hooks that every task follows, whichever tool built it |
| **Antigravity** | Finished 5.4 and 6.2 after `kiro-cli` hit its rate limits partway through. 4.3 was finished in a follow-up session too. Each entry below says what was left |
| **Claude Code** | Everything else: the compiler (lexer, parser, Go codegen), runtime, HTTP, database, CLI, playground backend, language server, the scaffold, the specs, the realtime seams (9.0), and the fixes made while merging Kiro's branches |

The tools never edit the same files at the same time. Ownership is listed in `.kiro/steering/structure.md` and, for the realtime wave, in `docs/phase9-11-tracks.md`, and the git history shows it: Kiro's realtime commits are authored by `Kiro Agent`.

## The spec-driven setup
- `.kiro/specs/rip-basic/requirements.md`: 21 requirements in EARS form (1–16 for the core, 17 for compiler robustness and tooling, 18–21 for realtime).
- `design.md`: compiling to Go, the value model, `//line` error mapping, classic mode as native `goto`, and §4.13, the realtime design with the table of all 24 built-ins.
- `tasks.md`: the dated plan, with the Kiro tasks marked **[Kiro]**.
- `steering/`: `language.md` (never invent syntax), `security.md`, `style.md`, `product.md`, `tech.md`, `structure.md` (who owns which files).
- `hooks/`: golden tests on compiler/runtime save, `rip check` on `.bas` save, and example tests on save.

## Kiro task log

Phases 2–6 have one entry per task, written as each task finished. The realtime wave has its own section after them.

### 2.5 DECIMAL and ROUND
- **Date:** 2026-11-26
- **How it started:** `kiro-cli` (v3.6.2) chat session on branch `kiro/task-2.5-decimal` (branched from `phase2-seams`), pointed at task 2.5 in `.kiro/specs/rip-basic/tasks.md` and `.kiro/steering/`.
- **What the spec and steering contributed:** `requirements.md` (§3.2, §3.3, §3.7, and "Decisions to confirm") locked in `shopspring/decimal` arithmetic, `DECIMAL` + `INTEGER`/`NUMBER` promotion, half-away-from-zero `ROUND`, and scale-preserving JSON strings (`"215.00"`). `structure.md` kept edits strictly inside `rt/decimal.go` and `rt/decimal_test.go` while matching the existing seam signatures called by `rt/ops.go` and `rt/value.go`. `style.md` guided table-driven tests and `?TYPE MISMATCH ERROR` / `?DIVISION BY ZERO ERROR` messages with hints.
- **What the hooks / tests caught:** Running `go test ./rt/...` caught that `shopspring/decimal`'s `String()` strips trailing zeros (`"215.00"` → `"215"`). Kiro probed `d.Exponent()` and added `formatDecimal` using `StringFixed(-exp)` for user-meaningful scales (`<= 10`), while falling back to `String()` for high-precision division (`10.00 / 4.00` → `"2.5"` rather than 16 trailing decimals). All 55 `rt` tests, `gofmt`, and `go vet` passed.
- **What I changed by hand, and why:** Nothing in Kiro's files — committed verbatim as `e30e572`. Merge-time follow-up (outside Kiro's ownership): update `TestDecimalSeams` in `internal/compiler/codegen/seams_test.go`, which still asserts the old `"is not built yet (task 2.5)"` stub panic and now exits `0` because `DECIMAL()` and `ROUND()` work end-to-end.

### 2.4 ENV, LOG and redaction
- **Date:** 2026-11-26
- **How it started:** `kiro-cli` (v3.6.2) chat session on branch `kiro/task-2.4-env-log`, pointed at task 2.4 in `.kiro/specs/rip-basic/tasks.md` and `.kiro/steering/`.
- **What `security.md` changed in the output** (e.g. redaction): Drove recursive redaction for all five secret key patterns (`password`, `token`, `apiKey`, `authorization`, `secret`, case-insensitive) across top-level fields, nested `*rt.Map`, `*rt.Array`, `map[string]any`, and `[]any` at arbitrary depth, while rendering `*Map`, `*Array`, and `Decimal` cleanly as JSON via `json.RawMessage` and adding thread-safe `SetLogOutput(w io.Writer)` for testing and log redirection.
- **What the hooks / tests caught:** `gofmt` flagged `rt/log_test.go` and `go vet ./...` caught a missing `fmt` import in `rt/log.go`; Kiro fixed both and verified all 86 `rt` tests passing (`go test -count=1 ./rt/...`).
- **What I changed by hand, and why:** Nothing in Kiro's files — committed verbatim as `81728f7`. Follow-ups for non-Kiro files: wire `rt.SetLogOutput` (or stdout capture) in `internal/playground` for SSE log streaming (Req 10.4), and ensure `.env` dev loading is wired in `internal/cli/` for `rip dev` / `rip run` (Req 10.2).

### 2.3b / 2.7b Built-in middleware (APIKEY, CORS, REQUESTLOG, RATELIMIT, BEARERJWT)
- **Date:** 2026-11-26
- **How it started:** `kiro-cli` (v3.6.2) headless session on branch `kiro/task-2.3-2.7-middleware` in a dedicated worktree off `main` after PR #13 added the `rt/middleware.go` seams and `Ctx.SetResponseHeader` / `Ctx.OnFinish` / `Request.RemoteAddr` hooks.
- **What the spec and steering contributed:** `requirements.md` (Requirement 8.1–8.3) and `security.md` drove constant-time API key comparison (without leaking key length), explicit HS256-only JWT verification with `WithExpirationRequired()` and `*jwt.SigningMethodHMAC` assertion, per-IP 60s sliding-window rate limiting with fail-fast startup validation, CORS header injection across error responses + `OPTIONS` 204 preflight, and post-response `REQUESTLOG` via `OnFinish`. `structure.md` kept edits strictly inside `rt/middleware.go` and `rt/middleware_test.go`.
- **What the hooks / tests caught:** `go vet` caught an unused test variable and `gofmt` caught struct-field alignment in `rt/middleware.go`; Kiro fixed both and verified all 25+ new middleware tests passing in `go test -count=1 ./rt/...`.
- **What I changed by hand, and why:** Nothing in Kiro's files — committed verbatim as `16a7540` and merged in PR #17.

### 3.6 SQL injection warning
- **Date:** 2026-11-26
- **How it started:** `kiro-cli` (v3.6.2) headless session on branch `kiro/task-3.6-injection` in a dedicated worktree off `phase3-seams` (PR #20 wired `checkSQLInjection(p)` in `check.go`).
- **What the spec and steering contributed:** `requirements.md` (Requirement 9.4) and `security.md` drove per-file taint propagation from `req.*` (structured mode) and `PARAM`/`QUERY`/`HEADER`/`BODY` (classic mode) across transitive `LET`/`DIM` assignments and string built-ins (`TRIM`, `UPPER`, `LOWER`, `LEFT`, `RIGHT`, `MID`, `STR`), warning with `?INJECTION RISK WARNING IN <file>:<line> — use $1 placeholders` only on `+`/`&` concatenation while leaving safe parameterized queries and literal concatenations clean and keeping `HasErrors() == false`.
- **What the hooks / tests caught:** Initial test run caught `classic_transitive_param` because each classic line got a fresh `taintEnv`; Kiro switched classic mode to a single file-wide `taintEnv` (matching classic BASIC's global variable scope) and verified all 43 new injection tests plus the full `check` suite, `gofmt`, and `go vet`.
- **What I changed by hand, and why:** Nothing in Kiro's files — merged verbatim in PR #21.

### 3.7 Outbound HTTP (`FETCH`)
- **Date:** 2026-11-26
- **How it started:** `kiro-cli` (v3.6.2) headless session on branch `kiro/task-3.7-fetch` in a dedicated worktree off `phase3-seams` (which wired `FETCH` in `codegen/expr.go` to `rt.Fetch`).
- **What the spec and steering contributed:** `requirements.md` (Requirement 11.1–11.2) and `security.md` guided options validation (`method`, `headers`, `body` with JSON auto-encoding, `timeout` default 10s layered over `c.Context()`), 1 MB response cap via `io.LimitReader`, a `fetchDialer` hook ready for task 5.3's playground SSRF guard, lowercase response headers, JSON auto-decoding, and catchable `*rt.Error` (`KindHTTP`) on timeouts/cancellations/network errors.
- **What the hooks / tests caught:** All 23 `httptest.NewServer` tests in `rt/fetch_test.go`, the full `rt` suite, `gofmt`, and `go vet` passed on the first run.
- **What I changed by hand, and why:** Nothing in Kiro's files — merged verbatim in PR #22.

### 3.3 `rip migrate`
- **Date:** 2026-11-26
- **How it started:** `kiro-cli` (v3.6.2) headless session on branch `kiro/task-3.3-migrate` in a dedicated worktree off `phase3-seams` (with `pgx/v5` and `modernc.org/sqlite` already pinned in `go.mod`).
- **What the spec and steering contributed:** `requirements.md` (Requirement 9.6 & 13) drove `.env` + `DATABASE_URL` resolution with classic `?CONFIG ERROR` when unset, Postgres (`pgx.Connect`) and SQLite (`modernc.org/sqlite` with `splitSQL` for multi-statement files) drivers, `_rip_migrations` tracking, lexicographical ordering of `migrations/*.sql`, per-file transactions with rollback on failure, and `internal/build/migrations.go` wired from `internal/cli/build.go`.
- **What the hooks / tests caught:** `go vet` flagged an undefined helper (`splitSQLStatements`) in `migrate_test.go`. The real cause was an orchestration mistake, not Kiro: two `kiro-cli` sessions were accidentally launched on the same worktree for about 13 minutes, and the second one rewrote `migrate.go` (renaming the helper to `splitSQL`) under the first. The duplicate session was killed. The remaining session then aligned the test, rebuilt, and verified all 13 tests in `internal/cli/migrate_test.go`, plus `gofmt` and `go vet`, before committing.
- **What I changed by hand, and why:** Nothing in Kiro's files — merged verbatim in PR #23.

### 4.3 `SHARED DIM` and the shared-state warning
- **Date:** 2026-11-27
- **How it started:** `kiro-cli` on branch `kiro/task-4.3-shared`, from the seams in `check/shared.go` and `codegen/shared.go` (see `structure.md`). Kiro wrote first drafts of `check/shared.go`, `codegen/shared.go`, `rt/shared.go` and their tests, then stopped on a rate limit. A follow-up session finished the task on the same branch.
- **What the spec and steering contributed:** Requirement 14.4 and design §4.11 gave the `?SHARED STATE WARNING` format and `SHARED DIM` syntax. `structure.md` kept `rt` flat and allowed Kiro only one-line hooks in `structured.go` and `expr.go`.
- **What the hooks / tests caught:** Kiro's own `shared_test.go` used the reserved word `LOOP` as a function name. Testing the finished task caught a false warning on a local `DIM` that shadows a global, missed member and index writes, `codegen/shared.go` not yet wired into the generator, and a self-deadlock: `x = x + 1` called `Load()` inside `Modify()`.
- **What was changed by hand, and why:** The follow-up session fixed all of the above, added map and array locking to `rt.Shared[T]`, wired the hooks, and added `codegen/shared_test.go` and three goldens. Merged in PR #29.

### 5.4 Playground CRT theme and samples
- **Date:** 2026-11-27
- **How it started:** `kiro-cli` on branch `kiro/task-5.4-crt`. It stopped on a rate limit with uncommitted edits in `styles.css` and `samples.ts`, and Antigravity finished the task.
- **What the spec and steering contributed:** Requirement 15.6 named the four required samples (Hello World, Classic GOTO Todo, Invoicing API, GOTO Hell). Requirement 15.7 set the CRT green-phosphor look with a `READY.` prompt and `prefers-reduced-motion` support. `language.md` and `rt/middleware.go` set the exact syntax and option types the samples use.
- **What the hooks / tests caught:** Checking against Requirement 15.6 caught that Kiro had replaced "Invoicing API" with a DECIMAL sample that had no database. Checking `rt/middleware.go` caught that `CORS` takes `"origins": "*"` as a string, not an array. A CSS review caught a flicker that did nothing, low-contrast gutter and comment colours, and a hidden `<select>` arrow. All 8 samples pass `rip check`, and `tsc && vite build` passes.
- **What was changed by hand, and why:** Restored and expanded "Invoicing API" (DBCONNECT, SQLEXEC, DECIMAL, TRANSACTION), put a real `GOTO` into "Classic GOTO Todo" and a `/heaven` route into "GOTO Hell", fixed the `CORS` origins, and fixed the vignette, flicker, contrast, focus ring and scrollbars. Merged in PR #34.

### 6.2 Bug bash goldens
- **Date:** 2026-11-27
- **How it started:** `kiro-cli` on branch `kiro/task-6.2-bugbash` wrote `bash_3_decimal_json` and `bash_4_stack_overflow`, then hit a rate limit. Antigravity finished the task on the same branch.
- **What the spec and steering contributed:** The acceptance criteria of Requirements 1–11 and 14.5–14.6, and the decisions table in `requirements.md`, gave the list of `bash_*` goldens to write: one per criterion not already covered. `language.md` kept them to valid syntax.
- **What the hooks / tests caught:** Four real issues, written up in `docs/bugbash.md`: the stack-overflow error pointed at the `FUNCTION` line, `checkSQLInjection` missed a tainted variable built on an earlier line, `.http` scripts rejected empty 204 bodies, and `RIP_MAX_BODY_BYTES` was read before top-level statements ran.
- **What was changed by hand, and why:** 23 more `bash_*` goldens, `docs/bugbash.md`, and a corrected line number in one expected output. The golden suite went from 133 to 158 programs. Merged in PR #31.

## The realtime wave: 20 Kiro tracks at once (Phases 9–11)

Requirements 18–21 add Server-Sent Events, streamed HTTP responses, WebSockets and pub/sub topics. They needed no grammar changes: every feature is one of 24 new built-in functions. That made it possible to split the work by file and build it all at once.

**How it ran:**

1. **Spec first.** Requirements 18–21, design §4.13 and tasks 9.0–11.10 went into `.kiro/specs/rip-basic/` together with `docs/phase9-11-tracks.md`. That file gives each track the files it owns, the rules every track follows, one shared Kiro prompt and the merge order.
2. **Seams, on the Claude Code side (task 9.0).** `rt/realtime.go` holds the stream state machine every track builds on. The compiler registers all 24 built-ins with their final Go signatures, and each one starts as a stub that fails with `?INTERNAL ERROR — <NAME> is not built yet`. After that, no track needed to touch a shared file.
3. **The wave.** 20 tracks, each built by a headless Kiro agent in its own cloud sandbox on its own `kiro/<task>` branch. They all started from the same prompt, with only the track letter and task number changed, and committed between 02:24 and 02:56 UTC on 3 December. Each final commit message ends with that agent's own entry for this log, which is where the entries below come from.
4. **Merge.** The branches were merged in the planned order, the full suite ran in CI on Linux, and the fixes it called for were made on the Claude Code side (listed per task below). Everything landed in PR #74, and CI on `main` is green.

About 11,600 of the 13,500 lines added in PR #74 are Kiro's. The rest are the spec, the 9.0 seams (about 1,400 lines) and the merge fixes.

**The sandbox had no network.** Every agent found it could not download Go 1.26 or the modules in `go.mod`, and each one worked around that differently:

- Tracks C (9.3) and G (10.1) built Go 1.26.0 from source with the sandbox's Go 1.25, cloned the dependencies from GitHub, and pointed a scratch `-modfile` at them. Track C also ran its goldens through the real compiler with `go build -overlay`, and ran track G's pushed `rt/stream.go` against its own golden: 5 passes out of 5.
- Tracks A, B, D, H, K and M tested their code against stand-ins kept outside the repo. Track K wrote a small working RFC 6455 implementation to stand in for `coder/websocket`, and served all its fakes through a file-based GOPROXY so the golden runner could build programs.
- The examples, docs and some test-only tracks could not run anything, and their logs say so plainly.

None of those workarounds were committed. The first real run of the code was CI at merge time, and the "At merge" lines below are what it found.

### 9.1 SSE writer (track A)
- **How it started:** From the four `TODO(task 9.1)` stubs in `rt/sse.go`, on `kiro/9.1-sse`.
- **What the spec and steering contributed:** Requirements 18.1–18.7 and 21.1/21.3 gave the test list directly: headers, JSON or STRING data, one `data:` line per line of text, CR/LF in an event name or id is `?TYPE MISMATCH`, the 15 s ping, the 256-message queue, and an `event: error` frame with no details. `security.md` and design §8 set the injection rule.
- **What the tests caught:** A wrong case in Kiro's own tests, and two frozen tests that the real SSE writer breaks: the `SSEHOLD` row in `TestRealtimeStubs` hung for 10 minutes once `SSEHOLD` really blocked, and `TestRespondAfterStream` expected no error event. Kiro reported both to closeout instead of editing frozen files.
- **What Kiro changed along the way:** The heartbeat became an idle timer (a ping only after 15 s with no writes), and `SSESTART`'s `retry` option also accepts a whole `NUMBER`.
- **At merge:** The two frozen tests were updated as reported, and SSE now attaches its subscriber through `stream.attach` (see 11.1).

### 9.2 Topics, stream registry, limits and shutdown (track B)
- **How it started:** From the 9.0 stubs in `rt/hub.go`, on `kiro/9.2-hub`.
- **What the spec and steering contributed:** Requirements 21.1, 21.2 and 21.5 and design §4.13 fixed the shape: one topic table for the process, a bounded queue per subscriber, 503 over the stream limit, and `closeStreams` before `Shutdown`.
- **What the tests caught:** `hub.go` was tested with `-race` in a scratch package. The first run of the 1,000-subscriber test failed only because the harness ended streams in the middle of a publish.
- **At merge:** The full test run found four things. `PUBLISH`'s event name could carry a line break and start a fake SSE event (track O's tests caught it). A stream opened while shutdown was closing streams could slip past it; it now gets `503 SERVER SHUTTING DOWN`. `rip test` printed the request log among test output. And a test used one channel for two signals.

### 9.3 Stream helpers for `rip test` (track C)
- **How it started:** From the `SSEEVENTS` and `STREAMREQUEST` stubs in `rt/expect_stream.go`. This is the agent that built Go 1.26 from source to get a real test run.
- **What the spec and steering contributed:** Requirement 21.7 gave the surface, and design §4.13 said to cancel the handler's context after the given milliseconds. Reusing `rt/sseparse.go` meant `SSEEVENTS` follows the WHATWG parsing rules. `language.md` and `docs/grammar.md` kept the goldens honest: strings have no `\n` escape, so multi-line SSE text is built with `JSONPARSE`.
- **What the tests caught:** `httptest.ResponseRecorder` cannot be read while a streaming handler is still writing, so `STREAMREQUEST` got its own lock-protected recorder, and `-race` is clean. A one-line NDJSON body came back as a MAP because its content type contains "json". Running the goldens caught an expected output in the wrong order.
- **At merge:** `TestRealtimeBuiltinsBuild` had relied on `SSEEVENTS` still being a stub, and was updated.

### 9.4 Playground host streaming (track D)
- **How it started:** From the two `TODO(task 9.4)` stubs in `rt/playground.go` and the playground's proxy.
- **What the spec and steering contributed:** The 60 s and 5-stream limits, `FlushInterval: -1`, a stream timer in place of the request watchdog, the exact `STREAM OPEN` / `STREAM CLOSED (n messages, d s)` log wording, and three ways to detect a stream. `security.md`'s playground isolation rules kept the watchdog in place for plain requests, with a test that proves it.
- **What the tests caught:** A hang in a watchdog test (the fake sandbox had a nil channel), and a race in the first draft where the request timer could fire while being swapped for the stream timer and cut the stream off. The swap now happens under a lock.
- **Also found:** Existing tests in `server_test.go` already failed under `-race` on Linux before this change. Kiro noted it and left it alone.

### 9.5 Playground front end (track E)
- **How it started:** From track E's row: a new `StreamPanel.tsx`, mounted in `App.tsx`, plus samples and styles.
- **What the spec and steering contributed:** Requirement 21.6 gave the 60 s limit, the live SSE event list and the WebSocket console. The note in `docs/language.md` that `EVERY` is blocked in the playground made the *Live Ticker (SSE)* sample loop on `CONNECTED()` and `SLEEP` instead.
- **What the tests caught:** Nothing ran: npm was blocked too, and the web package has no test runner. The parser and URL helpers are exported so they can be tested later.

### 9.6 Example: live order board (track F)
- **How it started:** From track F's row, which owns only `examples/live-orders/**`.
- **What the spec and steering contributed:** Requirements 18 and 21.1 gave the `SUBSCRIBE` / `PUBLISH` / `SSEHOLD` behaviour and `PUBLISH`'s return count. `language.md` and `security.md` gave `$1` placeholders and configuration only from `ENV`, and the url-shortener example gave the layout.
- **What the tests caught:** Nothing in the sandbox. The example's tests run in CI.

### 10.1 Streamed responses (track G)
- **How it started:** From the three `TODO(task 10.1)` stubs in `rt/stream.go`.
- **What the spec and steering contributed:** Requirements 19.1–19.4 fixed the defaults (200, `text/plain` or `application/x-ndjson`), STRING as-is or JSON, and a flush before each call returns. Design §4.13 had already put headers, the stream slot, the mixing check and abort-on-error in `beginStream`, so `stream.go` stayed a thin layer.
- **What the tests caught:** Kiro's first test names clashed with `TestStreamOutsideHandler` in another file of package `rt`, so all of its tests took a `TestStreamed` prefix. Running them against the stubs confirmed they start red.
- **At merge:** `REQUEST` in `rip test` crashed the whole test run on a streamed response that was cut off after it started. It now returns the partial response, as `STREAMREQUEST` already did.

### 10.2 Outbound streams (track H)
- **How it started:** From the three `TODO(task 10.2)` stubs in `rt/fetchstream.go`.
- **What the spec and steering contributed:** Requirement 19.5 gave the item types, NIL at the end and the 1 MB cap. The tracks doc said to reuse `fetchDialer` and `readSSE` without editing `fetch.go` or `ctx.go`, so open streams are tracked per request and closed through the existing `Ctx.OnFinish` hook.
- **What the tests caught:** 17 unit tests against `httptest` servers, written first: SSE id carry-over, blank NDJSON lines, CRLF, the 1 MB cap at and over the limit, early close reaching the server, cancellation, the dialer hook and timeouts. They passed with `-race` in a scratch package.

### 10.3 Example: MCP server over Streamable HTTP (track I)
- **How it started:** From track I's row, which owns only `examples/mcp-server/**`.
- **What the spec and steering contributed:** Requirements 18, 19 and 21 fixed the built-ins it could use. `language.md` and `security.md` kept the syntax, parameterized SQL and secrets in line.
- **What Kiro decided:** The MCP specification pages returned 403 in the sandbox, so Kiro checked the transport through search. It chose the 2025-11-25 revision, because the task asks for sessions and a `GET /mcp` event stream, which a later revision removes.

### 10.4 Example: streaming export and relay (track J)
- **How it started:** From track J's row, which owns only `examples/stream-relay/**`.
- **What the spec and steering contributed:** The route shapes came from Requirement 19. `security.md` put the upstream URL, its token and the API key in `ENV`, with nothing hard-coded.
- **What Kiro checked by hand:** Its assumptions about how `REQUEST` parses an NDJSON body, how `CONNECTED()` behaves under `rip test`, and `CONST` at the top level.

### 11.1 WebSocket core (track K)
- **How it started:** From the `TODO(task 11.1)` stubs in `rt/ws.go`, with a working RFC 6455 stand-in for `coder/websocket`.
- **What the spec and steering contributed:** Requirements 20.1–20.7 gave the test list one to one: 426 for a request that isn't an upgrade, `RESPOND` and middleware before `WSACCEPT`, close codes 1000/1009/1003/1011, and the 30 s ping. Requirement 21.1 set the 256-message queue and the 1008 eviction, and 21.5 the 1001 on shutdown. `security.md` shaped the 1011 close with no details.
- **What the tests caught:** The race detector found a race in Kiro's own test helper. A new test, `TestWSReceiveAfterClientClosed`, found a real bug: when the client closed, `WSRECEIVE` could return NIL while messages were still waiting.
- **At merge:** CI showed 49 of 50 WebSockets closing with 1001 on shutdown. The one that failed was shut down between the handshake and the moment its subscriber was attached. `stream.attach` and shutdown now share a lock, and whichever runs second closes the subscriber, exactly once. `WSACCEPT` and SSE both attach through it. The `ws_echo` golden moved to 11.2, which adds the test client it uses.

### 11.2 WebSocket client for `rip test` (track L)
- **How it started:** From the four `TODO(task 11.2)` stubs in `rt/expect_ws.go`.
- **What the spec and steering contributed:** Requirement 21.7 and design §4.13: a lazily started `httptest.Server`, NIL on close or timeout, a 2,000 ms default, and `?HTTP ERROR` outside `rip test`.
- **What the tests caught:** Tests were written first against an echo route built directly on `coder/websocket`, so they did not depend on 11.1. Reading the lexer showed that a quote inside a string is `\"`, not `""`, so the golden was fixed. Receiving runs in its own goroutine because `coder/websocket` closes the connection when a read's context times out, which a receive timeout must not do.

### 11.3 WebSocket policy (track M)
- **How it started:** From the two `TODO(task 11.3)` stubs in `rt/ws_policy.go`.
- **What the spec and steering contributed:** Requirements 20.1, 20.5 and 20.6 gave the origin rules, the 64 KB message cap and the 30 s timings. `security.md` pushed origin handling to fail closed: bad or missing `"origins"` allows only the same host.
- **What the tests caught:** Nothing failed. The test table covers suffix tricks (`example.com.evil.test`), scheme mismatches, apex versus wildcard, bad patterns and malformed options.

### 11.4 Example: chat rooms (track N)
- **How it started:** From track N's row, which owns only `examples/chat/**`.
- **What the spec and steering contributed:** `WSACCEPT` after middleware, `SUBSCRIBE` / `PUBLISH` fan-out, and the close when the handler returns gave the handler its shape. Steering: parameterized SQL, secrets from `ENV`, no invented syntax.
- **What Kiro decided:** Browsers cannot send an `Authorization` header on a WebSocket, so the example trades a JWT for a one-time ticket that the socket presents.
- **At merge:** A helper named `Next` was renamed to `NextMessage`, because `NEXT` is a reserved word.

### 11.5 Adversarial tests (track O)
- **How it started:** Test files only, written against the spec before the features existed. Kiro read the other tracks' stubs to learn what the tests could rely on.
- **What the spec and steering contributed:** The attack list: SSE event injection through line breaks, slowloris and slow subscribers, oversized and binary frames, cross-site WebSocket hijacking, the stream cap, shutdown with 500 open streams, and the playground stream deadline. `security.md` gave the rule that error details never reach clients.
- **What the tests caught, once the features merged:** That `PUBLISH`'s event name could inject a fake SSE event (fixed in 9.2).
- **At merge:** The stream-cap tests now wait for the previous test's streams to close, because the stream count is shared across the process and CI saw an occasional 503.

### 11.6 Fuzzing (track P)
- **How it started:** A new fuzz file against the public built-ins, plus three entries in the CI fuzz matrix.
- **What the spec and steering contributed:** Requirement 18.1 (no input to `SSESEND` yields more than one event, and CR/LF in an event name or id is `?TYPE MISMATCH`) and 19.3 (one NDJSON line per `STREAMLINE`) became the properties checked. `sseparse.go`'s WHATWG rules gave the parser's.
- **What Kiro decided:** The encode and NDJSON targets skip on the "not built yet" error, so they passed before tracks A and G merged. They run for 30 s each in CI.

### 11.7 Editor support (track Q)
- **How it started:** 9.0 had already added short `reference.json` entries for all 24 built-ins, so the work was to expand them, add three snippets (an SSE route, a streamed export, a WebSocket loop) and test them in the language server.
- **What the tests caught:** The Go tests could not run, but the extension's node tests passed (20/20). Reading the tests against the helpers caught a wrong position lookup and a wrong "structured mode only" note before commit.
- **What Kiro changed along the way:** Its first examples used `ASSERT`, `SLEEP 1000` and a `subprotocols` option. None of those exist; it corrected them to `EXPECT`, `SLEEP(1000)` and `protocols` from the spec.
- **At merge:** `PUBLISH`'s hover no longer says it only works in a handler, since it works anywhere.

### 11.8 Docs (track R)
- **How it started:** From track R's row: a "Streaming & realtime" chapter in `docs/language.md`, the new `docs/realtime.md` guide, a README section, and the built-in list in `steering/language.md`.
- **What the spec and steering contributed:** Every status code, limit, close code and error text came from Requirements 18–21. `language.md`'s rule against inventing syntax kept every example to existing statements and the 24 built-ins.
- **What Kiro changed along the way:** `USE BEARERJWT("JWT_SECRET")` takes the name of an environment variable, as section 8 of the language docs says, and the examples were fixed to match.

### 11.9 Benchmarks (track S)
- **How it started:** All new files: a load generator with only the standard library, and `bench/realtime/realtime.bas`, a small server to measure.
- **What the spec and steering contributed:** Design §4.13 and Requirements 18–21 gave the routes. Requirement 21.2 (`RIP_MAX_STREAMS`, default 1,000) is why the harness raises the limit.
- **What the tests caught:** The load generator's unit tests run against standard-library stand-in servers and passed under `-race`.
- **Still to do:** The method is in `docs/benchmarks.md`, but the numbers for 10,000 idle SSE streams and 10,000 idle WebSockets haven't been measured on a real server yet.

### 11.10 Acceptance goldens (track T)
- **How it started:** One golden per acceptance criterion of Requirements 18–21 that the other tracks didn't already cover, plus a realtime section in `docs/bugbash.md`.
- **What the spec and steering contributed:** Exact status codes, headers and error bodies from the criteria. Reading the golden runner showed that `.http` bodies must be JSON, so the SSE checks moved into `.test.bas` files using `STREAMREQUEST` and `SSEEVENTS`. `docs/bugbash.md` showed that `RIP_MAX_*` limits can't be set from inside a golden, so 20.5 and 21.2 are covered by the Go tests instead.
- **At merge:** Two names clashed: `events` with an `Events` handler, and `Loop`, a reserved word. One expected error line number was off by one.

## Spec coding vs. vibe coding

**Where the spec carried the work.** The realtime wave could only run because of it. With 20 agents in parallel, no one could explain the design to each one, so everything an agent needed had to be written down: the requirement numbers, design §4.13's table of built-ins, the seams' signatures, and which files each track owns. The agents' logs show it working. Tracks A and K say the requirements gave them their test list directly. Every file Kiro committed is in its track's row of the ownership table. Track A found two frozen tests that its code broke, and it reported them instead of editing them.

**Where steering earned its keep.** `security.md` was behind the decisions that matter most in a server: fail-closed origin checks, no error details in close frames or SSE error events, constant-time key comparison, and redaction in logs. `language.md`'s rule against inventing syntax caught the most likely mistake an agent makes in a language it has never seen. Track Q's first examples used `ASSERT` and `SLEEP 1000`, and the steering is what sent it back to the spec.

**What the spec could not catch.** Most fixes at merge were about the language's own corners: reserved words (`NEXT`, `LOOP`) used as names, and a name clashing with a handler. Those are only found by compiling, and the sandboxes couldn't compile. The one real concurrency bug, a WebSocket shut down before its subscriber was attached, came from the seams' design rather than from a track, and only showed up in CI, in one socket out of 50.

**Where chat was faster.** Short tasks that touched many shared files: the seams, the merge fixes, the CLI and the language server. Splitting those by file ownership would have cost more than it saved.

**What we'd do differently.** Give the agents' sandboxes the Go toolchain and module proxy. Most of the merge fixes were things a single `go test` or `rip check` in the sandbox would have caught. Several agents spent effort building Go from source or writing fakes, and that effort would have been better spent on the task.
