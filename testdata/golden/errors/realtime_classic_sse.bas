10 REM Realtime built-ins are structured-mode only (Requirement 21.4):
20 REM classic handlers run one at a time, so a stream would block them all.
30 ROUTE GET "/events" GOSUB 100
40 SERVE
100 LET X = SSESEND("tick")
110 RETURN
