' Requirement 17.2: a missing WEND before a FUNCTION is reported once. The
' FUNCTION in column 1 ends the open block, so it isn't reported as nested.
n = 0
WHILE n < 3
  n = n + 1

FUNCTION Double(x)
  RETURN x * 2
END FUNCTION

PRINT Double(n)
