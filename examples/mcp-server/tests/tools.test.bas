' tools.test.bas — Unit tests for the tool registry and the pure tools.
IMPORT { ToolList, HasTool, RunTool } FROM "../tools.bas"

TEST "LISTS EVERY TOOL WITH A SCHEMA"
  LET tools = ToolList()
  EXPECT LEN(tools) = 5
  FOR EACH t IN tools
    EXPECT t.name <> NIL
    EXPECT t.description <> NIL
    EXPECT t.inputSchema.type = "object"
  NEXT
  EXPECT HasTool("echo") = TRUE
  EXPECT HasTool("nope") = FALSE
END TEST

TEST "ECHO AND SHOUT RETURN TEXT"
  LET a = RunTool("echo", {"text": "hi"})
  EXPECT a.isError = FALSE
  EXPECT a.content[0].text = "hi"
  EXPECT RunTool("shout", {"text": "hi"}).content[0].text = "HI"
END TEST

TEST "ADD SUMS NUMBERS"
  EXPECT RunTool("add", {"a": 2, "b": 3}).content[0].text = "5"
END TEST

TEST "BAD ARGUMENTS GIVE A TOOL ERROR, NOT A CRASH"
  EXPECT RunTool("echo", {}).isError = TRUE
  EXPECT RunTool("echo", NIL).isError = TRUE
  EXPECT RunTool("add", {"a": 1}).isError = TRUE
  EXPECT RunTool("add", {"a": "x", "b": 1}).isError = TRUE
END TEST
