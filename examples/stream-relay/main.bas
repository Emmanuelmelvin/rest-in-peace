' main.bas — Stream Relay: NDJSON export of SQL rows, and an SSE relay of an upstream stream.
CONST PAGE_SIZE = 500

DBCONNECT ENV("DATABASE_URL", "sqlite://./stream-relay.db")

USE REQUESTLOG()
USE APIKEY("API_KEY") ON "/export.ndjson"
USE APIKEY("API_KEY") ON "/relay"

ROUTE GET "/export.ndjson" CALL ExportEvents
ROUTE GET "/relay"         CALL RelayUpstream

SERVE

' Streams every row of events as one JSON line, a page at a time, so a large
' table is never held in memory all at once.
FUNCTION ExportEvents(req)
  STREAMSTART(200, {"content-type": "application/x-ndjson"})
  LET lastId = 0
  LET more = TRUE
  WHILE more AND CONNECTED()
    LET rows = SQL("SELECT id, name, amount, created_at FROM events WHERE id > $1 ORDER BY id LIMIT $2", lastId, PAGE_SIZE)
    FOR EACH row IN rows
      STREAMLINE(row)
      lastId = row.id
    NEXT
    more = (LEN(rows) = PAGE_SIZE)
  WEND
END FUNCTION

' Reads the upstream SSE stream named by RELAY_UPSTREAM_URL and sends each
' event on to the client. Stops when either side goes away.
FUNCTION RelayUpstream(req)
  LET upstream = ENV("RELAY_UPSTREAM_URL", "")
  IF upstream = "" THEN
    THROW HTTPERROR(503, "RELAY UPSTREAM IS NOT CONFIGURED")
  END IF

  LET hdrs = {"accept": "text/event-stream"}
  LET token = ENV("RELAY_UPSTREAM_TOKEN", "")
  IF token <> "" THEN hdrs.authorization = "Bearer " & token

  LET up = FETCHOPEN(upstream, {"headers": hdrs})
  IF up.status <> 200 THEN
    FETCHCLOSE(up.handle)
    THROW HTTPERROR(502, "UPSTREAM DID NOT ACCEPT THE STREAM")
  END IF

  SSESTART()
  LET item = FETCHNEXT(up.handle)
  WHILE item <> NIL AND CONNECTED()
    SSESEND(item.data, item.event, item.id)
    item = FETCHNEXT(up.handle)
  WEND
  FETCHCLOSE(up.handle)
END FUNCTION
