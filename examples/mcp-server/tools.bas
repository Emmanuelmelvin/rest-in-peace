' tools.bas — the tools this MCP server offers (pure: no DB, no HTTP).
' notify and countdown need the request, so main.bas runs them.

EXPORT FUNCTION ToolText(text) AS MAP
  RETURN {"content": [{"type": "text", "text": text}], "isError": FALSE}
END FUNCTION

' A tool failure is a normal result with isError set, not a JSON-RPC error,
' so the model can read it and try again.
EXPORT FUNCTION ToolFail(text) AS MAP
  RETURN {"content": [{"type": "text", "text": text}], "isError": TRUE}
END FUNCTION

EXPORT FUNCTION ToolList() AS ARRAY
  LET echo = {"name": "echo", "description": "Return the text unchanged.", "inputSchema": {"type": "object", "properties": {"text": {"type": "string"}}, "required": ["text"]}}
  LET add = {"name": "add", "description": "Add two numbers.", "inputSchema": {"type": "object", "properties": {"a": {"type": "number"}, "b": {"type": "number"}}, "required": ["a", "b"]}}
  LET shout = {"name": "shout", "description": "Return the text in upper case.", "inputSchema": {"type": "object", "properties": {"text": {"type": "string"}}, "required": ["text"]}}
  LET notify = {"name": "notify", "description": "Push a log message to this session's GET /mcp event stream.", "inputSchema": {"type": "object", "properties": {"message": {"type": "string"}}, "required": ["message"]}}
  LET countdown = {"name": "countdown", "description": "Count down from count (1 to 10), sending progress events when the client accepts an event stream.", "inputSchema": {"type": "object", "properties": {"count": {"type": "integer", "minimum": 1, "maximum": 10}}, "required": ["count"]}}
  RETURN [echo, add, shout, notify, countdown]
END FUNCTION

EXPORT FUNCTION HasTool(name) AS BOOLEAN
  FOR EACH t IN ToolList()
    IF t.name = name THEN
      RETURN TRUE
    END IF
  NEXT
  RETURN FALSE
END FUNCTION

' Runs the tools that need nothing but their arguments.
EXPORT FUNCTION RunTool(name, args)
  IF args = NIL THEN
    args = {}
  END IF
  SELECT CASE name
    CASE "echo"
      IF args.text = NIL THEN
        RETURN ToolFail("TEXT IS REQUIRED")
      END IF
      RETURN ToolText(STR(args.text))
    CASE "shout"
      IF args.text = NIL THEN
        RETURN ToolFail("TEXT IS REQUIRED")
      END IF
      RETURN ToolText(UPPER(STR(args.text)))
    CASE "add"
      IF args.a = NIL OR args.b = NIL THEN
        RETURN ToolFail("A AND B ARE REQUIRED")
      END IF
      LET sum = NIL
      TRY
        DIM x AS NUMBER = args.a
        DIM y AS NUMBER = args.b
        sum = x + y
      CATCH e
        RETURN ToolFail("A AND B MUST BE NUMBERS")
      END TRY
      RETURN ToolText(STR(sum))
    CASE ELSE
      RETURN ToolFail("UNKNOWN TOOL")
  END SELECT
END FUNCTION
