# Implementation Plan — REST in Peace (RIP BASIC)

`P0` = must ship for the demo · `P1` = ship if time allows. Each task lists the requirements it covers.

**[Kiro]** = built in Kiro (see `docs/kiro.md`). Every other task is built with Claude Code. Claude Code sessions never edit the files a Kiro task owns (see `.kiro/steering/structure.md`).

Schedule: Wed 25 Nov → submit on Fri 4 Dec 2026, before 11:00 PM WAT (2:00 PM PT).

Stubs in the code are marked `TODO(task X.Y)`, so `grep -rn "TODO(task 1.2)"` finds the starting point for a task.

## Phase 0 — Scaffold (Wed 25 Nov)

- [x] 0.1 `P0` Repository scaffold: Go module, CLI skeleton, compiler/runtime/build/playground packages, examples, golden test layout, `/.kiro` specs, steering and hooks, MIT license, CI
  - _Requirements: 16.1_
- [x] 0.2 `P0` Set the module path to `github.com/Emmanuelmelvin/rest-in-peace` and push the public repo
  - _Requirements: 16.1_

## Phase 1 — Compiler core (Wed 25 – Fri 27 Nov)

- [x] 1.1 `P0` Lexer with file/line/col positions; keywords; numbers, strings, line numbers; `REM` and `'` comments; mode detection
  - `internal/compiler/lexer`, `internal/compiler/token`
  - _Requirements: 1.1–1.4, 1.6_
- [x] 1.2 `P0` Pratt expression parser: literals, JSON maps and arrays, member/index/call, operator precedence, short-circuit `AND`/`OR`
  - `internal/compiler/parser`, `internal/compiler/ast`
  - _Requirements: 3.5, 3.6, 1.5_
- [x] 1.3 `P0` Structured statements: IF/ELSEIF/ELSE, single-line IF, FOR/FOR EACH, WHILE, DO, SELECT CASE, EXIT
  - _Requirements: 2.1_
- [x] 1.4 `P0` FUNCTION/SUB, params with defaults, locals, CONST, DIM AS TYPE, forward references
  - _Requirements: 3.2, 3.4, 4.1–4.4_
- [x] 1.5 `P0` Go codegen for structured mode: `rt.Value` helpers, native types for typed declarations, `//line` directives, name mangling
  - `internal/compiler/codegen`
  - _Requirements: 3.3, 6.6; design §4.2–4.5_
- [x] 1.6 `P0` Build pipeline: write `.rip/build`, copy embedded `rt`, generate `go.mod` from build info, run `go build`
  - `internal/build`
  - _Requirements: 13; design §4.1_
- [x] 1.7 `P0` Classic mode: labels and native `goto`, GOSUB/RETURN stack, ON…GOTO, duplicate-line replacement
  - _Requirements: 1.6, 2.2, 2.3; design §4.7_
- [x] 1.8 `P0` Classic-style diagnostics with hints, e.g. `?SYNTAX ERROR IN x.bas:3 — expected THEN after IF condition`
  - `internal/compiler/diag`
  - _Requirements: 6.6_
- [x] 1.9 `P0` Golden test runner, and the first 30 golden programs
  - `internal/golden`, `testdata/golden`

## Phase 2 — Runtime (Sat 28 – Sun 29 Nov)

- [x] 2.1 `P0` HTTP server: ROUTE/CALL/GOSUB, `:params` and `*`, `req`, RESPOND, RETURN-as-response, 404 realm message, body cap, invalid-JSON 400
  - `rt/app.go`, `rt/request.go`
  - _Requirements: 7.1–7.6, 7.8, 7.9_
- [x] 2.2 `P0` TRY/CATCH/FINALLY, THROW, HTTPERROR, the RESPOND signal, panic-to-response mapping with request IDs
  - _Requirements: 6.1–6.7_
- [x] 2.3 `P0` USE middleware with path scoping; APIKEY, CORS, REQUESTLOG · **[Kiro: `rt/middleware.go`]**
  - _Requirements: 8.1–8.3_
- [x] 2.4 `P0` ENV/ENVREQUIRE, `.env` in dev, LOG via slog with redaction, PRINT · **[Kiro]**
  - _Requirements: 10.1–10.5_
- [x] 2.5 `P0` DECIMAL (shopspring/decimal): arithmetic, comparisons, ROUND, JSON · **[Kiro]**
  - _Requirements: 3.7_
- [x] 2.6 `P0` Classic per-request GOSUB stack and per-program mutex
  - _Requirements: 7.10_
- [x] 2.7 `P1` ROUTE GROUP; RATELIMIT, BEARERJWT · **[Kiro: `rt/middleware.go`]**
  - _Requirements: 7.7, 8.3_
- [x] 2.8 `P1` Runtime type checks for `AS <TYPE>` on dynamic boundaries
  - _Requirements: 3.2_
- [x] 2.9 `P1` Graceful shutdown, `/_health`
  - _Requirements: 14.5, 14.6_

## Phase 3 — Data & modules (Mon 30 Nov – Tue 1 Dec)

- [x] 3.1 `P0` DBCONNECT, SQL/SQLONE/SQLEXEC for pgx and modernc SQLite; `$n` placeholders on both; NUMERIC → DECIMAL
  - `rt/db.go`
  - _Requirements: 9.1–9.3, 9.7_
- [x] 3.2 `P0` TRANSACTION block bound to `Ctx`, with commit/rollback semantics
  - _Requirements: 9.5_
- [x] 3.3 `P0` `rip migrate` · **[Kiro]**
  - _Requirements: 9.6_
- [x] 3.4 `P0` IMPORT/EXPORT between `.bas` files, resolution, export checks
  - _Requirements: 5.1–5.3_
- [x] 3.5 `P0` IMPORT FROM GO: go/packages loading, typed call conversion, error results, `context.Context` injection, Host values, `NEW()`
  - _Requirements: 5.4–5.7; design §4.10_
- [x] 3.6 `P1` SQL injection compile warning · **[Kiro]**
  - _Requirements: 9.4_
- [x] 3.7 `P1` FETCH with timeout · **[Kiro]**
  - _Requirements: 11.1_

## Phase 4 — CLI & tests (Tue 1 Dec)

- [x] 4.1 `P0` `rip new`, `rip dev` (watch, rebuild, restart), `rip run`, `rip build` (static binary, cross-compile)
  - _Requirements: 13_
- [x] 4.2 `P0` TEST/EXPECT/REQUEST and `rip test` (SQLite `:memory:`, `.env.test`, non-zero exit on failure)
  - _Requirements: 12.1–12.4_
- [x] 4.3 `P1` `rip check`; shared-state warning; `SHARED` · **[Kiro: shared-state warning and `SHARED`]**
  - _Requirements: 13, 14.4_

## Phase 5 — Showcase & playground (Wed 2 – Thu 3 Dec)

- [x] 5.1 `P0` Invoicing API example, migrations and tests; deploy the binary with Postgres
  - `examples/invoicing`
  - _Requirements: 16.2_
- [x] 5.2 `P0` Playground: editor, RUN → live URL, SSE logs, request tester
  - `cmd/playground`, `internal/playground`, `playground/web`
  - _Requirements: 15.1, 15.3_
- [x] 5.3 `P0` Process isolation, memory and time caps, watchdog, loop guards, interop allowlist, FETCH SSRF guard
  - _Requirements: 15.4, 15.5, 11.2_
- [x] 5.4 `P0` CRT theme and samples · **[Kiro]**
  - _Requirements: 15.6, 15.7_
- [ ] 5.5 `P1` Secrets panel
  - _Requirements: 15.2_
- [x] 5.6 `P1` Benchmark (req/s, idle RSS, binary size) and publish the numbers
  - _Requirements: 14.1, 14.2_

## Phase 6 — Polish & submit (Thu 3 – Fri 4 Dec)

- [x] 6.1 `P0` README: pitch, quick start, language reference, invoicing walkthrough
- [x] 6.2 `P0` Bug bash against the acceptance criteria; golden suite ≥ 80 programs · **[Kiro: acceptance-criteria goldens `bash_*`]**
- [ ] 6.3 `P0` Kiro usage write-up (`docs/kiro.md`)
- [ ] 6.4 `P0` Demo video under 3 min on YouTube
- [ ] 6.5 `P0` Submit on Devpost **before Fri 4 Dec, 11:00 PM WAT**
- [x] 6.6 `P1` VS Code / Kiro extension with a TextMate grammar for `.bas` highlighting

## Phase 7 — Node-style Runtime Standard Library (Tier 1)

- [x] 7.1 `P0` File system & path built-ins: `READFILE`, `WRITEFILE`, `APPENDFILE`, `FILEEXISTS`, `DELETEFILE`, `MKDIR`, `READDIR`, `FILESTAT`, `PATHJOIN`, `DIRNAME`, `BASENAME`, `EXTNAME` (FS I/O blocked in playground mode)
  - `rt/fs.go`, `rt/fs_test.go`
- [x] 7.2 `P0` OS & process built-ins: `CWD`, `ARGS`, `PID`, `PLATFORM`, `HOSTNAME`, `CPUS`, `EXEC` (with timeout & output cap; blocked in playground mode)
  - `rt/os.go`, `rt/os_test.go`
- [x] 7.3 `P0` Crypto, date/time & core data utilities: `UUID`, `RANDOMHEX`, `HASH`, `HMAC`, `HASHPASSWORD`, `VERIFYPASSWORD`, `BASE64ENCODE`, `BASE64DECODE`, `NOW`, `UNIXTIME`, `UNIXMS`, `FORMATDATE`, `PARSEDATE`, `JSONPARSE`, `JSONSTRINGIFY`, `SPLIT`, `JOIN`, `REPLACE`, `CONTAINS`, `STARTSWITH`, `ENDSWITH`, `INDEXOF`, `KEYS`, `VALUES`, `PUSH`, `POP`, `SLICE`, `SORT`, `REGEXMATCH`, `REGEXREPLACE`
  - `rt/crypto.go`, `rt/time.go`, `rt/data.go` (+ tests)
- [x] 7.4 `P0` Concurrency & timers: `SLEEP(ms)`, `SPAWN Fn(args...)`, `EVERY ms CALL Fn` (stopped on graceful shutdown), `PARALLEL ... END PARALLEL`
  - `rt/concurrency.go`, `internal/compiler/{token,ast,parser,check,codegen}` (+ tests)
- [x] 7.5 `P0` Compiler wiring, golden tests (`testdata/golden/structured/tier1_*`), and `docs/language.md` documentation for Phase 7 built-ins and concurrency statements

## Phase 8 — Language maturity (Sun 29 Nov – Thu 3 Dec, alongside Phase 6)

These turn RIP from a working transpiler into a language people can keep using. They cover Requirement 17.

Phase 6 wins any clash: 6.4 (video) and 6.5 (Devpost) are protected on Fri 4 Dec. Anything in Phase 8 that isn't green by Thu 3 Dec, 6 PM WAT stays on its branch, and the README lists it as in progress.

Order: 8.2 (Sun 29) → 8.1 (Mon 30) → 8.4 (Tue 1 – Wed 2) → 8.3 (Wed 2) → 8.5 and 8.6 (Thu 3, if time allows). Fuzzing is cheap and makes the rest safer, and recovery is what the language server needs.

- [x] 8.1 `P0` Error recovery beyond the first failing stage
  - Today the parser already recovers per statement line (at most one error per line), but `internal/compiler/compiler.go` stops before `check.Check` if any file has a parse error, and a missing `END IF`/`NEXT`/`END FUNCTION` can cascade into errors on every later line.
  - Recover at block boundaries (resync on the matching `END …` or the next `FUNCTION`/`SUB`), run the checker on the files that parsed cleanly, and cap the output (e.g. 20 diagnostics, then `…and N more`).
  - Done when: a file with one syntax error and one undefined variable reports both; a missing `END IF` produces one error, not dozens. New goldens `testdata/golden/errors/recover_*`.
  - `internal/compiler/parser`, `internal/compiler/compiler.go`, `internal/compiler/diag`
  - _Requirements: 17.1–17.3_
- [x] 8.2 `P0` Grammar spec and fuzzing
  - Write the grammar down (EBNF) in a new `docs/grammar.md`, checked by `TestGrammarDoc` (every lexer keyword appears, every rule is defined and used). It is the reference `language.md` steering points to.
  - Add native Go fuzz targets: `FuzzLex`, `FuzzParse` and `FuzzCompile` (lex → parse → check → codegen, no `go build`), seeded from `testdata/golden/**/*.bas`. The invariant: no panics, and every failure is a `diag` with a position.
  - Run a short fuzz pass in CI (`-fuzztime=30s` per target) and commit any crashers to `testdata/fuzz/`.
  - `internal/compiler/{lexer,parser}/*_fuzz_test.go`, `internal/compiler/compiler_fuzz_test.go`, `.github/workflows/ci.yml`
  - _Requirements: 17.4, 17.5_
- [x] 8.3 `P1` Compile-time type mismatches
  - Codegen already infers static types (literals, typed DIMs, CONSTs, typed parameters, FUNCTION results, built-in results, arithmetic on those) to emit native Go types. Wherever it emits a runtime check (`rt.AsStr`, `rt.CheckMap`, …) or an operator helper (`rt.Sub`, `rt.Lt`, …) that is certain to fail on what it knows, it now reports `?TYPE MISMATCH ERROR` instead. DECIMAL arithmetic results and AS MAP / AS ARRAY values and results are tracked too. Untyped and dynamic values keep their runtime checks.
  - `TestBinaryRulesMatchRuntime`, `TestNegRuleMatchesRuntime` and `TestBoundaryRulesMatchRuntime` run the real `rt` on every pair of kinds: a compile error only when every sample fails (sound), and every always-failing pair reported (complete).
  - Goldens `errors/typecheck_*` and `structured/typecheck_dynamic_ok`; `typed_boundaries` and `type_mismatch_map` now route their deliberate runtime mismatches through untyped variables.
  - Not covered: `SHARED DIM` assignments (`codegen/shared.go` is a Kiro file).
  - `internal/compiler/codegen/types.go`, `expr.go`, `structured.go`
  - _Requirements: 17.6_
- [ ] 8.6 `P1` Native Go types for inferred locals
  - Untyped locals stay `rt.Value` even when every assignment has one type. Infer a local's type from all its assignments in a function and, when they agree, declare it as the native Go type, so arithmetic compiles to plain Go operators.
  - Done when: all goldens pass unchanged and `bench/` shows a measurable gain on a CPU-bound sample.
  - `internal/compiler/codegen`
  - _Requirements: 17.9_
- [x] 8.4 `P1` Language server (`rip lsp`)
  - A Language Server Protocol server over stdio that reuses the compiler's lexer, parser and checker, so the editor and `rip check` always agree: diagnostics on change, hover, go-to-definition, document symbols, and completion of in-scope names, built-ins and imported Go package members.
  - Switch `editors/vscode` to a language client that starts `rip lsp`, keeping the TextMate grammar for highlighting and the regex-based providers as a fallback when the rip CLI is not installed. Hover and completion docs live in `editors/vscode/src/reference.json`, which `rip lsp` embeds.
  - Depends on 8.1: the server is only useful if a half-typed file still produces a tree.
  - New `internal/lsp` package, `internal/cli/lsp.go`, `editors/vscode/src/extension.js`
  - _Requirements: 17.7_
- [ ] 8.5 `P1` Incremental compilation for `rip dev`
  - Every save regenerates all Go files and rebuilds. Measure first (`rip dev` save → READY on `examples/invoicing`), then cache per file: skip lex/parse/check for `.bas` files whose content hash and imports haven't changed, skip regenerating Go for unchanged files, and copy the embedded `rt` once per RIP version rather than once per build.
  - Done when: an unchanged rebuild does no codegen, and a one-line edit's rebuild time is published next to the cold build time in `docs/benchmarks.md`.
  - `internal/build`, `internal/compiler/compiler.go`, `internal/cli/watch.go`
  - _Requirements: 17.8_

## Phases 9–11 — Realtime: SSE, streamed HTTP, WebSockets

These cover Requirements 18–21 (design §4.13). There are no grammar changes: every feature is a built-in function, so the work splits into **one seams task (9.0) and then 19 tracks that run in parallel**, each owning its own files. The track table, rules, Kiro prompts and merge order are in [`docs/phase9-11-tracks.md`](../../../docs/phase9-11-tracks.md).

Phase 6 still wins any clash: 6.4 (video) and 6.5 (Devpost) are protected. A track that isn't green and merged by the wave cut-off stays on its branch, and the README lists it as in progress.

Every task below is **[Kiro]** except 9.0, which edits frozen shared files (`go.mod`, `app.go`, `ctx.go`, `expr.go`) and so must land alone, before the wave.

## Phase 9 — Server-Sent Events

- [ ] 9.0 `P0` Realtime seams (serial, lands before every other Phase 9–11 task)
  - Pin `github.com/coder/websocket` in `go.mod`, `go.sum` and `internal/build/deps.go`, and make sure playground builds can download it.
  - `rt/realtime.go` in full: the `stream` type, the `subscriber` interface, `c.beginStream`, `c.finishStream`, `c.requireHandler`, `Connected`; the new `Ctx` fields set in `serveRequest`; `serveRequest` handing streams to `finishStream`; `serveOn` calling `a.closeStreams()` before `srv.Shutdown`.
  - `rt/sseparse.go` in full: the SSE line parser (+ `_test.go`).
  - Stub files with the final signatures and `TODO(task X.Y)` bodies that panic `?INTERNAL ERROR — <NAME> is not built yet`: `rt/sse.go`, `rt/hub.go`, `rt/stream.go`, `rt/fetchstream.go`, `rt/ws.go`, `rt/ws_policy.go`, `rt/expect_stream.go`, `rt/expect_ws.go`, plus the `playgroundStreamDeadline`/`playgroundStreamLimit` stubs in `rt/playground.go`.
  - `internal/compiler/codegen/realtime.go` and the `builtins` map in `internal/compiler/check/check.go` register all 24 built-ins, with short `reference.json` entries so `TestReferenceCoversBuiltins` passes (design §4.13 table) and reject them in classic mode. Add goldens `errors/realtime_classic_*`.
  - Done when: `go vet ./...` and every existing test pass, and a structured program that calls each built-in compiles and fails at runtime with the not-built-yet error.
  - _Requirements: 21.3, 21.4, 21.5_
- [ ] 9.1 `P0` SSE writer · **[Kiro]**: `SSESTART`, `SSESEND`, `SSEHOLD`, 15 s `: ping` heartbeat, `sseWriteError`, the SSE subscriber (queue + writer goroutine)
  - `rt/sse.go`, `rt/sse_test.go`, goldens `testdata/golden/structured/sse_*.test.bas`
  - _Requirements: 18.1–18.7_
- [ ] 9.2 `P0` Topics, stream registry, limits, shutdown · **[Kiro]**: `SUBSCRIBE`, `UNSUBSCRIBE`, `PUBLISH`, `acquireStreamSlot` (`RIP_MAX_STREAMS`), `registerConn`, `App.closeStreams`, slow-subscriber eviction
  - `rt/hub.go`, `rt/hub_test.go` (include a `-race` test with 1,000 subscribers and concurrent publishers), goldens `testdata/golden/structured/hub_*.test.bas`
  - _Requirements: 21.1, 21.2, 21.5_
- [ ] 9.3 `P0` Stream helpers for `rip test` · **[Kiro]**: `SSEEVENTS`, `STREAMREQUEST`
  - `rt/expect_stream.go`, `rt/expect_stream_test.go`, goldens `testdata/golden/structured/streamtest_*.test.bas`
  - _Requirements: 21.7_
- [ ] 9.4 `P0` Playground host streaming · **[Kiro]**: stream detection in the proxy, `FlushInterval: -1`, a 60 s stream context instead of the watchdog, WebSocket upgrade passthrough, `STREAM OPEN/CLOSED` log lines, `playgroundStreamDeadline` and `playgroundStreamLimit` (5)
  - `internal/playground/proxy.go`, new `internal/playground/stream_test.go`, `rt/playground.go` (the two stream functions only), `rt/playground_test.go`
  - _Requirements: 21.6_
- [ ] 9.5 `P1` Playground front end · **[Kiro]**: live SSE event list and a WebSocket console in the request tester; samples *Live Ticker (SSE)* and *Chat Room (WebSocket)*
  - new `playground/web/src/StreamPanel.tsx`, `playground/web/src/App.tsx` (mounting it), `playground/web/src/samples.ts`, `playground/web/src/styles.css`
  - _Requirements: 21.6_
- [ ] 9.6 `P1` Example: live order board (SSE) · **[Kiro]**: `POST /orders` writes to SQLite and `PUBLISH`es, `GET /orders/live` streams, `GET /` serves a small HTML page, with tests
  - `examples/live-orders/**`
  - _Requirements: 18, 21.1_

## Phase 10 — Streamed HTTP

- [ ] 10.1 `P0` Streamed responses · **[Kiro]**: `STREAMSTART`, `STREAMWRITE`, `STREAMLINE`, the mixing check with SSE, HEAD handling, abort on error
  - `rt/stream.go`, `rt/stream_test.go`, goldens `testdata/golden/structured/stream_*.test.bas`
  - _Requirements: 19.1–19.4_
- [ ] 10.2 `P0` Outbound streams · **[Kiro]**: `FETCHOPEN`, `FETCHNEXT`, `FETCHCLOSE`, using the `fetchDialer` transport hook from `rt/fetch.go` (read it, don't edit it), `readSSE` from `rt/sseparse.go`, the 1 MB item cap, and auto-close at request end
  - `rt/fetchstream.go`, `rt/fetchstream_test.go`, goldens `testdata/golden/structured/fetchstream_*.test.bas`
  - _Requirements: 19.5_
- [ ] 10.3 `P1` Example: MCP server over Streamable HTTP · **[Kiro]**: `POST /mcp` JSON-RPC (`initialize`, `tools/list`, `tools/call`), answering with JSON or SSE depending on `Accept`, `Mcp-Session-Id`, `GET /mcp` for server-to-client events; checked against the current MCP specification, with tests
  - `examples/mcp-server/**`
  - _Requirements: 18, 19_
- [ ] 10.4 `P1` Example: streaming export and relay · **[Kiro]**: `GET /export.ndjson` streams SQL rows with `STREAMLINE`; `GET /relay` reads an upstream SSE stream with `FETCHOPEN`/`FETCHNEXT` and re-sends it with `SSESEND`. The upstream URL comes from `ENV`; nothing is hard-coded.
  - `examples/stream-relay/**`
  - _Requirements: 19_

## Phase 11 — WebSockets & realtime hardening

- [ ] 11.1 `P0` WebSocket core · **[Kiro]**: `WSACCEPT`, `WSRECEIVE`, `WSSEND`, `WSCLOSE`, `WSID`, the per-connection writer, the 30 s ping, `wsCloseError`, the WebSocket subscriber
  - `rt/ws.go`, `rt/ws_test.go`, goldens `testdata/golden/structured/ws_*.test.bas`
  - _Requirements: 20.1–20.7_
- [ ] 11.2 `P0` WebSocket client for `rip test` · **[Kiro]**: `WSCONNECT`, `WSCLIENTSEND`, `WSCLIENTRECEIVE`, `WSCLIENTCLOSE` over a lazily started `httptest.Server`
  - `rt/expect_ws.go`, `rt/expect_ws_test.go`, goldens `testdata/golden/structured/wstest_*.test.bas`
  - _Requirements: 21.7_
- [ ] 11.3 `P0` WebSocket policy · **[Kiro]**: origin matching (same-origin by default, `"origins"` patterns), subprotocols, `RIP_WS_MAX_MESSAGE_BYTES`, keepalive timings
  - `rt/ws_policy.go`, `rt/ws_policy_test.go`
  - _Requirements: 20.1, 20.5, 20.6_
- [ ] 11.4 `P1` Example: chat rooms · **[Kiro]**: WebSocket chat with rooms via `SUBSCRIBE`/`PUBLISH`, history in SQLite, `BEARERJWT` on the socket, an HTML client, with tests
  - `examples/chat/**`
  - _Requirements: 20, 21.1_
- [ ] 11.5 `P0` Adversarial tests · **[Kiro]**: SSE event injection through newlines, slowloris and slow subscribers, oversized and binary frames, cross-site WebSocket hijacking, the stream cap, shutdown with 500 open streams, playground stream deadline. Test files only: they are written against the spec and turn green as tracks merge.
  - new `rt/realtime_security_test.go`, new `internal/playground/realtime_security_test.go`
  - _Requirements: 18.1, 20.1, 20.5, 21.1, 21.2, 21.5, 21.6_
- [ ] 11.6 `P1` Fuzzing · **[Kiro]**: `FuzzSSEEncode` (no input yields an extra event), `FuzzSSEParse`, `FuzzNDJSONLine`; add them to the CI fuzz step (`-fuzztime=30s` each)
  - new `rt/realtime_fuzz_test.go`, `.github/workflows/ci.yml` (the fuzz matrix entries only)
  - _Requirements: 17.4, 18.1_
- [ ] 11.7 `P1` Editor support · **[Kiro]**: hover and completion docs for all 24 built-ins, snippets for an SSE route, a streamed export and a WebSocket loop
  - `editors/vscode/src/reference.json`, new `editors/vscode/snippets/realtime.json`, `editors/vscode/package.json` (`contributes.snippets` only), new `internal/lsp/realtime_test.go`
  - _Requirements: 17.7_
- [ ] 11.8 `P0` Docs · **[Kiro]**: a "Streaming & realtime" chapter in `docs/language.md`, new `docs/realtime.md` (guide and recipes), a README section, and the built-in list in `.kiro/steering/language.md`
  - `docs/language.md`, new `docs/realtime.md`, `README.md` (the realtime section only), `.kiro/steering/language.md` (the built-ins list only)
  - _Requirements: 18–21_
- [ ] 11.9 `P1` Benchmarks · **[Kiro]**: idle RSS per 10,000 SSE streams and per 10,000 WebSockets, `PUBLISH` fan-out latency to 1,000 subscribers, WebSocket echo messages/s; publish the numbers
  - new `bench/realtime/**`, `docs/benchmarks.md` (a new section)
  - _Requirements: 14.1_
- [ ] 11.10 `P0` Acceptance goldens · **[Kiro]**: one golden per acceptance criterion of Requirements 18–21 that the other tracks' goldens don't already cover, including `CORS` + SSE, `BEARERJWT` + WebSocket, `RESPOND` before and after a stream, `TRANSACTION` inside a stream, `PUBLISH` from `EVERY`
  - new `testdata/golden/*/rtbash_*`, `docs/bugbash.md` (a new section)
  - _Requirements: 18–21_
