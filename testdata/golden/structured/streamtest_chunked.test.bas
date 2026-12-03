' STREAMREQUEST cuts off a streamed response that never ends on its own,
' and returns the lines that arrived before it (Requirements 18.4, 19, 21.7).
' Needs STREAMLINE (task 10.1).
ROUTE GET "/forever" CALL Forever
SERVE

SUB Forever(req)
  LET n = 0
  WHILE CONNECTED()
    n = n + 1
    STREAMLINE({"n": n})
    SLEEP(10)
  WEND
END SUB

TEST "DISCONNECTS AFTER MS"
  LET r = STREAMREQUEST("GET", "/forever", 150)
  EXPECT r.status = 200
  EXPECT STARTSWITH(r.headers["content-type"], "application/x-ndjson")
  LET lines = SPLIT(r.body, JSONPARSE("\"\n\""))
  EXPECT LEN(lines) > 2
  EXPECT JSONPARSE(lines[0]).n = 1
END TEST
