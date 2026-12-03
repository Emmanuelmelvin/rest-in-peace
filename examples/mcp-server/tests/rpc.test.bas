' rpc.test.bas — Unit tests for the JSON-RPC and transport helpers.
IMPORT { Negotiate, RpcResult, RpcError, WantsSSE, OriginAllowed, Notification } FROM "../rpc.bas"

TEST "NEGOTIATES THE CLIENT VERSION OR FALLS BACK TO THE LATEST"
  EXPECT Negotiate("2025-06-18") = "2025-06-18"
  EXPECT Negotiate("2025-03-26") = "2025-03-26"
  EXPECT Negotiate("1999-01-01") = "2025-11-25"
  EXPECT Negotiate(NIL) = "2025-11-25"
END TEST

TEST "BUILDS JSON-RPC RESULTS AND ERRORS"
  LET ok = RpcResult(7, {"x": 1})
  EXPECT ok.jsonrpc = "2.0"
  EXPECT ok.id = 7
  EXPECT ok.result.x = 1
  LET bad = RpcError(NIL, -32601, "NO")
  EXPECT bad.id = NIL
  EXPECT bad.error.code = -32601
  EXPECT bad.error.message = "NO"
END TEST

TEST "BUILDS A NOTIFICATION WITHOUT AN ID"
  LET n = Notification("notifications/message", {"level": "info"})
  EXPECT n.method = "notifications/message"
  EXPECT n.id = NIL
END TEST

TEST "READS THE ACCEPT HEADER"
  EXPECT WantsSSE("application/json, text/event-stream") = TRUE
  EXPECT WantsSSE("Text/Event-Stream") = TRUE
  EXPECT WantsSSE("application/json") = FALSE
  EXPECT WantsSSE(NIL) = FALSE
END TEST

TEST "CHECKS THE ORIGIN HEADER"
  EXPECT OriginAllowed(NIL, "") = TRUE
  EXPECT OriginAllowed("https://evil.example", "") = FALSE
  EXPECT OriginAllowed("https://app.example.com", "https://a.example, https://app.example.com") = TRUE
  EXPECT OriginAllowed("https://evil.example", "https://app.example.com") = FALSE
END TEST
