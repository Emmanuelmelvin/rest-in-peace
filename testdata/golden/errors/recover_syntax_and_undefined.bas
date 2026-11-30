' Requirement 17.1: a syntax error doesn't hide a semantic error later in the
' same file. Both are reported in one run, in line order.
PRINT 1 +
PRINT ghost
