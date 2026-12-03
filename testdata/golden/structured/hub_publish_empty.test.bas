' PUBLISH works in top-level code and tests, and returns how many
' subscribers it reached: none when nobody listens (Requirement 21.1).
LET reached = PUBLISH("news", "hello")
PRINT "TOP LEVEL REACHED "; reached

TEST "NOBODY LISTENS"
  EXPECT PUBLISH("news", {"id": 1}) = 0
  EXPECT PUBLISH("news", "hi", "greeting") = 0
END TEST

TEST "SUBSCRIBE NEEDS A HANDLER"
  TRY
    SUBSCRIBE("news")
    EXPECT FALSE, "SUBSCRIBE should have raised"
  CATCH e
    EXPECT e.kind = "HTTP"
  END TRY
END TEST
