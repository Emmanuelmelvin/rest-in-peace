' AS MAP is checked when the program runs. The value comes from an untyped
' variable here; DIM m AS MAP = [1, 2, 3] is a compile error (task 8.3).
x = [1, 2, 3]
DIM m AS MAP = x
PRINT m
