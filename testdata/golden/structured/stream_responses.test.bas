' Streamed responses (Requirement 19.1–19.3). REQUEST records the whole
' streamed body once the handler returns (design §4.13).
ROUTE GET "/text" CALL Text
ROUTE GET "/export.csv" CALL Csv
ROUTE GET "/export.ndjson" CALL Ndjson
ROUTE GET "/one.ndjson" CALL OneLine
SERVE

FUNCTION Text(req)
  STREAMWRITE("HELLO ")
  STREAMWRITE("FROM THE CRYPT ")
  STREAMWRITE(42)
  STREAMWRITE({"ok": TRUE})
END FUNCTION

FUNCTION Csv(req)
  STREAMSTART(202, {"Content-Type": "text/csv", "X-Export": "orders"})
  STREAMWRITE("id,total")
END FUNCTION

FUNCTION Ndjson(req)
  FOR i = 1 TO 3
    STREAMLINE({"id": i, "name": "GHOST " + STR(i)})
  NEXT
  STREAMLINE("done")
END FUNCTION

FUNCTION OneLine(req)
  STREAMLINE({"only": 1})
  RETURN "this value is ignored once the response streams"
END FUNCTION

TEST "STREAMWRITE STARTS A PLAIN TEXT STREAM"
  LET r = REQUEST("GET", "/text")
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "text/plain; charset=utf-8"
  PRINT r.body
END TEST

TEST "STREAMSTART SETS THE STATUS AND HEADERS"
  LET r = REQUEST("GET", "/export.csv")
  EXPECT r.status = 202
  EXPECT r.headers["content-type"] = "text/csv"
  EXPECT r.headers["x-export"] = "orders"
  EXPECT r.body = "id,total"
END TEST

TEST "STREAMLINE WRITES NDJSON"
  LET r = REQUEST("GET", "/export.ndjson")
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "application/x-ndjson"
  PRINT r.body
END TEST

TEST "A STREAMED RESPONSE IGNORES THE RETURN VALUE"
  LET r = REQUEST("GET", "/one.ndjson")
  EXPECT r.body.only = 1
END TEST
