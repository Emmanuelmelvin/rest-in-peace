' TRANSACTION inside a stream: commit when the handler ends well, roll back when
' it fails after events were already sent (Requirements 18.1, 19.2, 21.3).
DBCONNECT "sqlite://:memory:"
SQLEXEC("CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL)")

ROUTE POST "/sse/save" CALL SseSave
ROUTE POST "/sse/fail" CALL SseFail
ROUTE POST "/chunked/save" CALL ChunkedSave
ROUTE POST "/chunked/fail" CALL ChunkedFail
SERVE

FUNCTION SseSave(req)
  SSESEND("start")
  TRANSACTION
    SQLEXEC("INSERT INTO notes (body) VALUES ($1)", "sse saved")
    SSESEND("inserted")
  END TRANSACTION
  SSESEND("done")
END FUNCTION

FUNCTION SseFail(req)
  SSESEND("start")
  TRANSACTION
    SQLEXEC("INSERT INTO notes (body) VALUES ($1)", "sse lost")
    SSESEND("inserted")
    THROW ERROR("ROLL IT BACK")
  END TRANSACTION
END FUNCTION

FUNCTION ChunkedSave(req)
  STREAMWRITE("start;")
  TRANSACTION
    SQLEXEC("INSERT INTO notes (body) VALUES ($1)", "chunked saved")
    STREAMWRITE("inserted;")
  END TRANSACTION
  STREAMWRITE("done")
END FUNCTION

FUNCTION ChunkedFail(req)
  STREAMWRITE("start;")
  TRANSACTION
    SQLEXEC("INSERT INTO notes (body) VALUES ($1)", "chunked lost")
    THROW ERROR("ROLL IT BACK")
  END TRANSACTION
END FUNCTION

TEST "SSE STREAM COMMITS ITS TRANSACTION"
  LET r = REQUEST("POST", "/sse/save")
  EXPECT r.status = 200
  EXPECT LEN(SSEEVENTS(r.body)) = 3
  EXPECT SQLONE("SELECT COUNT(*) AS n FROM notes WHERE body = 'sse saved'").n = 1
END TEST

TEST "SSE STREAM ROLLS BACK ON AN ERROR AFTER THE START"
  LET r = REQUEST("POST", "/sse/fail")
  EXPECT r.status = 200
  EXPECT SSEEVENTS(r.body)[0].data = "start"
  EXPECT SQLONE("SELECT COUNT(*) AS n FROM notes WHERE body = 'sse lost'").n = 0
END TEST

TEST "CHUNKED RESPONSE COMMITS ITS TRANSACTION"
  LET r = REQUEST("POST", "/chunked/save")
  EXPECT r.body = "start;inserted;done"
  EXPECT SQLONE("SELECT COUNT(*) AS n FROM notes WHERE body = 'chunked saved'").n = 1
END TEST

TEST "CHUNKED RESPONSE ROLLS BACK ON AN ERROR AFTER THE START"
  LET r = REQUEST("POST", "/chunked/fail")
  EXPECT SQLONE("SELECT COUNT(*) AS n FROM notes WHERE body = 'chunked lost'").n = 0
END TEST
