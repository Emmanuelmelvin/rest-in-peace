-- Portable SQL schema for both PostgreSQL (production) and SQLite (local/tests).
-- One row per MCP session (the Mcp-Session-Id header).
CREATE TABLE mcp_sessions (
  id               TEXT PRIMARY KEY,
  protocol_version TEXT NOT NULL,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
