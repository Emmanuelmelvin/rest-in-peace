' main.bas — MCP server over Streamable HTTP (MCP spec 2025-11-25).
'
'   POST   /mcp  JSON-RPC: initialize, ping, tools/list, tools/call. Answers with
'                JSON, or as an SSE stream when the client's Accept allows it.
'   GET    /mcp  Server-to-client event stream (SSE) for one session.
'   DELETE /mcp  Ends a session.
IMPORT { RpcResult, RpcError, Notification, Negotiate, SupportedVersions, WantsSSE, OriginAllowed } FROM "./rpc.bas"
IMPORT { ToolList, HasTool, RunTool, ToolText, ToolFail } FROM "./tools.bas"

DBCONNECT ENV("DATABASE_URL", "sqlite://./mcp-server.db")

USE REQUESTLOG()
USE APIKEY("MCP_API_KEY") ON "/mcp"

ROUTE POST   "/mcp" CALL McpPost
ROUTE GET    "/mcp" CALL McpStream
ROUTE DELETE "/mcp" CALL McpDelete

SERVE

FUNCTION CheckOrigin(req)
  IF NOT OriginAllowed(req.headers["origin"], ENV("MCP_ALLOWED_ORIGINS", "")) THEN
    RESPOND 403, RpcError(NIL, -32600, "ORIGIN NOT ALLOWED")
  END IF
END FUNCTION

' Finds the session named by the Mcp-Session-Id header, or ends the request:
' 400 when the header is missing, 404 when the session is unknown or ended.
FUNCTION RequireSession(req)
  LET version = req.headers["mcp-protocol-version"]
  IF version <> NIL AND NOT CONTAINS(SupportedVersions(), version) THEN
    RESPOND 400, RpcError(NIL, -32600, "UNSUPPORTED MCP-PROTOCOL-VERSION")
  END IF
  LET sid = req.headers["mcp-session-id"]
  IF sid = NIL THEN
    RESPOND 400, RpcError(NIL, -32600, "MCP-SESSION-ID HEADER IS REQUIRED")
  END IF
  LET session = SQLONE("SELECT id, protocol_version FROM mcp_sessions WHERE id = $1", sid)
  IF session = NIL THEN
    RESPOND 404, RpcError(NIL, -32001, "SESSION NOT FOUND")
  END IF
  RETURN session
END FUNCTION

' Sends the reply: as the one event of an SSE stream already started, or as a
' plain JSON response.
FUNCTION Emit(sse, payload, hdrs)
  IF sse THEN
    SSESEND(payload)
    RETURN NIL
  END IF
  RESPOND 200, payload, hdrs
END FUNCTION

FUNCTION McpPost(req)
  CheckOrigin(req)

  ' The body must be one JSON-RPC object. Batches (arrays) are not part of
  ' this spec revision.
  LET isMap = FALSE
  TRY
    DIM m AS MAP = req.body
    isMap = TRUE
  CATCH e
    isMap = FALSE
  END TRY
  IF NOT isMap OR req.body.jsonrpc <> "2.0" THEN
    RESPOND 400, RpcError(NIL, -32600, "BODY MUST BE ONE JSON-RPC 2.0 OBJECT")
  END IF

  LET msg = req.body
  LET method = msg.method
  LET id = msg.id

  ' A JSON-RPC response from the client (this server sends no requests): acknowledge.
  IF method = NIL THEN
    RESPOND 202, "", {"content-type": "text/plain"}
  END IF

  LET sid = NIL
  IF method <> "initialize" THEN
    sid = RequireSession(req).id
  END IF

  ' A notification has no id and gets no JSON-RPC reply.
  IF id = NIL THEN
    RESPOND 202, "", {"content-type": "text/plain"}
  END IF

  LET hdrs = {}
  LET protocol = NIL
  IF method = "initialize" THEN
    IF msg.params = NIL THEN
      RESPOND 200, RpcError(id, -32602, "PARAMS ARE REQUIRED")
    END IF
    protocol = Negotiate(msg.params.protocolVersion)
    sid = UUID()
    SQLEXEC("INSERT INTO mcp_sessions (id, protocol_version) VALUES ($1, $2)", sid, protocol)
    hdrs = {"mcp-session-id": sid}
    LOG "INFO", "MCP SESSION OPENED", {"sessionId": sid, "protocolVersion": protocol}
  END IF

  LET sse = WantsSSE(req.headers["accept"])
  IF sse THEN
    SSESTART({"headers": hdrs})
  END IF

  SELECT CASE method
    CASE "initialize"
      LET info = {"protocolVersion": protocol, "capabilities": {"tools": {"listChanged": FALSE}}, "serverInfo": {"name": "rip-mcp-example", "version": "1.0.0"}, "instructions": "Tools: echo, add, shout, notify, countdown."}
      RETURN Emit(sse, RpcResult(id, info), hdrs)
    CASE "ping"
      RETURN Emit(sse, RpcResult(id, {}), hdrs)
    CASE "tools/list"
      RETURN Emit(sse, RpcResult(id, {"tools": ToolList()}), hdrs)
    CASE "tools/call"
      RETURN Emit(sse, CallTool(req, msg, sid, sse), hdrs)
    CASE ELSE
      RETURN Emit(sse, RpcError(id, -32601, "METHOD NOT FOUND: " & method), hdrs)
  END SELECT
END FUNCTION

' Runs one tools/call and returns the JSON-RPC reply.
FUNCTION CallTool(req, msg, sid, sse)
  LET id = msg.id
  IF msg.params = NIL OR msg.params.name = NIL OR NOT HasTool(msg.params.name) THEN
    RETURN RpcError(id, -32602, "UNKNOWN TOOL")
  END IF
  LET name = msg.params.name
  LET args = msg.params.arguments
  IF args = NIL THEN
    args = {}
  END IF

  SELECT CASE name
    CASE "notify"
      IF args.message = NIL THEN
        RETURN RpcResult(id, ToolFail("MESSAGE IS REQUIRED"))
      END IF
      LET note = Notification("notifications/message", {"level": "info", "data": STR(args.message)})
      LET reached = PUBLISH("mcp:" & sid, note)
      RETURN RpcResult(id, ToolText("DELIVERED TO " & STR(reached) & " LISTENERS"))
    CASE "countdown"
      LET start = NIL
      TRY
        DIM n AS INTEGER = args.count
        start = n
      CATCH e
        RETURN RpcResult(id, ToolFail("COUNT MUST BE A WHOLE NUMBER"))
      END TRY
      IF start = NIL OR start < 1 OR start > 10 THEN
        RETURN RpcResult(id, ToolFail("COUNT MUST BE FROM 1 TO 10"))
      END IF
      LET token = NIL
      IF msg.params["_meta"] <> NIL THEN
        token = msg.params["_meta"]["progressToken"]
      END IF
      ' Progress events only make sense on a stream the client asked for.
      IF sse AND token <> NIL THEN
        FOR i = 1 TO start
          SSESEND(Notification("notifications/progress", {"progressToken": token, "progress": i, "total": start}))
        NEXT
      END IF
      RETURN RpcResult(id, ToolText("LIFTOFF AFTER " & STR(start)))
    CASE ELSE
      RETURN RpcResult(id, RunTool(name, args))
  END SELECT
END FUNCTION

FUNCTION McpStream(req)
  CheckOrigin(req)
  IF NOT WantsSSE(req.headers["accept"]) THEN
    RESPOND 406, RpcError(NIL, -32600, "ACCEPT MUST INCLUDE TEXT/EVENT-STREAM")
  END IF
  LET sid = RequireSession(req).id
  SSESTART({"retry": 3000})
  SUBSCRIBE("mcp:" & sid)
  SSEHOLD()
END FUNCTION

FUNCTION McpDelete(req)
  CheckOrigin(req)
  LET sid = RequireSession(req).id
  SQLEXEC("DELETE FROM mcp_sessions WHERE id = $1", sid)
  LOG "INFO", "MCP SESSION CLOSED", {"sessionId": sid}
  RESPOND 204, NIL
END FUNCTION
