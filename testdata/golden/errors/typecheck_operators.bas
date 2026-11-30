' Requirement 17.6: an operator the compiler can see will fail is a compile
' error. Each rule mirrors rt/ops.go.
DIM price AS DECIMAL = DECIMAL("9.99")
DIM ratio AS NUMBER = price
PRINT "A" - 1
PRINT price MOD 2
PRINT -"x"
PRINT TRUE + 1
PRINT "a" < 1
PRINT [1] < [2]
PRINT NIL * 3
