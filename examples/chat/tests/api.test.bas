' api.test.bas — HTTP tests for the chat example: the client page, tickets and history.

TEST "HEALTH CHECK IS PUBLIC"
  LET r = REQUEST("GET", "/_health")
  EXPECT r.status = 200
  EXPECT r.body.status = "ALIVE"
END TEST

TEST "THE CLIENT PAGE IS PUBLIC HTML"
  LET r = REQUEST("GET", "/")
  EXPECT r.status = 200
  EXPECT CONTAINS(r.body, "new WebSocket")
END TEST

TEST "TICKETS REQUIRE A TOKEN"
  LET r = REQUEST("POST", "/api/ticket")
  EXPECT r.status = 401
END TEST

TEST "A FORGED TOKEN GETS NO TICKET"
  LET r = REQUEST("POST", "/api/ticket", NIL, {"authorization": "Bearer not.a.token"})
  EXPECT r.status = 401
END TEST

TEST "A VALID TOKEN GETS A TICKET"
  LET r = REQUEST("POST", "/api/ticket", NIL, {"authorization": "Bearer " & ENV("ALICE_TOKEN")})
  EXPECT r.status = 201
  EXPECT r.body.user = "alice"
  EXPECT LEN(r.body.ticket) > 0
END TEST

TEST "HISTORY REQUIRES A TOKEN"
  LET r = REQUEST("GET", "/api/rooms/lobby/history")
  EXPECT r.status = 401
END TEST

TEST "HISTORY OF AN EMPTY ROOM IS EMPTY"
  LET r = REQUEST("GET", "/api/rooms/lobby/history", NIL, {"authorization": "Bearer " & ENV("BOB_TOKEN")})
  EXPECT r.status = 200
  EXPECT r.body.room = "lobby"
  EXPECT LEN(r.body.messages) = 0
END TEST

TEST "ROOM NAMES ARE VALIDATED"
  LET r = REQUEST("GET", "/api/rooms/Bad%20Room/history", NIL, {"authorization": "Bearer " & ENV("BOB_TOKEN")})
  EXPECT r.status = 400
END TEST
