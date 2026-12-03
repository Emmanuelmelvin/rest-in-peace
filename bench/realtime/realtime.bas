' realtime.bas: the server the realtime benchmarks run against.
' /sse holds a subscribed SSE stream open, /ws echoes WebSocket messages,
' and POST /publish fans its JSON body out to every /sse subscriber.
ROUTE GET "/health" CALL Health
ROUTE GET "/sse" CALL Listen
ROUTE GET "/ws" CALL Echo
ROUTE POST "/publish" CALL Fanout
SERVE

FUNCTION Health(req)
  RETURN {"status": "ok"}
END FUNCTION

FUNCTION Listen(req)
  SUBSCRIBE("bench")
  SSEHOLD()
END FUNCTION

FUNCTION Echo(req)
  WSACCEPT()
  LET msg = WSRECEIVE()
  WHILE msg <> NIL
    WSSEND(msg)
    LET msg = WSRECEIVE()
  WEND
END FUNCTION

FUNCTION Fanout(req)
  RETURN {"reached": PUBLISH("bench", req.body)}
END FUNCTION
