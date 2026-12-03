# MCP server (Streamable HTTP)

A [Model Context Protocol](https://modelcontextprotocol.io) server written in RIP BASIC. It follows the **2025-11-25** Streamable HTTP transport and also accepts clients that ask for `2025-06-18` or `2025-03-26`.

| Request | What it does |
|---|---|
| `POST /mcp` | One JSON-RPC 2.0 message: `initialize`, `ping`, `tools/list`, `tools/call`. A notification gets `202`. |
| `GET /mcp` | Opens a server-to-client SSE stream for the session (`Mcp-Session-Id`). `PUBLISH` to the topic `mcp:<session id>` reaches it. |
| `DELETE /mcp` | Ends the session (`204`). |

**JSON or SSE.** If the client's `Accept` header includes `text/event-stream`, `POST` answers with an SSE stream holding the reply, and `countdown` sends `notifications/progress` events first (when the request has `_meta.progressToken`). Otherwise it answers with plain JSON.

**Sessions.** `initialize` returns an `Mcp-Session-Id` header, stored in the `mcp_sessions` table. Every other request needs that header: `400` without it, `404` for an unknown or ended session.

## Tools

`echo`, `shout`, `add`, `notify` (pushes a log message to the session's `GET /mcp` stream), `countdown`.

## Run

```bash
cp .env.example .env
rip run          # listens on :8080
rip test         # runs tests/ with .env.test
```

```bash
curl -si localhost:8080/mcp -H 'x-api-key: change-me' \
  -H 'accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}'
```

## Security

- Every `/mcp` route needs the `x-api-key` header (`MCP_API_KEY`).
- A request with an `Origin` header is refused with `403` unless it is listed in `MCP_ALLOWED_ORIGINS` (comma-separated). This blocks DNS-rebinding attacks. Clients with no `Origin` header (most MCP clients) pass.
- Topics live in process memory, so one instance serves a session's `GET` stream and its `notify` calls.

## Not implemented

JSON-RPC batches (removed in 2025-06-18), resumable streams (`Last-Event-ID`), `resources`, `prompts`, and the stateless `2026-07-28` revision, which drops sessions and the `GET` stream.
