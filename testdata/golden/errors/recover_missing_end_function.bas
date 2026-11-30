' Requirement 17.2: a FUNCTION missing its END FUNCTION is reported once, and
' the next FUNCTION and the code after it are still parsed and checked.
FUNCTION First()
  RETURN 1

FUNCTION Second()
  RETURN 2
END FUNCTION

PRINT Second()
PRINT Third()
