' PUBLISH from EVERY reaches an SSE subscriber, with the default and a custom
' event name, and returns how many it reached (Requirements 18.3, 21.1).
SHARED DIM ticks AS INTEGER = 0

ROUTE GET "/feed" CALL Feed
SERVE

FUNCTION Feed(req)
  SUBSCRIBE("news")
  SUBSCRIBE("alerts")
  SSEHOLD()
END FUNCTION

SUB Tick()
  ticks = ticks + 1
  PUBLISH("news", "tick " & ticks)
  PUBLISH("alerts", {"level": "high"}, "alarm")
END SUB

EVERY 20 CALL Tick

TEST "PUBLISH WITH NOBODY LISTENING REACHES NOBODY"
  EXPECT PUBLISH("nobody-home", "hello") = 0
END TEST

TEST "EVERY PUBLISHES TO A SUBSCRIBED STREAM"
  LET r = STREAMREQUEST("GET", "/feed", 400)
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "text/event-stream"
  LET events = SSEEVENTS(r.body)
  EXPECT LEN(events) >= 2
  LET sawNews = FALSE
  LET sawAlarm = FALSE
  FOR EACH ev IN events
    IF ev.event = "message" THEN sawNews = TRUE
    IF ev.event = "alarm" THEN sawAlarm = TRUE
  NEXT
  EXPECT sawNews, "THE DEFAULT EVENT NAME IS message"
  EXPECT sawAlarm, "A CUSTOM EVENT NAME IS KEPT"
END TEST

TEST "A DISCONNECTED STREAM STOPS RECEIVING"
  LET r = STREAMREQUEST("GET", "/feed", 100)
  SLEEP(100)
  EXPECT PUBLISH("news", "after the stream ended") = 0
END TEST
