-- Portable SQL schema for both PostgreSQL (production) and SQLite (local/tests).
CREATE TABLE messages (
  id      TEXT PRIMARY KEY,
  room    TEXT NOT NULL,
  author  TEXT NOT NULL,
  line    TEXT NOT NULL,
  sent_ms INTEGER NOT NULL
);

CREATE INDEX idx_messages_room ON messages(room, sent_ms);

-- One-time tickets that let a browser open a WebSocket (browsers cannot set
-- an Authorization header on one). A ticket is issued to a verified JWT user,
-- lives for 30 seconds and is deleted when it is used.
CREATE TABLE tickets (
  id         TEXT PRIMARY KEY,
  username   TEXT NOT NULL,
  expires_ms INTEGER NOT NULL
);
