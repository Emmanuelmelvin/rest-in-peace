' WSACCEPT answers 426 to a plain request, and 403 to a cross-origin browser
' request that the default same-host rule or the "origins" option does not allow
' (Requirement 20.1).
ROUTE GET "/ws/same" CALL Same
ROUTE GET "/ws/listed" CALL Listed
SERVE

FUNCTION Same(req)
  WSACCEPT()
END FUNCTION

FUNCTION Listed(req)
  WSACCEPT({"origins": ["https://*.example.com"]})
END FUNCTION
