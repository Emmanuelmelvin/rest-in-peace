' RESPOND before a stream works as usual; RESPOND after the stream started raises
' ?HTTP ERROR and the stream closes (Requirements 18.7, 21.3).
ROUTE GET "/gate" CALL Gate
ROUTE GET "/late" CALL Late
SERVE

FUNCTION Gate(req)
  IF req.headers["x-pass"] <> "yes" THEN RESPOND 401, {"error": "NO TICKET"}
  SSESEND("welcome")
END FUNCTION

FUNCTION Late(req)
  SSESEND("started")
  RESPOND 500, {"error": "TOO LATE"}
END FUNCTION

TEST "RESPOND BEFORE THE STREAM REJECTS THE REQUEST"
  LET r = REQUEST("GET", "/gate")
  EXPECT r.status = 401
  EXPECT r.body.error = "NO TICKET"
  EXPECT r.headers["content-type"] <> "text/event-stream"
END TEST

TEST "NO RESPOND MEANS THE STREAM RUNS"
  LET r = REQUEST("GET", "/gate", NIL, {"x-pass": "yes"})
  EXPECT r.status = 200
  EXPECT SSEEVENTS(r.body)[0].data = "welcome"
END TEST

TEST "RESPOND AFTER THE STREAM STARTED KEEPS STATUS 200"
  LET r = REQUEST("GET", "/late")
  EXPECT r.status = 200
  EXPECT SSEEVENTS(r.body)[0].data = "started"
  EXPECT NOT CONTAINS(r.body, "TOO LATE")
END TEST
