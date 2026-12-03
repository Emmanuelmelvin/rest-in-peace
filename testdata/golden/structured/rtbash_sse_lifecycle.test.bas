' CONNECTED, SSEHOLD and SSESTART across a client disconnect, and SUBSCRIBE
' starting the stream (Requirements 18.2, 18.3, 18.4, 21.1).
SHARED DIM loopEnded AS BOOLEAN = FALSE
SHARED DIM holdEnded AS BOOLEAN = FALSE

ROUTE GET "/loop" CALL LoopWhileConnected
ROUTE GET "/hold" CALL Hold
ROUTE GET "/once" CALL Once
ROUTE GET "/start" CALL Start
ROUTE GET "/subscribe" CALL Subscriber
SERVE

FUNCTION LoopWhileConnected(req)
  WHILE CONNECTED()
    SSESEND("tick")
    SLEEP(20)
  WEND
  loopEnded = TRUE
END FUNCTION

FUNCTION Hold(req)
  SSESTART()
  SSEHOLD()
  holdEnded = TRUE
END FUNCTION

FUNCTION Once(req)
  IF CONNECTED() THEN SSESEND("connected")
END FUNCTION

FUNCTION Start(req)
  SSESTART({"retry": 3000, "headers": {"X-Rip-Stream": "yes"}})
  SSESEND("after start")
END FUNCTION

FUNCTION Subscriber(req)
  SUBSCRIBE("lobby")
  UNSUBSCRIBE("lobby")
END FUNCTION

TEST "CONNECTED IS TRUE WHILE THE CLIENT IS THERE"
  LET r = REQUEST("GET", "/once")
  EXPECT SSEEVENTS(r.body)[0].data = "connected"
END TEST

TEST "A CONNECTED LOOP ENDS WITHIN ONE SECOND OF THE DISCONNECT"
  LET r = STREAMREQUEST("GET", "/loop", 200)
  EXPECT r.status = 200
  EXPECT LEN(SSEEVENTS(r.body)) >= 1
  SLEEP(1200)
  EXPECT loopEnded, "THE LOOP SHOULD HAVE ENDED"
END TEST

TEST "SSEHOLD RETURNS WHEN THE CLIENT DISCONNECTS"
  LET r = STREAMREQUEST("GET", "/hold", 150)
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "text/event-stream"
  SLEEP(1200)
  EXPECT holdEnded, "SSEHOLD SHOULD HAVE RETURNED"
END TEST

TEST "SSESTART TAKES RETRY AND HEADERS"
  LET r = REQUEST("GET", "/start")
  EXPECT r.status = 200
  EXPECT r.headers["x-rip-stream"] = "yes"
  EXPECT CONTAINS(r.body, "retry: 3000")
  EXPECT SSEEVENTS(r.body)[0].data = "after start"
END TEST

TEST "SUBSCRIBE STARTS THE STREAM"
  LET r = REQUEST("GET", "/subscribe")
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "text/event-stream"
END TEST
