' SSESTART starts the stream explicitly, with an optional "retry" field and
' extra response headers (Requirement 18.2). The client's Last-Event-ID is an
' ordinary header (Requirement 18.6).
ROUTE GET "/feed" CALL Feed
SERVE

FUNCTION Feed(req)
  SSESTART({"retry": 3000, "headers": {"X-Feed": "ghosts"}})
  SSESEND("after " + req.headers["last-event-id"], "resume", "42")
END FUNCTION

TEST "STARTS WITH OPTIONS"
  LET r = REQUEST("GET", "/feed", NIL, {"Last-Event-ID": "41"})
  EXPECT r.status = 200
  EXPECT r.headers["x-feed"] = "ghosts"
  EXPECT r.headers["content-type"] = "text/event-stream"
  PRINT r.body
END TEST
