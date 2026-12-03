' main.bas — Chat rooms: WebSocket chat on SUBSCRIBE/PUBLISH, history in SQL, BEARERJWT, an HTML client.
IMPORT { ClientPage } FROM "./client.bas"

DBCONNECT ENV("DATABASE_URL", "sqlite://./chat.db")

CONST HISTORY_LIMIT = 50
CONST TICKET_MS = 30000

USE REQUESTLOG()
USE BEARERJWT("JWT_SECRET") ON "/api/*"

ROUTE GET  "/"                       CALL Home
ROUTE POST "/api/ticket"             CALL IssueTicket
ROUTE GET  "/api/rooms/:room/history" CALL RoomHistory
ROUTE GET  "/ws/:room"               CALL ChatSocket

SERVE

FUNCTION Home(req)
  RESPOND 200, ClientPage(), {"content-type": "text/html; charset=utf-8"}
END FUNCTION

' A browser cannot set an Authorization header on a WebSocket, so the page
' trades its JWT (checked by BEARERJWT) for a one-time ticket, then connects
' with ?ticket=.
FUNCTION IssueTicket(req)
  SQLEXEC("DELETE FROM tickets WHERE expires_ms < $1", UNIXMS())
  LET id = UUID()
  LET who = req.ctx.user.sub
  SQLEXEC("INSERT INTO tickets (id, username, expires_ms) VALUES ($1, $2, $3)", id, who, UNIXMS() + TICKET_MS)
  RESPOND 201, {"ticket": id, "user": who}
END FUNCTION

FUNCTION CheckRoom(room)
  IF NOT REGEXMATCH("^[a-z0-9-]{1,32}$", room) THEN
    THROW HTTPERROR(400, "ROOM NAMES ARE 1-32 LOWERCASE LETTERS, DIGITS OR DASHES")
  END IF
END FUNCTION

' Newest HISTORY_LIMIT messages of a room, oldest first.
FUNCTION LoadHistory(room)
  LET rows = SQL("SELECT author, line, sent_ms FROM messages WHERE room = $1 ORDER BY sent_ms DESC, id DESC LIMIT $2", room, HISTORY_LIMIT)
  LET ordered = []
  FOR i = LEN(rows) - 1 TO 0 STEP -1
    PUSH(ordered, rows[i])
  NEXT
  RETURN ordered
END FUNCTION

FUNCTION RoomHistory(req)
  CheckRoom(req.params.room)
  RETURN {"room": req.params.room, "messages": LoadHistory(req.params.room)}
END FUNCTION

FUNCTION ChatSocket(req)
  LET room = req.params.room
  CheckRoom(room)

  ' Spend the ticket: it works once, for 30 seconds.
  LET t = SQLONE("SELECT username FROM tickets WHERE id = $1 AND expires_ms >= $2", req.query.ticket, UNIXMS())
  IF t = NIL THEN
    RESPOND 401, {"error": "UNAUTHORIZED"}
  END IF
  SQLEXEC("DELETE FROM tickets WHERE id = $1", req.query.ticket)
  LET who = t.username

  WSACCEPT()
  LET topic = "room:" & room
  LET maxLine = INT(VAL(ENV("MAX_LINE", "500")))

  ' Subscribe first so nothing published while the history loads is missed.
  SUBSCRIBE(topic)
  WSSEND({"type": "history", "messages": LoadHistory(room)})
  PUBLISH(topic, {"type": "join", "user": who})

  LET raw = WSRECEIVE()
  WHILE raw <> NIL
    LET line = LEFT(TRIM(raw), maxLine)
    IF LEN(line) > 0 THEN
      LET at = UNIXMS()
      SQLEXEC("INSERT INTO messages (id, room, author, line, sent_ms) VALUES ($1, $2, $3, $4, $5)", UUID(), room, who, line, at)
      PUBLISH(topic, {"type": "message", "user": who, "text": line, "at": at})
    END IF
    raw = WSRECEIVE()
  WEND

  PUBLISH(topic, {"type": "leave", "user": who})
END FUNCTION
