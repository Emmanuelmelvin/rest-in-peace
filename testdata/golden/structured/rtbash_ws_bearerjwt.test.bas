' BEARERJWT runs before WSACCEPT: a valid token opens the socket, a missing or
' bad token gets 401 and never upgrades (Requirements 20.1, 20.3).
IMPORT os FROM GO "os"

os.Setenv("RTBASH_WS_SECRET", "super-secret-key")

' HS256 token for secret "super-secret-key", exp = 4102444800 (year 2100).
CONST TOKEN = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwiZXhwIjo0MTAyNDQ0ODAwfQ.NIBOAt9Dvb2_2ivmBC99SPj_cSA8X6ku0gfM-ywyMEg"

USE BEARERJWT("RTBASH_WS_SECRET") ON "/ws/*"

ROUTE GET "/ws/echo" CALL Echo
SERVE

FUNCTION Echo(req)
  WSACCEPT()
  LET m = WSRECEIVE()
  WHILE m <> NIL
    WSSEND("echo " & m)
    m = WSRECEIVE()
  WEND
END FUNCTION

TEST "A VALID TOKEN OPENS THE SOCKET"
  LET c = WSCONNECT("/ws/echo", {"Authorization": "Bearer " & TOKEN})
  WSCLIENTSEND(c, "ping")
  EXPECT WSCLIENTRECEIVE(c) = "echo ping"
  WSCLIENTSEND(c, {"n": 1})
  EXPECT JSONPARSE(MID(WSCLIENTRECEIVE(c), 6)).n = 1
  WSCLIENTCLOSE(c)
END TEST

TEST "NO TOKEN IS REJECTED BEFORE THE UPGRADE"
  LET r = REQUEST("GET", "/ws/echo")
  EXPECT r.status = 401
  EXPECT r.body.error = "UNAUTHORIZED"
END TEST

TEST "A BAD TOKEN IS REJECTED BEFORE THE UPGRADE"
  LET r = REQUEST("GET", "/ws/echo", NIL, {"Authorization": "Bearer not.a.token"})
  EXPECT r.status = 401
END TEST

TEST "A VALID TOKEN WITHOUT AN UPGRADE GETS 426"
  LET r = REQUEST("GET", "/ws/echo", NIL, {"Authorization": "Bearer " & TOKEN})
  EXPECT r.status = 426
  EXPECT r.body.error = "EXPECTED A WEBSOCKET UPGRADE"
END TEST
