' Requirement 17.2: a missing END IF is one error at the IF, not a cascade
' over every line after it.
FUNCTION Grade(score)
  IF score >= 50 THEN
    RETURN "PASS"
  RETURN "FAIL"
END FUNCTION

FOR i = 1 TO 3
  PRINT Grade(i * 30)
NEXT
