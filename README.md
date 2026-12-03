<p align="center">
  <img src="docs/assets/hero-banner.jpg" alt="REST in Peace — RIP BASIC: A 1975 language, raised from the grave for production backends." width="100%" />
</p>

<p align="center">
  <a href="https://go.dev/dl/"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.26+" /></a>
  <img src="https://img.shields.io/badge/Kiroween%202026-Resurrection-39ff88?style=for-the-badge&labelColor=0d1117" alt="Kiroween 2026 — Resurrection" />
  <img src="https://img.shields.io/badge/Static%20Binary-10.8%20MiB-1f2937?style=for-the-badge&labelColor=0d1117" alt="Static Binary 10.8 MiB" />
  <img src="https://img.shields.io/badge/Idle%20RAM-~9%20MiB-1f2937?style=for-the-badge&labelColor=0d1117" alt="Idle RAM ~9 MiB" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-39ff88?style=for-the-badge&labelColor=0d1117" alt="MIT License" /></a>
</p>

<p align="center">
  <a href="#-quick-start">Quick start</a> ·
  <a href="#-a-real-api-in-20-lines">A real API</a> ·
  <a href="#-everything-a-backend-needs">Features</a> ·
  <a href="#-how-it-works">How it works</a> ·
  <a href="#-benchmarks">Benchmarks</a> ·
  <a href="docs/language.md">Language reference</a> ·
  <a href="https://emmanuelmelvin.github.io/rest-in-peace/"><strong>Docs site</strong></a>
</p>

---

<h3 align="center">Your first programming language just got a job in production.</h3>

This is a web server:

```basic
10 ROUTE GET "/hello" GOSUB 100
20 SERVE
100 RESPOND 200, {"message": "HELLO WORLD"}
```

```console
$ rip run hello.bas
READY. listening on :8080

$ curl localhost:8080/hello
{"message":"HELLO WORLD"}
```

Line numbers. `GOSUB`. A `READY.` prompt. And underneath it, **native Go**: that program compiles to one static binary of about 10 MB that idles at about 9 MB of RAM and serves around **6,600 requests a second on a single core**, level with a hand-written Go `net/http` server.

**RIP BASIC** (*REST in Peace*) is BASIC, raised from the grave for backend work. You get routes, JSON, Postgres and SQLite, transactions, exact money math, middleware, goroutines, tests and every Go package, in a language you could read when you were nine.

> [!TIP]
> Line numbers are optional. Most people write the structured style below, and the `GOTO` style still compiles to a real Go `goto`.

---

## 🧟 A real API in 20 lines

A database, validation, money math, logging, rate limiting and clean JSON errors:

```basic
DBCONNECT ENV("DATABASE_URL", "sqlite://:memory:")
SQLEXEC("CREATE TABLE IF NOT EXISTS souls (id INTEGER PRIMARY KEY, name TEXT, fee TEXT)")

USE REQUESTLOG()
USE RATELIMIT(120)

ROUTE POST "/souls"     CALL Bury
ROUTE GET  "/souls/:id" CALL Haunt
SERVE

FUNCTION Bury(req)
  IF req.body.name = NIL THEN THROW HTTPERROR(422, "A SOUL NEEDS A NAME")
  LET fee = ROUND(DECIMAL("199.99") * DECIMAL("1.075"), 2)
  LET soul = SQLONE("INSERT INTO souls (name, fee) VALUES ($1, $2) RETURNING id, name, fee", req.body.name, STR(fee))
  RESPOND 201, soul
END FUNCTION

FUNCTION Haunt(req)
  LET soul = SQLONE("SELECT id, name, fee FROM souls WHERE id = $1", req.params.id)
  IF soul = NIL THEN THROW HTTPERROR(404, "NO ONE IS BURIED HERE")
  RETURN soul
END FUNCTION
```

```console
$ curl -X POST localhost:8080/souls -d '{"name": "VLAD"}'
{"id":1,"name":"VLAD","fee":"214.99"}

$ curl localhost:8080/souls/99
{"error":"NO ONE IS BURIED HERE"}

$ curl -X POST localhost:8080/souls -d '{}'
{"error":"A SOUL NEEDS A NAME"}
```

And the tests, also written in BASIC. They call the app in-process, with no port, no mocks and no extra test runner:

```basic
' tests/souls.test.bas
TEST "BURIES A SOUL AND FINDS IT AGAIN"
  LET dug = REQUEST("POST", "/souls", {"name": "VLAD"})
  EXPECT dug.status = 201
  EXPECT dug.body.fee = "214.99"

  LET found = REQUEST("GET", "/souls/" & dug.body.id)
  EXPECT found.body.name = "VLAD"
END TEST

TEST "REFUSES A NAMELESS SOUL"
  EXPECT REQUEST("POST", "/souls", {}).status = 422
END TEST
```

```console
$ rip test
PASS  BURIES A SOUL AND FINDS IT AGAIN
PASS  REFUSES A NAMELESS SOUL

2 TESTS: 2 PASSED, 0 FAILED
```

`rip build` turns the whole thing, SQLite driver included, into one file you can `scp` to a server. The server doesn't need Go, `rip` or your source code.

---

## ⚡ Quick start

You need [Go 1.26+](https://go.dev/dl/) to compile. The binaries you build need nothing.

Install `rip` with one line:

```sh
# macOS and Linux
curl -fsSL https://raw.githubusercontent.com/Emmanuelmelvin/rest-in-peace/main/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/Emmanuelmelvin/rest-in-peace/main/install.ps1 | iex
```

Or with Go: `go install github.com/Emmanuelmelvin/rest-in-peace/cmd/rip@latest`. Prebuilt binaries with checksums are on the [releases page](https://github.com/Emmanuelmelvin/rest-in-peace/releases). Full instructions are on the [install page](https://emmanuelmelvin.github.io/rest-in-peace/guide/install).

Then:

```sh
rip new shop && cd shop
rip dev                       # READY. listening on :8080, rebuilds when you save
curl localhost:8080/hello     # {"message":"HELLO WORLD"}
rip test                      # runs tests/*.test.bas against SQLite :memory:
rip build                     # dist/shop, one static binary
```

From a clone of this repository:

```sh
go run ./cmd/rip run examples/hello.bas
go test ./...
```

For VS Code, install the extension in [`editors/vscode`](editors/vscode). It starts `rip lsp` for errors as you type, hover, go to definition and completion, including the members of Go packages you import.

---

## 🪦 Everything a backend needs

### 💰 Money math that adds up

Floats are wrong for money. `DECIMAL` is exact, and it goes out as a JSON string that keeps its scale (`"64.47"`, never `64.47000000001`).

```basic
PRINT 0.1 + 0.2                           ' 0.30000000000000004
PRINT DECIMAL("0.1") + DECIMAL("0.2")     ' 0.3

LET subtotal = DECIMAL("19.99") * 3
LET tax      = ROUND(subtotal * DECIMAL("0.075"), 2)
PRINT subtotal + tax                      ' 64.47
```

### 🗄️ SQL with transactions that roll back on their own

Postgres and SQLite, with `$1` placeholders on both. A `TRANSACTION` commits when the block ends and rolls back if any error escapes it, including one thrown deep inside a function it calls.

```basic
SUB Transfer(src, dst, amount)
  TRANSACTION
    SQLEXEC("UPDATE accounts SET balance = balance - $1 WHERE id = $2", amount, src)
    SQLEXEC("UPDATE accounts SET balance = balance + $1 WHERE id = $2", amount, dst)
    IF SQLONE("SELECT balance FROM accounts WHERE id = $1", src).balance < 0 THEN THROW HTTPERROR(409, "INSUFFICIENT FUNDS")
  END TRANSACTION
END SUB
```

Join request input into SQL by hand and the compiler stops you before it ships:

```basic
RETURN SQL("SELECT * FROM souls WHERE name = '" & req.query.q & "'")
```

```text
?INJECTION RISK WARNING IN main.bas:6 — use $1 placeholders
```

Migrations (`rip migrate`) and helpers such as `DBINSERT`, `DBFIND` and `DBUPDATE` are built in too.

### 🔌 Every Go package is a BASIC library

Import the Go standard library or anything from GitHub. Go errors become BASIC errors you can catch.

```basic
IMPORT strings FROM GO "strings"
IMPORT url     FROM GO "net/url"
IMPORT uuid    FROM GO "github.com/google/uuid"

PRINT strings.Repeat("BOO! ", 3)                              ' BOO! BOO! BOO!
PRINT url.Parse("https://crypt.example/graves?id=13").Host    ' crypt.example
PRINT uuid.NewString()
```

The standard library works as is. For a third-party package, `go get` it into the project's `go.mod` first.

### 🧵 Concurrency in plain words

Each request already runs on its own goroutine. When you want more, say so:

```basic
PARALLEL
  a = Summon("CASPER")      ' each one sleeps 500 ms...
  b = Summon("VLAD")
  c = Summon("BORIS")
END PARALLEL                ' ...and all three are done in 500 ms, not 1500

EVERY 60000 CALL SweepGraveyard        ' a background job on a timer
SPAWN SendCondolences(req.body.email)   ' in a handler: fire and forget, with panic recovery
```

`SHARED DIM visits AS INTEGER` gives you a counter that's safe across requests. If you change a plain global from a handler, you get a warning about the data race.

### 🛡️ Middleware in one line each

```basic
USE REQUESTLOG()
USE CORS({"origins": ENV("CORS_ORIGIN", "*")})
USE RATELIMIT(120)
USE APIKEY("API_KEY") ON "/v1/*"        ' constant-time comparison
USE BEARERJWT("JWT_SECRET") ON "/me/*"  ' HS256, expiry checked
```

`LOG` writes structured JSON and blanks out `password`, `token`, `apiKey`, `authorization` and `secret` at any depth, so secrets don't end up in your logs.

### 🔍 Types when you want them, checked before you run

Leave variables untyped and BASIC stays as loose as you remember it. Declare a type and it compiles to a native Go `int64`, `float64`, `string` or `bool`. Mistakes the compiler can prove are reported by `rip check`, and in your editor as you type:

```basic
DIM total AS INTEGER = 10
total = "ten"
```

```text
?TYPE MISMATCH ERROR IN main.bas:2 — TOTAL is AS INTEGER, but this is a STRING — use VAL() to read a number from text
```

### 💀 Errors in BASIC, never a Go stack trace

Every error, from the compiler or at runtime, points to your `.bas` file and line and tells you what to do about it:

```text
?SYNTAX ERROR IN main.bas:1 — expected THEN after IF condition
?NIL ACCESS ERROR IN main.bas:2 — cannot read "name" of NIL — check the value exists before using it
```

Inside a handler, `THROW HTTPERROR(404, "...")` becomes that response. Anything unexpected becomes a `500` with a `requestId` and no internal details. And an infinite `GOTO` loop in the playground gets the treatment it deserves:

```text
508 {"error": "TRAPPED IN AN ETERNAL GOTO LOOP"}
```

### 📡 Streaming and realtime, still just functions

Server-Sent Events, streamed responses and WebSockets are built-in functions. There's no new syntax:

```basic
ROUTE GET "/events" CALL Events
ROUTE POST "/notify" CALL Notify
SERVE

FUNCTION Events(req)
  SUBSCRIBE("news")        ' starts the SSE stream
  SSEHOLD()                ' forwards topic messages until the client leaves
END FUNCTION

FUNCTION Notify(req)
  RETURN {"delivered": PUBLISH("news", req.body, "headline")}
END FUNCTION
```

`SSESEND`, `STREAMLINE` (NDJSON exports), `FETCHOPEN` (read another API's stream) and `WSACCEPT`/`WSRECEIVE`/`WSSEND` cover the rest. WebSockets accept only same-origin browsers by default, `SSESEND` can't be tricked into sending a fake event, and `RIP_MAX_STREAMS` caps open streams. Topics live in one process's memory. See the [realtime guide](docs/realtime.md).

### 🔋 Batteries included

No package hunt for everyday work:

```basic
LET hash = HASHPASSWORD("hunter2")          ' PBKDF2-SHA256 with a random salt
PRINT VERIFYPASSWORD("hunter2", hash)       ' TRUE
PRINT HASH("sha256", "rest in peace")
PRINT SORT(SPLIT("vlad,casper,boris", ",")) ' ["boris","casper","vlad"]
PRINT FORMATDATE(NOW(), "DATE")             ' 2026-11-30

LET rates = FETCH("https://api.example.com/rates?base=EUR")
IF rates.status = 200 THEN PRINT rates.body.rates.USD
```

There's also `UUID`, `HMAC`, `BASE64ENCODE`, `JSONPARSE`, `REGEXMATCH`, files (`READFILE`, `WRITEFILE`, `READDIR`), processes (`EXEC`, `ENV`, `ARGS`) and more. They're all in the [language reference](docs/language.md#built-in-functions).

---

## 🔧 How it works

<p align="center">
  <img src="docs/assets/architecture.jpg" alt="RIP BASIC compiler pipeline: .bas source, RIP compiler, Go codegen, one static binary" width="100%" />
</p>

- **It's a compiler, not an interpreter.** `rip` parses your `.bas` files, checks them and writes Go. Then `go build` makes the binary.
- **One package out.** Every `.bas` module you import compiles into a single `package main`, linked with a small runtime ([`rt/`](rt)) that ships inside the `rip` CLI.
- **Native types where you declare them.** `DIM n AS INTEGER` is a Go `int64`. Untyped values use light runtime helpers.
- **Errors map back to your code.** Every statement emits a Go `//line main.bas:N` directive, so the binary reports your BASIC lines without any source maps.
- **Classic mode is real.** Line-numbered programs compile `GOTO` to Go's own `goto`. Classic handlers take a lock around shared globals, so they stay safe under concurrent requests.

The full design is in [`.kiro/specs/rip-basic/design.md`](.kiro/specs/rip-basic/design.md), and the grammar is written out in EBNF in [`docs/grammar.md`](docs/grammar.md).

---

## 🚀 Examples you can run today

| Example | What it shows | Run it |
|---|---|---|
| **[`examples/invoicing`](examples/invoicing)** | An invoicing API: `DECIMAL` totals, Postgres `TRANSACTION`, `APIKEY` auth, migrations, tests, a distroless `Dockerfile` | `cd examples/invoicing && rip test` |
| **[`examples/url-shortener`](examples/url-shortener)** | A URL shortener: `302` redirects, click counting, Go `net/url` and `regexp`, `RATELIMIT`, route groups | `cd examples/url-shortener && rip test` |
| **[`examples/live-orders`](examples/live-orders)** | A live order board: `POST /orders` saves to SQL and `PUBLISH`es, and every open page gets the order over Server-Sent Events (`SUBSCRIBE`, `SSEHOLD`) | `cd examples/live-orders && rip test` |
| **[`examples/chat`](examples/chat)** | Chat rooms over WebSockets: a topic per room, history in SQL, `BEARERJWT` traded for a one-time socket ticket, an HTML client | `cd examples/chat && rip test` |
| **[`examples/mcp-server`](examples/mcp-server)** | A Model Context Protocol server over Streamable HTTP: JSON-RPC answered as JSON or as an SSE stream, sessions, progress events, `APIKEY` | `cd examples/mcp-server && rip test` |
| **[`examples/stream-relay`](examples/stream-relay)** | Streaming both ways: a SQL table exported as NDJSON with `STREAMLINE`, and another server's SSE stream relayed with `FETCHOPEN`/`FETCHNEXT` | `cd examples/stream-relay && rip test` |
| **[`examples/classic-todo.bas`](examples/classic-todo.bas)** | A full CRUD API in 1975-style `GOSUB`/`GOTO` BASIC | `rip run examples/classic-todo.bas` |
| **[`examples/goto-hell.bas`](examples/goto-hell.bas)** | An infinite `GOTO` loop, to see the loop guard catch it | `rip run examples/goto-hell.bas` |

---

## 📊 Benchmarks

`examples/hello.bas` built with `rip build`, against the same server hand-written in Go `net/http`. `GOMAXPROCS=1`, 64 keep-alive connections:

| | RIP BASIC | Plain Go `net/http` |
|---|---:|---:|
| **Static binary** | 10.78 MiB | 6.50 MiB |
| **Idle memory (RSS)** | 8.93 MiB | 8.02 MiB |
| **Throughput** | **6,668.7 req/s** | 6,414.7 req/s |
| **Errors in 66,740 requests** | 0 | 0 |

The setup, multi-core runs and the caveats (Windows loopback limits, Go heap scavenging) are in [`docs/benchmarks.md`](docs/benchmarks.md), and you can reproduce them with the harness in [`bench/`](bench).

---

## 🎃 Built with Kiro for Kiroween 2026

REST in Peace was built spec-first in [`.kiro/`](.kiro):

- **Specs:** [`requirements.md`](.kiro/specs/rip-basic/requirements.md) (EARS requirements), [`design.md`](.kiro/specs/rip-basic/design.md) and [`tasks.md`](.kiro/specs/rip-basic/tasks.md).
- **Steering:** [`.kiro/steering/`](.kiro/steering) fixes the grammar, the security rules (constant-time auth, HS256-only JWT, log redaction, SQL taint checks) and who owns which code.
- **Hooks:** golden tests, `rip check` and the example suites run on save.

The engineering log, including which tool built what, is in [`docs/kiro.md`](docs/kiro.md).

---

<details>
<summary><strong>🛠️ CLI reference</strong></summary>

| Command | Does |
|---|---|
| `rip new <name>` | Scaffolds a project: `main.bas`, `rip.json`, `migrations/`, `tests/`, `.env.example`, `Dockerfile`, `.kiro/` |
| `rip dev [file.bas]` | Compiles and runs, then rebuilds and restarts when you save |
| `rip run [file.bas]` | Compiles and runs once |
| `rip test` | Runs `tests/*.test.bas` against SQLite `:memory:` (or `TEST_DATABASE_URL`) |
| `rip build [--os X] [--arch Y] [-o file]` | Builds one static binary in `dist/`, for any OS and architecture Go supports |
| `rip migrate` | Applies `migrations/*.sql` in order, tracked in `_rip_migrations` |
| `rip check [file.bas]` | Compiles only, and prints errors and warnings |
| `rip lsp` | Runs the language server for editors |
| `rip version` | Prints the version |

</details>

<details>
<summary><strong>📁 Repository layout</strong></summary>

| Path | What |
|---|---|
| `cmd/rip`, `internal/cli` | The `rip` CLI |
| `internal/compiler` | Lexer, parser, AST, type and injection checks, Go codegen, Go interop |
| `internal/build` | Build pipeline: embedded runtime, `go.mod` resolution, `go build` |
| `internal/lsp`, `editors/vscode` | The language server and the VS Code extension |
| `rt/` | The runtime linked into every binary: HTTP, SQL, middleware, `DECIMAL`, `FETCH`, `LOG` |
| `cmd/playground`, `internal/playground`, `playground/web` | The CRT-themed playground, with live logs and loop and memory limits |
| `examples/` | Example apps, from `hello.bas` to the invoicing API |
| `bench/` | Benchmark harness for throughput, RSS and binary size |
| `testdata/golden` | End-to-end golden tests for the compiler and runtime |
| `docs/` | [Language reference](docs/language.md), [grammar](docs/grammar.md), [benchmarks](docs/benchmarks.md), [Kiro log](docs/kiro.md) |
| `.kiro/` | Specs, steering and hooks |

</details>

<details>
<summary><strong>🤔 Wait, is this a joke?</strong></summary>

The theme is. The compiler isn't.

It has a typed AST, a semantic pass that reports every syntax and type error in one run, a taint check for SQL injection, a fuzzed lexer and parser, golden tests from source to HTTP response, and a language server. The output is ordinary Go that you can read in `.rip/build/`.

BASIC was made to be easy to learn. RIP BASIC keeps that and adds what a backend needs.

</details>

---

<p align="center">
  <strong>MIT licensed</strong> · Built for <strong>Kiroween 2026</strong><br/>
  <code>READY.</code>
</p>
