' Requirement 17.6: only what is certain to fail is a compile error. Every
' line here compiles and runs: untyped values keep their runtime checks, +
' joins text, whole NUMBERs fit an INTEGER, and DECIMAL mixes with numbers.
x = "5"
PRINT "A" + 1
PRINT x & 1
DIM n AS INTEGER = 3.0
DIM d AS DECIMAL = 5
DIM m AS MAP = {}
PRINT n + 1; " "; d * 2 + 1; " "; d < 3; " "; LEN(m)
PRINT 1 = "1"; " "; NIL = 0; " "; NOT 5
IF "yes" THEN PRINT "TRUTHY"
TRY
  PRINT x - 1
CATCH e
  PRINT "RUNTIME "; e.kind
END TRY
