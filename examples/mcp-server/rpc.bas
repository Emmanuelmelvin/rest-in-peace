' rpc.bas — JSON-RPC 2.0 and MCP transport helpers (pure: no DB, no HTTP).

EXPORT FUNCTION SupportedVersions() AS ARRAY
  RETURN ["2025-11-25", "2025-06-18", "2025-03-26"]
END FUNCTION

' The server answers with the client's version if it knows it, else its latest.
EXPORT FUNCTION Negotiate(requested) AS STRING
  IF requested <> NIL AND CONTAINS(SupportedVersions(), requested) THEN
    RETURN requested
  END IF
  RETURN "2025-11-25"
END FUNCTION

EXPORT FUNCTION RpcResult(id, result) AS MAP
  RETURN {"jsonrpc": "2.0", "id": id, "result": result}
END FUNCTION

EXPORT FUNCTION RpcError(id, code, message) AS MAP
  RETURN {"jsonrpc": "2.0", "id": id, "error": {"code": code, "message": message}}
END FUNCTION

' True when the client accepts a text/event-stream response.
EXPORT FUNCTION WantsSSE(accept) AS BOOLEAN
  IF accept = NIL THEN
    RETURN FALSE
  END IF
  RETURN CONTAINS(LOWER(accept), "text/event-stream")
END FUNCTION

' A request with no Origin header (a non-browser client) is allowed. A browser
' request must match one of the comma-separated allowed origins, which blocks
' DNS-rebinding attacks against a local server.
EXPORT FUNCTION OriginAllowed(origin, allowed) AS BOOLEAN
  IF origin = NIL THEN
    RETURN TRUE
  END IF
  FOR EACH o IN SPLIT(allowed, ",")
    IF TRIM(o) = origin THEN
      RETURN TRUE
    END IF
  NEXT
  RETURN FALSE
END FUNCTION

' A server-to-client JSON-RPC notification (no id, so no reply is expected).
EXPORT FUNCTION Notification(method, params) AS MAP
  RETURN {"jsonrpc": "2.0", "method": method, "params": params}
END FUNCTION
