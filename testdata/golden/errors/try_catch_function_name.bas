' A CATCH variable cannot reuse a FUNCTION's name, just as an assignment
' cannot. It used to reach codegen and report an internal error.
FUNCTION Load()
  TRY
    RETURN 1
  CATCH Load
    RETURN 2
  END TRY
END FUNCTION
PRINT Load()
