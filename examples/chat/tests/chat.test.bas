' chat.test.bas — WebSocket tests for the chat example (rooms, history, tickets).

FUNCTION GetTicket(token)
  LET r = REQUEST("POST", "/api/ticket", NIL, {"authorization": "Bearer " & token})
  EXPECT r.status = 201
  RETURN r.body.ticket
END FUNCTION

FUNCTION Join(room, token)
  RETURN WSCONNECT("/ws/" & room & "?ticket=" & GetTicket(token))
END FUNCTION

FUNCTION NextMessage(client)
  LET raw = WSCLIENTRECEIVE(client, 2000)
  EXPECT raw <> NIL, "EXPECTED A MESSAGE BUT NOTHING ARRIVED"
  RETURN JSONPARSE(raw)
END FUNCTION

TEST "THE SOCKET REFUSES A MISSING TICKET"
  LET r = REQUEST("GET", "/ws/lobby")
  EXPECT r.status = 401
END TEST

TEST "THE SOCKET REFUSES A BAD ROOM NAME"
  LET r = REQUEST("GET", "/ws/Bad%20Room?ticket=whatever")
  EXPECT r.status = 400
END TEST

TEST "A PLAIN GET IS TOLD TO UPGRADE"
  LET t = GetTicket(ENV("ALICE_TOKEN"))
  LET r = REQUEST("GET", "/ws/lobby?ticket=" & t)
  EXPECT r.status = 426
END TEST

TEST "A TICKET WORKS ONCE"
  LET t = GetTicket(ENV("ALICE_TOKEN"))
  LET first = WSCONNECT("/ws/lobby?ticket=" & t)
  EXPECT NextMessage(first).type = "history"
  WSCLIENTCLOSE(first)
  LET r = REQUEST("GET", "/ws/lobby?ticket=" & t)
  EXPECT r.status = 401
END TEST

TEST "JOINING SENDS HISTORY AND ANNOUNCES THE USER"
  LET a = Join("lobby", ENV("ALICE_TOKEN"))
  LET h = NextMessage(a)
  EXPECT h.type = "history"
  EXPECT LEN(h.messages) = 0
  LET j = NextMessage(a)
  EXPECT j.type = "join"
  EXPECT j.user = "alice"
  WSCLIENTCLOSE(a)
END TEST

TEST "MESSAGES REACH EVERYONE IN THE ROOM"
  LET a = Join("crypt", ENV("ALICE_TOKEN"))
  LET b = Join("crypt", ENV("BOB_TOKEN"))
  LET skip = NextMessage(a)
  skip = NextMessage(a)
  skip = NextMessage(b)
  skip = NextMessage(b)
  ' alice also sees bob arrive
  LET bobJoined = NextMessage(a)
  EXPECT bobJoined.type = "join"
  EXPECT bobJoined.user = "bob"

  WSCLIENTSEND(a, "hello from beyond")
  LET atA = NextMessage(a)
  LET atB = NextMessage(b)
  EXPECT atA.type = "message"
  EXPECT atA.user = "alice"
  EXPECT atA.text = "hello from beyond"
  EXPECT atB.user = "alice"
  EXPECT atB.text = "hello from beyond"
  WSCLIENTCLOSE(a)
  WSCLIENTCLOSE(b)
END TEST

TEST "ROOMS ARE ISOLATED"
  LET a = Join("attic", ENV("ALICE_TOKEN"))
  LET b = Join("cellar", ENV("BOB_TOKEN"))
  LET skip = NextMessage(a)
  skip = NextMessage(a)
  skip = NextMessage(b)
  skip = NextMessage(b)
  WSCLIENTSEND(a, "anyone down there?")
  EXPECT NextMessage(a).text = "anyone down there?"
  EXPECT WSCLIENTRECEIVE(b, 300) = NIL
  WSCLIENTCLOSE(a)
  WSCLIENTCLOSE(b)
END TEST

TEST "BLANK MESSAGES ARE IGNORED AND LONG ONES ARE CUT AT MAX_LINE"
  LET a = Join("study", ENV("ALICE_TOKEN"))
  LET skip = NextMessage(a)
  skip = NextMessage(a)
  WSCLIENTSEND(a, "   ")
  WSCLIENTSEND(a, "abcdefghijklmnopqrstuvwxyz")
  LET m = NextMessage(a)
  EXPECT m.text = "abcdefghijklmnopqrst"
  WSCLIENTCLOSE(a)
END TEST

TEST "HISTORY IS KEPT AND REPLAYED OLDEST FIRST"
  LET a = Join("vault", ENV("ALICE_TOKEN"))
  LET skip = NextMessage(a)
  skip = NextMessage(a)
  WSCLIENTSEND(a, "first")
  skip = NextMessage(a)
  WSCLIENTSEND(a, "second")
  skip = NextMessage(a)
  WSCLIENTCLOSE(a)

  LET b = Join("vault", ENV("BOB_TOKEN"))
  LET h = NextMessage(b)
  EXPECT h.type = "history"
  EXPECT LEN(h.messages) = 2
  EXPECT h.messages[0].line = "first"
  EXPECT h.messages[1].line = "second"
  EXPECT h.messages[0].author = "alice"
  WSCLIENTCLOSE(b)

  LET rest = REQUEST("GET", "/api/rooms/vault/history", NIL, {"authorization": "Bearer " & ENV("BOB_TOKEN")})
  EXPECT rest.status = 200
  EXPECT LEN(rest.body.messages) = 2
END TEST

TEST "LEAVING IS ANNOUNCED"
  LET a = Join("tomb", ENV("ALICE_TOKEN"))
  LET b = Join("tomb", ENV("BOB_TOKEN"))
  LET skip = NextMessage(a)
  skip = NextMessage(a)
  skip = NextMessage(a)
  skip = NextMessage(b)
  skip = NextMessage(b)
  WSCLIENTCLOSE(b)
  LET left = NextMessage(a)
  EXPECT left.type = "leave"
  EXPECT left.user = "bob"
  WSCLIENTCLOSE(a)
END TEST
