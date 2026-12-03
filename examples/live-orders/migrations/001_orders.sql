-- Portable SQL schema for both PostgreSQL (production) and SQLite (local/tests).
CREATE TABLE orders (
  id         TEXT PRIMARY KEY,
  item       TEXT NOT NULL,
  quantity   INTEGER NOT NULL DEFAULT 1,
  status     TEXT NOT NULL DEFAULT 'NEW',
  created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_orders_created_at ON orders(created_at);
