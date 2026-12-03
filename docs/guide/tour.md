# A tour of the language

Each section is a few minutes. The [language reference](/language) has the full rules.

## Two styles

Line numbers are optional. **Structured** style is what most people write:

```basic
ROUTE GET "/hello/:name" CALL Hello
SERVE

FUNCTION Hello(req)
  RETURN {"message": "HELLO " & UPPER(req.params.name)}
END FUNCTION
```

**Classic** style is 1975 BASIC, and it still compiles: `GOTO` becomes a real Go `goto`.

```basic
10 ROUTE GET "/hello" GOSUB 100
20 SERVE
100 RESPOND 200, {"message": "HELLO WORLD"}
```

A file is one or the other. See [source files and modes](/language#1-source-files-and-modes).

## Money math that adds up

Floats are wrong for money. `DECIMAL` is exact, and it goes out as a JSON string that keeps its scale (`"64.47"`, never `64.47000000001`).

```basic
PRINT 0.1 + 0.2                           ' 0.30000000000000004
PRINT DECIMAL("0.1") + DECIMAL("0.2")     ' 0.3

LET subtotal = DECIMAL("19.99") * 3
LET tax      = ROUND(subtotal * DECIMAL("0.075"), 2)
PRINT subtotal + tax                      ' 64.47
```

## SQL with transactions that roll back on their own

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

Migrations (`rip migrate`) and helpers such as `DBINSERT`, `DBFIND` and `DBUPDATE` are built in too. See [databases](/language#9-databases).

## Every Go package is a BASIC library

Import the Go standard library or anything from GitHub. Go errors become BASIC errors you can catch.

```basic
IMPORT strings FROM GO "strings"
IMPORT url     FROM GO "net/url"
IMPORT uuid    FROM GO "github.com/google/uuid"

PRINT strings.Repeat("BOO! ", 3)                              ' BOO! BOO! BOO!
PRINT url.Parse("https://crypt.example/graves?id=13").Host    ' crypt.example
PRINT uuid.NewString()
```

The standard library works as is. For a third-party package, `go get` it into the project's `go.mod` first. See [Go interop](/language#go-interop).

## Concurrency in plain words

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

## Middleware in one line each

```basic
USE REQUESTLOG()
USE CORS({"origins": ENV("CORS_ORIGIN", "*")})
USE RATELIMIT(120)
USE APIKEY("API_KEY") ON "/v1/*"        ' constant-time comparison
USE BEARERJWT("JWT_SECRET") ON "/me/*"  ' HS256, expiry checked
```

`LOG` writes structured JSON and blanks out `password`, `token`, `apiKey`, `authorization` and `secret` at any depth, so secrets don't end up in your logs. See [middleware](/language#8-middleware).

## Types when you want them

Leave variables untyped and BASIC stays as loose as you remember it. Declare a type and it compiles to a native Go `int64`, `float64`, `string` or `bool`. Mistakes the compiler can prove are reported by `rip check`, and in your editor as you type:

```basic
DIM total AS INTEGER = 10
total = "ten"
```

```text
?TYPE MISMATCH ERROR IN main.bas:2 — TOTAL is AS INTEGER, but this is a STRING — use VAL() to read a number from text
```

## Errors in BASIC, never a Go stack trace

Every error, from the compiler or at runtime, points to your `.bas` file and line and tells you what to do about it:

```text
?SYNTAX ERROR IN main.bas:1 — expected THEN after IF condition
?NIL ACCESS ERROR IN main.bas:2 — cannot read "name" of NIL — check the value exists before using it
```

Catch them with `TRY`:

```basic
TRY
  LET order = JSONPARSE(req.body.payload)
CATCH e
  THROW HTTPERROR(400, "PAYLOAD IS NOT JSON")
END TRY
```

Inside a handler, `THROW HTTPERROR(404, "...")` becomes that response. Anything unexpected becomes a `500` with a `requestId` and no internal details. See [errors](/language#6-errors).

## Batteries included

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

All of them are on the [built-in functions](/reference/builtins) page.
