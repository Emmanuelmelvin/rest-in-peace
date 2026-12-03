' WSACCEPT answers a plain request with 426, and middleware or a RESPOND
' before WSACCEPT still answer as on any route (Requirement 20.1).
USE Guard ON "/private/*"
ROUTE GET "/chat" CALL Chat
ROUTE GET "/private/chat" CALL Chat
SERVE

SUB Guard(req)
  IF req.headers["x-api-key"] <> "test-key" THEN RESPOND 401, {"error": "WHO GOES THERE"}
END SUB

FUNCTION Chat(req)
  IF req.query.room = "closed" THEN RESPOND 404, {"error": "NO SUCH ROOM"}
  LET id = WSACCEPT()
  WSSEND("WELCOME " + id)
  RETURN NIL
END FUNCTION
