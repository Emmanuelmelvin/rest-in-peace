10 REM Realtime built-ins are compile errors in classic mode (Requirement 21.4)
20 ROUTE GET "/events" GOSUB 100
30 SERVE
100 LET X = SSESEND("hello")
110 RESPOND 200, {"ok": TRUE}
