' CORS headers reach an SSE stream, and every event arrives in order (Requirements 18.1, 21.3).
USE CORS({"origins": "https://rip.dev"})
ROUTE GET "/events" CALL Events
SERVE

FUNCTION Events(req)
  SSESEND("one")
  SSESEND({"n": 2}, "tick", "7")
END FUNCTION

TEST "STREAM STARTS WITH THE SSE HEADERS"
  LET r = REQUEST("GET", "/events")
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "text/event-stream"
  EXPECT r.headers["cache-control"] = "no-cache"
  EXPECT r.headers["x-accel-buffering"] = "no"
END TEST

TEST "CORS HEADERS ARE ON THE STREAM"
  LET r = REQUEST("GET", "/events", NIL, {"Origin": "https://rip.dev"})
  EXPECT r.status = 200
  EXPECT r.headers["access-control-allow-origin"] = "https://rip.dev"
END TEST

TEST "EVENTS ARRIVE IN ORDER WITH THEIR FIELDS"
  LET events = SSEEVENTS(REQUEST("GET", "/events").body)
  EXPECT LEN(events) = 2
  EXPECT events[0].data = "one"
  EXPECT events[1].event = "tick"
  EXPECT events[1].id = "7"
  EXPECT JSONPARSE(events[1].data).n = 2
END TEST
