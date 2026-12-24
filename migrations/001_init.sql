CREATE TABLE IF NOT EXISTS orders (
  id text PRIMARY KEY,
  customer_id text NOT NULL,
  paid integer NOT NULL CHECK (paid >= 0),
  refunded integer NOT NULL CHECK (refunded BETWEEN 0 AND paid),
  status text NOT NULL,
  delivered_at text NOT NULL,
  pending text NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS orders_customer ON orders(customer_id);

CREATE TABLE IF NOT EXISTS messages (
  id text PRIMARY KEY,
  seq bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
  customer_id text NOT NULL,
  received_at text NOT NULL,
  body text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  status text NOT NULL DEFAULT 'queued' CHECK (status IN
    ('queued','processing','executing','completed','review','blocked','rejected','uncertain')),
  assessment jsonb NOT NULL DEFAULT '{"checks":[]}'
);
CREATE INDEX IF NOT EXISTS messages_customer ON messages(customer_id,seq);
CREATE INDEX IF NOT EXISTS messages_status ON messages(status,seq);

CREATE TABLE IF NOT EXISTS ai_calls (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  message_id text NOT NULL REFERENCES messages(id),
  elapsed_ms bigint NOT NULL,
  tokens integer NOT NULL,
  failed boolean NOT NULL,
  disagreed boolean NOT NULL
);
