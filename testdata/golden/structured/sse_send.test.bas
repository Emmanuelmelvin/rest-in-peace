' SSESEND starts the event stream on its first call: 200, text/event-stream,
' no-cache and X-Accel-Buffering: no. A STRING is sent as-is, anything else
' as JSON, and the handler returning ends the stream (Requirement 18.1, 18.7).
ROUTE GET "/ticks" CALL Ticks
SERVE

FUNCTION Ticks(req)
  SSESEND("hello")
  SSESEND({"n": 1}, "tick", "7")
  RETURN {"ignored": TRUE}
END FUNCTION

TEST "STREAMS EVENTS"
  LET r = REQUEST("GET", "/ticks")
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "text/event-stream"
  EXPECT r.headers["cache-control"] = "no-cache"
  EXPECT r.headers["x-accel-buffering"] = "no"
  PRINT r.body
END TEST
