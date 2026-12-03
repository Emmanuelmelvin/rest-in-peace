' An error after an SSE stream started sends event: error with no details and
' closes the stream (Requirement 21.3).
ROUTE GET "/boom" CALL Boom
SERVE

FUNCTION Boom(req)
  SSESEND("before")
  THROW ERROR("THE SECRET DETAIL")
  SSESEND("never sent")
END FUNCTION

TEST "ERROR EVENT CLOSES THE STREAM"
  LET r = REQUEST("GET", "/boom")
  EXPECT r.status = 200
  LET events = SSEEVENTS(r.body)
  EXPECT LEN(events) = 2
  EXPECT events[0].data = "before"
  EXPECT events[1].event = "error"
  EXPECT JSONPARSE(events[1].data).error = "INTERNAL ERROR"
END TEST

TEST "ERROR EVENT LEAKS NO DETAILS"
  LET r = REQUEST("GET", "/boom")
  EXPECT NOT CONTAINS(r.body, "THE SECRET DETAIL")
  EXPECT NOT CONTAINS(r.body, "never sent")
END TEST
