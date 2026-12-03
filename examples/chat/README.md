# Chat rooms

A WebSocket chat in RIP BASIC. Each room is a topic: `SUBSCRIBE` joins it, `PUBLISH` fans a message out, history lives in SQL, and `BEARERJWT` guards the HTTP API.

| File | What it is |
|---|---|
| `main.bas` | routes, the ticket, history and the socket handler |
| `client.bas` | the HTML page served at `/` |
| `migrations/001_chat.sql` | `messages` and `tickets` tables (SQLite and PostgreSQL) |
| `tests/` | `rip test` suites for the HTTP API and the WebSocket |

## Run it

```
cp .env.example .env     # set JWT_SECRET
rip run
```

Open <http://localhost:8080/>, paste an HS256 JWT signed with `JWT_SECRET` (it needs `sub` and `exp`), choose a room and join. `rip test` uses the tokens in `.env.test`.

## How it works

1. `POST /api/ticket` is behind `USE BEARERJWT("JWT_SECRET") ON "/api/*"`. It returns a one-time ticket for the token's `sub`, valid 30 seconds.
2. `GET /ws/:room?ticket=…` spends the ticket, calls `WSACCEPT`, `SUBSCRIBE`s to `room:<name>`, sends the last 50 messages, and announces the join with `PUBLISH`.
3. Each text message is trimmed, cut to `MAX_LINE` characters (default 500), stored, and published to the room.
4. When the socket closes, `WSRECEIVE` returns `NIL`, and the handler announces the leave.
5. `GET /api/rooms/:room/history` returns the same history over HTTP.

Messages from the server are JSON: `history`, `join`, `message` and `leave`. Clients send plain text.
