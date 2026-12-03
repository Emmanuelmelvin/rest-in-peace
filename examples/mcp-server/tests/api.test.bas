' api.test.bas — Integration tests for the MCP endpoint (POST, GET, DELETE /mcp).

FUNCTION Hdrs(sid)
  RETURN {"x-api-key": "test-key", "accept": "application/json, text/event-stream", "mcp-session-id": sid}
END FUNCTION

' Opens a session and returns its id. The accept header asks for JSON only.
FUNCTION OpenSession()
  LET r = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-11-25", "capabilities": {}, "clientInfo": {"name": "test", "version": "0"}}}, {"x-api-key": "test-key", "accept": "application/json"})
  RETURN r.headers["mcp-session-id"]
END FUNCTION

FUNCTION JsonHdrs(sid)
  RETURN {"x-api-key": "test-key", "accept": "application/json", "mcp-session-id": sid}
END FUNCTION

TEST "REQUIRES THE API KEY"
  LET r = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "ping"})
  EXPECT r.status = 401
END TEST

TEST "INITIALIZE OPENS A SESSION"
  LET r = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18"}}, {"x-api-key": "test-key", "accept": "application/json"})
  EXPECT r.status = 200
  EXPECT LEN(r.headers["mcp-session-id"]) > 0
  EXPECT r.body.jsonrpc = "2.0"
  EXPECT r.body.id = 1
  EXPECT r.body.result.protocolVersion = "2025-06-18"
  EXPECT r.body.result.capabilities.tools.listChanged = FALSE
  EXPECT r.body.result.serverInfo.name = "rip-mcp-example"
END TEST

TEST "UNKNOWN PROTOCOL VERSION GETS THE LATEST"
  LET r = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "1999-01-01"}}, {"x-api-key": "test-key", "accept": "application/json"})
  EXPECT r.body.result.protocolVersion = "2025-11-25"
END TEST

TEST "REQUESTS WITHOUT A SESSION ARE REJECTED"
  LET none = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 2, "method": "tools/list"}, {"x-api-key": "test-key", "accept": "application/json"})
  EXPECT none.status = 400
  LET ghost = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 2, "method": "tools/list"}, JsonHdrs("no-such-session"))
  EXPECT ghost.status = 404
END TEST

TEST "REJECTS BAD BODIES AND BAD ORIGINS"
  LET sid = OpenSession()
  LET batch = REQUEST("POST", "/mcp", [{"jsonrpc": "2.0", "id": 1, "method": "ping"}], JsonHdrs(sid))
  EXPECT batch.status = 400
  LET wrongVersion = REQUEST("POST", "/mcp", {"jsonrpc": "1.0", "id": 1, "method": "ping"}, JsonHdrs(sid))
  EXPECT wrongVersion.status = 400
  EXPECT wrongVersion.body.error.code = -32600
  LET evil = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "ping"}, {"x-api-key": "test-key", "mcp-session-id": sid, "origin": "https://evil.example"})
  EXPECT evil.status = 403
  LET good = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "ping"}, {"x-api-key": "test-key", "mcp-session-id": sid, "origin": "https://app.example.com"})
  EXPECT good.status = 200
  LET badVersion = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "ping"}, {"x-api-key": "test-key", "mcp-session-id": sid, "mcp-protocol-version": "1999-01-01"})
  EXPECT badVersion.status = 400
END TEST

TEST "NOTIFICATIONS GET 202 AND NO BODY"
  LET sid = OpenSession()
  LET r = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "method": "notifications/initialized"}, JsonHdrs(sid))
  EXPECT r.status = 202
  EXPECT r.body = NIL
END TEST

TEST "PING AND UNKNOWN METHODS"
  LET sid = OpenSession()
  LET ping = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 5, "method": "ping"}, JsonHdrs(sid))
  EXPECT ping.status = 200
  EXPECT ping.body.id = 5
  LET missing = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 6, "method": "no/such"}, JsonHdrs(sid))
  EXPECT missing.body.error.code = -32601
  EXPECT missing.body.id = 6
END TEST

TEST "LISTS AND CALLS TOOLS AS JSON"
  LET sid = OpenSession()
  LET list = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 2, "method": "tools/list"}, JsonHdrs(sid))
  EXPECT list.status = 200
  EXPECT LEN(list.body.result.tools) = 5

  LET called = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": {"name": "add", "arguments": {"a": 2, "b": 40}}}, JsonHdrs(sid))
  EXPECT called.status = 200
  EXPECT called.body.id = 3
  EXPECT called.body.result.isError = FALSE
  EXPECT called.body.result.content[0].text = "42"

  LET failed = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": {"name": "add", "arguments": {"a": "x", "b": 1}}}, JsonHdrs(sid))
  EXPECT failed.body.result.isError = TRUE

  LET unknown = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 5, "method": "tools/call", "params": {"name": "nope"}}, JsonHdrs(sid))
  EXPECT unknown.body.error.code = -32602
END TEST

TEST "ANSWERS WITH SSE WHEN THE CLIENT ACCEPTS IT"
  LET sid = OpenSession()
  LET r = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 9, "method": "tools/call", "params": {"name": "echo", "arguments": {"text": "boo"}}}, Hdrs(sid))
  EXPECT r.status = 200
  EXPECT CONTAINS(r.headers["content-type"], "text/event-stream")
  LET events = SSEEVENTS(r.body)
  EXPECT LEN(events) = 1
  LET reply = JSONPARSE(events[0].data)
  EXPECT reply.id = 9
  EXPECT reply.result.content[0].text = "boo"
END TEST

TEST "INITIALIZE OVER SSE STILL SETS THE SESSION HEADER"
  LET r = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-11-25"}}, {"x-api-key": "test-key", "accept": "application/json, text/event-stream"})
  EXPECT LEN(r.headers["mcp-session-id"]) > 0
  EXPECT JSONPARSE(SSEEVENTS(r.body)[0].data).result.protocolVersion = "2025-11-25"
END TEST

TEST "COUNTDOWN STREAMS PROGRESS BEFORE THE RESULT"
  LET sid = OpenSession()
  LET body = {"jsonrpc": "2.0", "id": 10, "method": "tools/call", "params": {"name": "countdown", "arguments": {"count": 3}, "_meta": {"progressToken": "t1"}}}
  LET sse = REQUEST("POST", "/mcp", body, Hdrs(sid))
  LET events = SSEEVENTS(sse.body)
  EXPECT LEN(events) = 4
  LET first = JSONPARSE(events[0].data)
  EXPECT first.method = "notifications/progress"
  EXPECT first.params.progressToken = "t1"
  EXPECT first.params.progress = 1
  EXPECT JSONPARSE(events[3].data).id = 10

  ' Plain JSON gets only the final result.
  LET plain = REQUEST("POST", "/mcp", body, JsonHdrs(sid))
  EXPECT plain.body.id = 10
  EXPECT plain.body.result.content[0].text = "LIFTOFF AFTER 3"

  LET bad = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 11, "method": "tools/call", "params": {"name": "countdown", "arguments": {"count": 99}}}, JsonHdrs(sid))
  EXPECT bad.body.result.isError = TRUE
END TEST

TEST "NOTIFY REACHES NOBODY WITHOUT A GET STREAM"
  LET sid = OpenSession()
  LET r = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 12, "method": "tools/call", "params": {"name": "notify", "arguments": {"message": "hello"}}}, JsonHdrs(sid))
  EXPECT r.body.result.content[0].text = "DELIVERED TO 0 LISTENERS"
END TEST

TEST "GET OPENS THE EVENT STREAM FOR A SESSION"
  LET sid = OpenSession()
  LET noAccept = REQUEST("GET", "/mcp", NIL, JsonHdrs(sid))
  EXPECT noAccept.status = 406
  LET noSession = REQUEST("GET", "/mcp", NIL, {"x-api-key": "test-key", "accept": "text/event-stream"})
  EXPECT noSession.status = 400
  LET stream = STREAMREQUEST("GET", "/mcp", 300, NIL, Hdrs(sid))
  EXPECT stream.status = 200
END TEST

TEST "DELETE ENDS THE SESSION"
  LET sid = OpenSession()
  LET gone = REQUEST("DELETE", "/mcp", NIL, JsonHdrs(sid))
  EXPECT gone.status = 204
  LET after = REQUEST("POST", "/mcp", {"jsonrpc": "2.0", "id": 1, "method": "ping"}, JsonHdrs(sid))
  EXPECT after.status = 404
  LET again = REQUEST("DELETE", "/mcp", NIL, JsonHdrs(sid))
  EXPECT again.status = 404
END TEST
