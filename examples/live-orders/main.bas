' main.bas — Live order board: POST /orders saves an order and pushes it to every open page over SSE.
IMPORT { Page } FROM "./page.bas"
IMPORT { NewString } FROM GO "github.com/google/uuid"

DBCONNECT ENV("DATABASE_URL", "sqlite://./live-orders.db")

USE REQUESTLOG()
USE CORS({"origins": ENV("CORS_ORIGIN", "*")})

ROUTE GET  "/"            CALL ShowPage
ROUTE POST "/orders"      CALL CreateOrder
ROUTE GET  "/orders"      CALL ListOrders
ROUTE GET  "/orders/live" CALL LiveOrders

SERVE

FUNCTION ShowPage(req)
  RESPOND 200, Page(), {"content-type": "text/html; charset=utf-8"}
END FUNCTION

FUNCTION CreateOrder(req)
  ' req.body is {} when there is no body, so a missing body is a missing item.
  LET b = req.body
  IF b.item = NIL OR LEN(TRIM(STR(b.item))) = 0 THEN
    THROW HTTPERROR(422, "ITEM IS REQUIRED")
  END IF

  LET qty = 1
  IF b.quantity <> NIL THEN
    TRY
      DIM q AS INTEGER = b.quantity
      qty = q
    CATCH e
      THROW HTTPERROR(422, "QUANTITY MUST BE A WHOLE NUMBER")
    END TRY
  END IF
  IF qty < 1 OR qty > 100 THEN
    THROW HTTPERROR(422, "QUANTITY MUST BE 1 TO 100")
  END IF

  LET order = SQLONE("INSERT INTO orders (id, item, quantity) VALUES ($1, $2, $3) RETURNING id, item, quantity, status, created_at", NewString(), TRIM(STR(b.item)), qty)

  ' PUBLISH returns how many open pages received the event.
  LET listeners = PUBLISH("orders", order, "order")
  LOG "INFO", "ORDER CREATED", {"id": order.id, "listeners": listeners}
  RESPOND 201, {"order": order, "listeners": listeners}
END FUNCTION

FUNCTION ListOrders(req)
  LET rows = SQL("SELECT id, item, quantity, status, created_at FROM orders ORDER BY created_at DESC LIMIT 20")
  RETURN {"orders": rows, "count": LEN(rows)}
END FUNCTION

FUNCTION LiveOrders(req)
  ' Subscribe first, so an order placed while the snapshot is read is not lost.
  SUBSCRIBE("orders")
  LET recent = SQL("SELECT id, item, quantity, status, created_at FROM orders ORDER BY created_at DESC LIMIT 20")
  SSESEND(recent, "snapshot")
  SSEHOLD()
END FUNCTION
