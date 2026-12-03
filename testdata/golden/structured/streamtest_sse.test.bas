' STREAMREQUEST on an SSE route disconnects after ms and returns the
' events sent so far; SSEEVENTS reads them (Requirements 18, 21.7).
' Needs SSESEND and SSEHOLD (task 9.1).
ROUTE GET "/ticks" CALL Ticks
SERVE

SUB Ticks(req)
  SSESEND("one", "tick", "1")
  SSESEND({"n": 2}, "tick", "2")
  SSEHOLD()
  PRINT "HOLD RETURNED"
END SUB

TEST "READS A LIVE STREAM"
  LET r = STREAMREQUEST("GET", "/ticks", 200)
  EXPECT r.status = 200
  EXPECT STARTSWITH(r.headers["content-type"], "text/event-stream")
  LET events = SSEEVENTS(r.body)
  EXPECT LEN(events) = 2
  EXPECT events[0].data = "one"
  EXPECT events[1].id = "2"
  EXPECT JSONPARSE(events[1].data).n = 2
END TEST
