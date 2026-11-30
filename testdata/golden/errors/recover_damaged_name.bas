' Requirement 17.1: the broken DIM may well have declared total, so its later
' use is not reported as undefined. The real mistake on line 6 still is.
DIM total AS NUMBER = 1 +
PRINT total
PRINT total * 2
PRINT nope
