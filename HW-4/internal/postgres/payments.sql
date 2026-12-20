CREATE TABLE IF NOT EXISTS accounts (
    user_id TEXT PRIMARY KEY,
    balance BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0)
);

CREATE TABLE IF NOT EXISTS inbox (
    event_id TEXT PRIMARY KEY,
    order_id TEXT NOT NULL UNIQUE,
    user_id TEXT NOT NULL,
    amount BIGINT NOT NULL CHECK (amount > 0),
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ,
    result_status TEXT CHECK (result_status IN ('FINISHED', 'CANCELLED')),
    CHECK ((processed_at IS NULL) = (result_status IS NULL))
);

CREATE INDEX IF NOT EXISTS inbox_pending ON inbox (received_at, event_id)
    WHERE processed_at IS NULL;
