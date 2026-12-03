' Streamed HTTP responses: defaults, NDJSON, custom status and headers, the
' no-mixing rule, and RESPOND before and after a stream (Requirements 19.1-19.4, 21.3).
ROUTE GET "/plain" CALL Plain
ROUTE GET "/lines" CALL Lines
ROUTE GET "/custom" CALL Custom
ROUTE GET "/mixed" CALL Mixed
ROUTE GET "/mixed2" CALL MixedBackwards
ROUTE GET "/guarded" CALL Guarded
ROUTE GET "/late" CALL Late
SERVE

FUNCTION Plain(req)
  STREAMWRITE("hello ")
  STREAMWRITE("world")
END FUNCTION

FUNCTION Lines(req)
  STREAMLINE(1)
  STREAMLINE("two")
END FUNCTION

FUNCTION Custom(req)
  STREAMSTART(202, {"X-Rip": "stream"})
  STREAMWRITE("accepted")
END FUNCTION

FUNCTION Mixed(req)
  SSESEND("an event")
  TRY
    STREAMWRITE("a chunk")
  CATCH e
    SSESEND(e.kind)
  END TRY
END FUNCTION

FUNCTION MixedBackwards(req)
  STREAMWRITE("a chunk")
  TRY
    SSESEND("an event")
  CATCH e
    STREAMWRITE(e.kind)
  END TRY
END FUNCTION

FUNCTION Guarded(req)
  RESPOND 403, {"error": "NOT FOR YOU"}
  STREAMWRITE("never")
END FUNCTION

FUNCTION Late(req)
  STREAMWRITE("partial")
  RESPOND 500, {"error": "TOO LATE"}
END FUNCTION

TEST "STREAMWRITE STARTS A PLAIN TEXT STREAM"
  LET r = REQUEST("GET", "/plain")
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "text/plain; charset=utf-8"
  EXPECT r.body = "hello world"
END TEST

TEST "STREAMLINE WRITES NDJSON"
  LET r = REQUEST("GET", "/lines")
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "application/x-ndjson"
  EXPECT r.body = JSONPARSE("\"1\\n\\\"two\\\"\\n\"")
END TEST

TEST "STREAMSTART TAKES A STATUS AND HEADERS"
  LET r = REQUEST("GET", "/custom")
  EXPECT r.status = 202
  EXPECT r.headers["x-rip"] = "stream"
  EXPECT r.body = "accepted"
END TEST

TEST "SSE AND STREAMED RESPONSES DO NOT MIX"
  EXPECT SSEEVENTS(REQUEST("GET", "/mixed").body)[1].data = "HTTP"
  EXPECT CONTAINS(REQUEST("GET", "/mixed2").body, "HTTP")
END TEST

TEST "RESPOND BEFORE A STREAM REJECTS THE REQUEST"
  LET r = REQUEST("GET", "/guarded")
  EXPECT r.status = 403
  EXPECT r.body.error = "NOT FOR YOU"
END TEST

TEST "RESPOND AFTER A STREAM STARTED KEEPS STATUS 200"
  LET r = REQUEST("GET", "/late")
  EXPECT r.status = 200
  EXPECT NOT CONTAINS(r.body, "TOO LATE")
END TEST
