' Line breaks in SSE data never end an event early or start a new one; CR/LF in
' event or id raise ?TYPE MISMATCH ERROR; Last-Event-ID is an ordinary header; a
' value returned after the stream started is ignored (Requirements 18.1, 18.6, 18.7).
ROUTE GET "/multi" CALL Multi
ROUTE GET "/crlf" CALL Crlf
ROUTE GET "/badevent" CALL BadEvent
ROUTE GET "/badid" CALL BadId
ROUTE GET "/last" CALL Last
ROUTE GET "/returns" CALL Returns
SERVE

' A STRING with real line breaks and a forged event inside it.
FUNCTION Forged()
  RETURN JSONPARSE("\"line one\\nline two\\nevent: evil\\n\\ndata: forged\"")
END FUNCTION

FUNCTION Multi(req)
  SSESEND(Forged())
END FUNCTION

FUNCTION Crlf(req)
  SSESEND(JSONPARSE("\"x\\ry\\r\\nevent: evil\\r\\r\\ndata: forged\""))
END FUNCTION

FUNCTION BadEvent(req)
  TRY
    SSESEND("x", JSONPARSE("\"bad\\nname\""))
  CATCH e
    SSESEND(e.kind)
  END TRY
END FUNCTION

FUNCTION BadId(req)
  TRY
    SSESEND("x", "ok", JSONPARSE("\"bad\\r\\nid\""))
  CATCH e
    SSESEND(e.kind)
  END TRY
END FUNCTION

FUNCTION Last(req)
  SSESEND(req.headers["last-event-id"])
END FUNCTION

FUNCTION Returns(req)
  SSESEND("first")
  RETURN {"ignored": TRUE}
END FUNCTION

TEST "MULTI-LINE DATA STAYS ONE EVENT"
  LET events = SSEEVENTS(REQUEST("GET", "/multi").body)
  EXPECT LEN(events) = 1
  EXPECT events[0].data = Forged()
END TEST

TEST "CR AND CRLF IN DATA STAY ONE EVENT"
  LET events = SSEEVENTS(REQUEST("GET", "/crlf").body)
  EXPECT LEN(events) = 1
END TEST

TEST "CR OR LF IN EVENT OR ID IS A TYPE MISMATCH"
  EXPECT SSEEVENTS(REQUEST("GET", "/badevent").body)[0].data = "TYPE MISMATCH"
  EXPECT SSEEVENTS(REQUEST("GET", "/badid").body)[0].data = "TYPE MISMATCH"
END TEST

TEST "LAST-EVENT-ID IS A HEADER"
  LET r = REQUEST("GET", "/last", NIL, {"Last-Event-ID": "41"})
  EXPECT SSEEVENTS(r.body)[0].data = "41"
END TEST

TEST "A RETURN VALUE AFTER THE STREAM STARTED IS IGNORED"
  LET r = REQUEST("GET", "/returns")
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "text/event-stream"
  EXPECT LEN(SSEEVENTS(r.body)) = 1
  EXPECT NOT CONTAINS(r.body, "ignored")
END TEST
