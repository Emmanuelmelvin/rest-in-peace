' STREAMREQUEST behaves like REQUEST on an ordinary route: same body,
' headers and status, and it returns as soon as the handler ends, well
' before its ms (Requirement 21.7).
ROUTE GET "/hello/:name" CALL Hello
ROUTE POST "/echo" CALL Echo
SERVE

FUNCTION Hello(req)
  RETURN {"message": "HELLO " + req.params.name}
END FUNCTION

FUNCTION Echo(req)
  RESPOND 201, {"got": req.body, "key": req.headers["x-api-key"]}, {"X-Made-By": "rip"}
END FUNCTION

TEST "GETS A ROUTE"
  LET r = STREAMREQUEST("GET", "/hello/ghost", 5000)
  EXPECT r.status = 200
  EXPECT r.body.message = "HELLO ghost"
END TEST

TEST "POSTS A BODY WITH HEADERS"
  LET r = STREAMREQUEST("POST", "/echo", 5000, {"items": [1, 2]}, {"x-api-key": "test-key"})
  EXPECT r.status = 201
  EXPECT r.headers["x-made-by"] = "rip"
  EXPECT r.body.got.items[1] = 2
  EXPECT r.body.key = "test-key"
END TEST

TEST "MISSES A ROUTE"
  EXPECT STREAMREQUEST("GET", "/nowhere", 100).status = 404
END TEST

TEST "NEEDS MILLISECONDS"
  TRY
    LET r = STREAMREQUEST("GET", "/hello/ghost", "soon")
    PRINT "NEVER PRINTED"
  CATCH e
    PRINT e.kind
  END TRY
END TEST
