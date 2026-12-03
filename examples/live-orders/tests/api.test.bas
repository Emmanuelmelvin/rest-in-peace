' api.test.bas — HTTP tests for the Live Orders board.
IMPORT strings FROM GO "strings"

TEST "HOME PAGE IS HTML AND OPENS THE LIVE STREAM"
  LET r = REQUEST("GET", "/")
  EXPECT r.status = 200
  EXPECT strings.HasPrefix(r.headers["content-type"], "text/html")
  EXPECT strings.Contains(r.body, "EventSource('/orders/live')")
END TEST

TEST "CREATES AN ORDER"
  LET r = REQUEST("POST", "/orders", {"item": "latte", "quantity": 2})
  EXPECT r.status = 201
  EXPECT r.body.order.item = "latte"
  EXPECT r.body.order.quantity = 2
  EXPECT r.body.order.status = "NEW"
  EXPECT r.body.listeners = 0
END TEST

TEST "QUANTITY DEFAULTS TO ONE"
  LET r = REQUEST("POST", "/orders", {"item": "tea"})
  EXPECT r.status = 201
  EXPECT r.body.order.quantity = 1
END TEST

TEST "REJECTS BAD ORDERS"
  EXPECT REQUEST("POST", "/orders").status = 400
  EXPECT REQUEST("POST", "/orders", {"quantity": 1}).status = 422
  EXPECT REQUEST("POST", "/orders", {"item": "  "}).status = 422
  EXPECT REQUEST("POST", "/orders", {"item": "x", "quantity": 0}).status = 422
  EXPECT REQUEST("POST", "/orders", {"item": "x", "quantity": 101}).status = 422
  EXPECT REQUEST("POST", "/orders", {"item": "x", "quantity": "many"}).status = 422
END TEST

TEST "LISTS RECENT ORDERS"
  LET made = REQUEST("POST", "/orders", {"item": "mocha"})
  EXPECT made.status = 201
  LET r = REQUEST("GET", "/orders")
  EXPECT r.status = 200
  EXPECT r.body.count >= 1
END TEST

TEST "LIVE STREAM SENDS A SNAPSHOT OF RECENT ORDERS"
  LET made = REQUEST("POST", "/orders", {"item": "espresso", "quantity": 3})
  EXPECT made.status = 201

  ' STREAMREQUEST disconnects after 300 ms, which ends SSEHOLD.
  LET r = STREAMREQUEST("GET", "/orders/live", 300)
  EXPECT r.status = 200
  EXPECT strings.HasPrefix(r.headers["content-type"], "text/event-stream")
  EXPECT r.headers["cache-control"] = "no-cache"

  LET events = SSEEVENTS(r.body)
  EXPECT LEN(events) >= 1
  EXPECT events[0].event = "snapshot"
  EXPECT strings.Contains(events[0].data, "espresso")
END TEST
