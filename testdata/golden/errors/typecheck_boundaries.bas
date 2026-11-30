' Requirement 17.6: a value the compiler can see will fail an AS check is a
' compile error, not a runtime one: DIM, assignment, arguments, RETURN.
DIM count AS INTEGER = "five"
DIM half AS INTEGER = 2.5
DIM whole AS INTEGER = 3.0
DIM opts AS MAP = NIL
DIM tags AS ARRAY = {"a": 1}
count = TRUE
PRINT Tax("ten")
PRINT ENV(42)

FUNCTION Tax(amount AS DECIMAL) AS STRING
  RETURN amount * 2
END FUNCTION
