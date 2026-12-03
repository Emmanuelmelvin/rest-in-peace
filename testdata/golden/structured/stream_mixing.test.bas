' One response streams one way only (Requirement 19.4): mixing SSESEND with
' the STREAM… built-ins raises ?HTTP ERROR, which the handler can catch.
ROUTE GET "/mixed" CALL Mixed
SERVE

FUNCTION Mixed(req)
  STREAMWRITE("STARTED ")
  TRY
    SSESEND("too late")
  CATCH e
    STREAMWRITE(e.kind)
  END TRY
END FUNCTION

TEST "SSESEND AFTER STREAMWRITE IS AN HTTP ERROR"
  LET r = REQUEST("GET", "/mixed")
  EXPECT r.status = 200
  EXPECT r.body = "STARTED HTTP"
END TEST
