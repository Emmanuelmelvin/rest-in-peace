' SSEEVENTS parses an SSE body into an ARRAY of {"event", "data", "id"}
' maps (Requirement 21.7). BASIC strings have no \n escape, so the body is
' built with JSONPARSE, which reads JSON's \n.
TEST "PARSES EVENTS"
  LET text = JSONPARSE("\": hello\nevent: tick\nid: 7\ndata: a\ndata: b\n\ndata: plain\n\n\"")
  LET events = SSEEVENTS(text)
  EXPECT LEN(events) = 2
  EXPECT events[0].event = "tick"
  EXPECT events[0].id = "7"
  EXPECT events[0].data = JSONPARSE("\"a\nb\"")
  EXPECT events[1].event = "message"
  EXPECT events[1].id = "7", "the last event ID carries over"
  PRINT events[1].data
END TEST

TEST "DROPS AN UNFINISHED EVENT"
  LET events = SSEEVENTS(JSONPARSE("\"data: done\n\ndata: cut off\""))
  EXPECT LEN(events) = 1
  EXPECT events[0].data = "done"
END TEST

TEST "EMPTY TEXT HAS NO EVENTS"
  EXPECT LEN(SSEEVENTS("")) = 0
END TEST
