10 REM WebSockets are structured-mode only too (Requirement 21.4).
20 ROUTE GET "/chat" GOSUB 100
30 SERVE
100 LET ID = WSACCEPT()
110 RETURN
