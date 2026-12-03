# Quick start

This takes you from nothing to a tested API and a binary you can ship. It assumes you've [installed `rip`](/guide/install).

## Make a project

```console
$ rip new shop
CREATED shop

  cd shop
  rip dev

READY.
```

`rip new` scaffolds:

| File | What it's for |
|---|---|
| `main.bas` | Your program. It starts with a `/hello` route. |
| `rip.json` | `{"name": "shop", "main": "main.bas"}`. The name becomes the binary's name. |
| `migrations/` | SQL files `rip migrate` applies in order, starting with `001_init.sql`. |
| `tests/` | `*.test.bas` files `rip test` runs, starting with a test for `/hello`. |
| `.env.example` | The environment variables your app reads. Copy it to `.env` for local runs. |
| `Dockerfile` | A two-stage build into a distroless image. |
| `.gitignore` | Ignores `.rip/`, `dist/`, `.env` and `*.db`. |
| `.kiro/steering/` | Language notes for AI coding assistants working in the project. |

## Run it while you work

```console
$ cd shop
$ rip dev
READY. listening on :8080
```

`rip dev` rebuilds and restarts when you save. If a build fails, it prints the error and keeps the last good build running.

```console
$ curl localhost:8080/hello
{"message":"HELLO WORLD"}
```

## Add a route

Replace `main.bas` with a small API backed by SQLite:

```basic
DBCONNECT ENV("DATABASE_URL", "sqlite://:memory:")
SQLEXEC("CREATE TABLE IF NOT EXISTS souls (id INTEGER PRIMARY KEY, name TEXT, fee TEXT)")

USE REQUESTLOG()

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

Save, and `rip dev` picks it up:

```console
$ curl -X POST localhost:8080/souls -d '{"name": "VLAD"}'
{"id":1,"name":"VLAD","fee":"214.99"}

$ curl localhost:8080/souls/99
{"error":"NO ONE IS BURIED HERE"}
```

A few things to notice:

- `RETURN` from a handler sends `200` with the value as JSON. `RESPOND` picks the status.
- `THROW HTTPERROR(404, "...")` becomes that response. Anything unexpected becomes a `500` with a `requestId` and no internal details.
- `DECIMAL` math is exact, so the fee is `214.99`, not `214.98925`.

## Test it

Delete `tests/main.test.bas`, which tests the `/hello` route you just replaced, and put this in `tests/souls.test.bas`:

```basic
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

`REQUEST` calls your app in-process: no port and no mocks. Tests run against SQLite `:memory:` unless you set `TEST_DATABASE_URL`.

## Check without running

```console
$ rip check
```

`rip check` compiles only and prints every error and warning, the same ones your editor shows. See [editor support](/guide/editor).

## Build a binary

```console
$ rip build
$ ls dist/
shop
```

That's one static file with the SQLite driver inside. Copy it to a server and run it; see [shipping a binary](/guide/deploy).

## Where next

- [A tour of the language](/guide/tour): the features in a few minutes each.
- [Examples](/guide/examples): a full invoicing API and a URL shortener.
- [Language reference](/language): everything, in detail.
