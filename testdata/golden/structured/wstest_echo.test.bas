' WSCONNECT opens a WebSocket to the program under test, and the WSCLIENT*
' built-ins drive it (Requirement 21.7). Needs WSACCEPT (task 11.1).
ROUTE GET "/echo" CALL Echo
SERVE

FUNCTION Echo(req)
  WSACCEPT()
  DO
    LET msg = WSRECEIVE()
    IF msg = NIL OR msg = "bye" THEN EXIT DO
    WSSEND("echo:" + msg)
  LOOP
END FUNCTION

TEST "ECHOES A MESSAGE"
  LET ws = WSCONNECT("/echo")
  WSCLIENTSEND(ws, "hi")
  EXPECT WSCLIENTRECEIVE(ws) = "echo:hi"
  WSCLIENTCLOSE(ws)
END TEST

TEST "SENDS A MAP AS JSON"
  LET ws = WSCONNECT("/echo")
  WSCLIENTSEND(ws, {"n": 1})
  EXPECT WSCLIENTRECEIVE(ws) = "echo:{\"n\":1}"
  WSCLIENTCLOSE(ws)
END TEST

TEST "TIMES OUT WITH NIL"
  LET ws = WSCONNECT("/echo")
  EXPECT WSCLIENTRECEIVE(ws, 50) = NIL
  WSCLIENTCLOSE(ws)
END TEST

TEST "GETS NIL AFTER THE SERVER CLOSES"
  LET ws = WSCONNECT("/echo")
  WSCLIENTSEND(ws, "bye")
  EXPECT WSCLIENTRECEIVE(ws) = NIL
END TEST
