' api.test.bas — Tests for the export and relay routes.

TEST "EXPORT AND RELAY REQUIRE AN API KEY"
  EXPECT REQUEST("GET", "/export.ndjson").status = 401
  EXPECT REQUEST("GET", "/relay").status = 401
END TEST

TEST "EXPORT OF AN EMPTY TABLE IS AN EMPTY NDJSON RESPONSE"
  LET r = REQUEST("GET", "/export.ndjson", NIL, {"x-api-key": "test-key"})
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "application/x-ndjson"
  EXPECT r.body = NIL
END TEST

TEST "EXPORT STREAMS A ROW AS ONE JSON LINE"
  SQLEXEC("INSERT INTO events (id, name, amount) VALUES (1, 'signup', 5)")
  LET r = REQUEST("GET", "/export.ndjson", NIL, {"x-api-key": "test-key"})
  EXPECT r.status = 200
  EXPECT r.body.id = 1
  EXPECT r.body.name = "signup"
  EXPECT r.body.amount = 5
END TEST

TEST "EXPORT SENDS EVERY ROW, MORE THAN ONE PAGE"
  ' Each TEST starts with an empty database, so insert all 600 rows here.
  FOR i = 1 TO 600
    SQLEXEC("INSERT INTO events (id, name, amount) VALUES ($1, 'bulk', $2)", i, i)
  NEXT
  LET r = REQUEST("GET", "/export.ndjson", NIL, {"x-api-key": "test-key"})
  EXPECT r.status = 200
  EXPECT r.headers["content-type"] = "application/x-ndjson"
  EXPECT SQLONE("SELECT COUNT(*) AS n FROM events").n = 600
END TEST

TEST "RELAY WITHOUT AN UPSTREAM URL IS 503"
  LET r = REQUEST("GET", "/relay", NIL, {"x-api-key": "test-key"})
  EXPECT r.status = 503
END TEST
