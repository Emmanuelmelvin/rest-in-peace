' A per-request realtime built-in outside a ROUTE handler raises ?HTTP ERROR
' with a hint, as RESPOND does (Requirement 21.4).
PRINT "STARTING"
SSESEND("nobody is listening")
PRINT "NEVER REACHED"
