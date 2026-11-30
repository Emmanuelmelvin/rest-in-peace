' Hello World, structured mode.
ROUTE GET "/hello" CALL Hello
ROUTE GET "/health" CALL Health
SERVE

FUNCTION Hello(req)
  RETURN {"message": "HELLO WORLD"}
END FUNCTION

FUNCTION Health(req)
  RETURN {"status": "ok"}
END FUNCTION


