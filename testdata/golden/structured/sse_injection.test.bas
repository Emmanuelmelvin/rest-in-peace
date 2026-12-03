' A value can never inject a fake event (Requirement 18.1): data with line
' breaks becomes one data: line per line, and an event or id with a line
' break is a ?TYPE MISMATCH ERROR raised before the stream starts, so the
' handler can still respond.
ROUTE GET "/split" CALL Split
ROUTE GET "/evil" CALL Evil
SERVE

FUNCTION Split(req)
  SSESEND(JSONPARSE("\"one\\ntwo\\n\\nevent: fake\""))
END FUNCTION

FUNCTION Evil(req)
  TRY
    SSESEND("x", JSONPARSE("\"tick\\nevent: fake\""))
  CATCH e
    RESPOND 400, {"kind": e.kind}
  END TRY
END FUNCTION

TEST "SPLITS DATA LINES"
  PRINT REQUEST("GET", "/split").body
END TEST

TEST "REJECTS A LINE BREAK IN EVENT"
  LET r = REQUEST("GET", "/evil")
  EXPECT r.status = 400
  EXPECT r.body.kind = "TYPE MISMATCH"
END TEST
