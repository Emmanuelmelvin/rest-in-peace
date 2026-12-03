# Streaming & realtime guide

RIP BASIC streams with built-in functions only. There is no new syntax: a stream is a normal `ROUTE … CALL Fn` handler that calls `SSESEND`, `STREAMLINE`, `WSACCEPT` and friends. The reference tables are in [language.md, section 15](language.md#15-streaming--realtime). This page shows how to choose and how to build the usual things.

## Which one do I use?

| You want to | Use | Built-ins |
|---|---|---|
| push events to a browser (dashboards, progress, notifications) | Server-Sent Events | `SSESEND`, `SSEHOLD`, `SUBSCRIBE` |
| send a large or slow response as it is produced (exports, LLM-style output) | streamed response | `STREAMSTART`, `STREAMWRITE`, `STREAMLINE` |
| read a streamed response from another API | outbound stream | `FETCHOPEN`, `FETCHNEXT`, `FETCHCLOSE` |
| two-way messages (chat, collaboration, games) | WebSocket | `WSACCEPT`, `WSRECEIVE`, `WSSEND`, `WSCLOSE` |
| tell everyone who is listening | topics | `SUBSCRIBE`, `PUBLISH` |

One response uses one kind. Mixing SSE and `STREAM…` raises `?HTTP ERROR`.

## Rules to know first

- **Structured mode only.** Classic mode rejects these built-ins at compile time.
- **ROUTE handlers only** for the per-request ones. Calling `SSESEND` from top-level code, `EVERY` or `SPAWN` raises `?HTTP ERROR`. `PUBLISH` and `WSSEND(value, connId)` are the ones to use from there.
- **Reject before you stream.** `RESPOND` works until the stream starts. After that it raises `?HTTP ERROR` and closes the stream. Check auth and input first.
- **One process.** Topics live in memory. Several instances need a broker (Redis, NATS) through Go interop.
- **Limits.** `RIP_MAX_STREAMS` (default 1000) open streams per process, then `503 TOO MANY OPEN STREAMS`. `RIP_WS_MAX_MESSAGE_BYTES` (default 64 KB) per WebSocket message.

## Recipes

### A live counter (SSE)

```basic
ROUTE GET "/counter" CALL Counter
SERVE

FUNCTION Counter(req)
  DIM n AS INTEGER = 0
  WHILE CONNECTED()
    SSESEND({"n": n}, "count", STR(n))
    n = n + 1
    SLEEP(1000)
  WEND
END FUNCTION
```

Browser side: `new EventSource("/counter").addEventListener("count", e => console.log(e.data))`. The runtime sends a `: ping` every 15 seconds while idle. After a reconnect the browser sends `Last-Event-ID`, which you read as `req.headers["last-event-id"]`.

### Broadcast to everyone (SSE + topics)

```basic
ROUTE GET "/events" CALL Events
ROUTE POST "/notify" CALL Notify
SERVE

FUNCTION Events(req)
  SUBSCRIBE("news")
  SSEHOLD()
END FUNCTION

FUNCTION Notify(req)
  LET n = PUBLISH("news", {"text": req.body.text}, "headline")
  RETURN {"delivered": n}
END FUNCTION
```

`SUBSCRIBE` starts the stream, and `SSEHOLD` forwards topic messages until the client leaves. `PUBLISH` returns how many subscribers it reached. A subscriber that can't keep up (256 queued messages) is disconnected, and nobody else waits for it.

### Publish from a timer

```basic
EVERY 5000 CALL Beat
ROUTE GET "/pulse" CALL Pulse
SERVE

SUB Beat()
  PUBLISH("pulse", {"at": STR(NOW())}, "beat")
END SUB

FUNCTION Pulse(req)
  SUBSCRIBE("pulse")
  SSEHOLD()
END FUNCTION
```

### Reject before streaming

```basic
ROUTE GET "/private" CALL Private
SERVE

FUNCTION Private(req)
  IF req.headers["x-api-key"] = NIL THEN RESPOND 401, {"error": "NO KEY"}
  SUBSCRIBE("private")
  SSEHOLD()
END FUNCTION
```

### Export a big table (NDJSON)

```basic
ROUTE GET "/export" CALL Export
SERVE

FUNCTION Export(req)
  FOR EACH row IN SQL("SELECT id, name FROM graves ORDER BY id")
    STREAMLINE(row)
  NEXT
END FUNCTION
```

Each line is one JSON value, flushed as it is written. The content type is `application/x-ndjson`. For plain text or a custom status, call `STREAMSTART(200, {"content-type": "text/csv"})` and then `STREAMWRITE("id,name\n")`.

### Relay another API's stream

```basic
ROUTE GET "/relay" CALL Relay
SERVE

FUNCTION Relay(req)
  LET up = FETCHOPEN("https://api.example.com/events")
  IF up.status <> 200 THEN RESPOND 502, {"error": "UPSTREAM FAILED"}
  LET item = FETCHNEXT(up.handle)
  WHILE item <> NIL AND CONNECTED()
    SSESEND(item.data, item.event)
    item = FETCHNEXT(up.handle)
  WEND
  FETCHCLOSE(up.handle)
END FUNCTION
```

`FETCHOPEN` uses the same options, SSRF guard and redirect checks as `FETCH`. For an NDJSON upstream, `FETCHNEXT` returns each line already parsed. One item over 1 MB raises `?HTTP ERROR`.

### Echo and chat (WebSocket)

```basic
ROUTE GET "/chat" CALL Chat
SERVE

FUNCTION Chat(req)
  LET id = WSACCEPT()
  SUBSCRIBE("room")
  LET msg = WSRECEIVE()
  WHILE msg <> NIL
    PUBLISH("room", {"from": id, "text": msg})
    msg = WSRECEIVE()
  WEND
END FUNCTION
```

`WSRECEIVE` returns `NIL` when the peer closes, which ends the loop. Returning from the handler closes the socket with `1000`.

### Authenticate a WebSocket

Middleware runs before the handler, so protect the route the way you protect any other:

```basic
USE BEARERJWT("JWT_SECRET") ON "/chat"
ROUTE GET "/chat" CALL Chat
SERVE
```

Browsers can't set headers on a WebSocket, so a common choice is a token in the query string (`req.query.token`) checked with `RESPOND 401` before `WSACCEPT`.

### Allow another origin

By default a request with an `Origin` header is accepted only from the same host, which blocks cross-site WebSocket hijacking. To allow a front end elsewhere:

```basic
LET id = WSACCEPT({"origins": ["https://*.example.com"], "protocols": ["chat.v1"]})
```

Anything else gets `403 {"error": "ORIGIN NOT ALLOWED"}`.

### Send to one connection from anywhere

```basic
IF NOT WSSEND({"alert": "SERVER RESTARTING"}, connId) THEN LOG "INFO", "client gone"
```

`WSSEND` with a `connId` works from any handler, `EVERY`, `SPAWN` or `PARALLEL`. It returns `FALSE` when the connection is unknown or closed. Sends to one connection never interleave.

## Testing

```basic
TEST "STREAMS THREE EVENTS"
  LET r = REQUEST("GET", "/ticks")
  LET events = SSEEVENTS(r.body)
  EXPECT LEN(events) = 3
END TEST

TEST "CLIENT DISCONNECTS"
  LET r = STREAMREQUEST("GET", "/counter", 300)
  EXPECT r.status = 200
END TEST

TEST "ECHOES"
  LET c = WSCONNECT("/echo")
  WSCLIENTSEND(c, "hello")
  EXPECT WSCLIENTRECEIVE(c) <> NIL
  WSCLIENTCLOSE(c)
END TEST
```

`REQUEST` on a streamed route returns when the handler ends, so use it for finite streams. `STREAMREQUEST` disconnects after `ms` milliseconds, which stands in for a client leaving. `WSCLIENTRECEIVE` returns `NIL` on close or after its timeout (default 2000 ms). These built-ins raise `?HTTP ERROR` outside `rip test`.

## Errors and shutdown

| Situation | Result |
|---|---|
| error after an SSE stream started | `event: error` with `{"error": "INTERNAL ERROR", "requestId": …}`, then the stream closes |
| error after a streamed response started | the response ends early |
| error after `WSACCEPT` | logged with the request id, close `1011`, no details sent |
| `RESPOND` after a stream started | `?HTTP ERROR` is logged and the stream closes |
| not a WebSocket upgrade | `426 EXPECTED A WEBSOCKET UPGRADE` |
| message over the cap / binary message | close `1009` / close `1003` |
| slow subscriber (queue of 256 full) | closed (`1008` for WebSocket), `WARN` logged |
| SIGTERM | new streams refused, SSE and streamed responses ended, WebSockets closed with `1001` |

`REQUESTLOG` logs a stream once, when it ends, with its final status and duration.

## In the playground

A stream may stay open for 60 seconds instead of 5, and a program may have 5 streams open at once. The log panel shows each stream opening and closing with its message count and duration. The request tester shows SSE events as they arrive and has a WebSocket console. `EVERY` and `SPAWN` are blocked there, so use request-driven `PUBLISH` instead of timers.
