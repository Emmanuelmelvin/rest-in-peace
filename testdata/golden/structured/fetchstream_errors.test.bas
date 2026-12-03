' FETCHNEXT and FETCHCLOSE reject a handle that FETCHOPEN never gave out,
' and FETCHOPEN checks its options before it connects (Requirement 19.5).
' Needs no network, so it stays green before the other realtime tracks merge.
TEST "REJECTS AN UNKNOWN HANDLE"
  TRY
    LET item = FETCHNEXT("fs-nope")
  CATCH e
    PRINT e.kind
  END TRY
  TRY
    LET closed = FETCHCLOSE("fs-nope")
  CATCH e
    PRINT e.kind
  END TRY
END TEST

TEST "REJECTS BAD OPTIONS"
  TRY
    LET s = FETCHOPEN("http://127.0.0.1:1/", "not a map")
  CATCH e
    PRINT e.kind
  END TRY
  TRY
    LET s = FETCHOPEN("http://127.0.0.1:1/", {"timeout": 0})
  CATCH e
    PRINT e.kind
  END TRY
END TEST
