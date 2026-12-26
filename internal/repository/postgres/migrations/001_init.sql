CREATE TABLE IF NOT EXISTS quote_updates (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    base            CHAR(3) NOT NULL,
    quote           CHAR(3) NOT NULL,
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'processing', 'done', 'failed')),
    price           NUMERIC(30, 8),
    rate_date       DATE,
    error           TEXT,
    attempts        INT NOT NULL DEFAULT 0,
    locked_at       TIMESTAMPTZ,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (base <> quote),
    CHECK (status <> 'done' OR price IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS quote_updates_queue_idx
    ON quote_updates (created_at)
    WHERE status IN ('pending', 'processing');

CREATE INDEX IF NOT EXISTS quote_updates_latest_idx
    ON quote_updates (base, quote, updated_at DESC)
    WHERE status = 'done';

CREATE TABLE IF NOT EXISTS idempotency_keys (
    key        TEXT PRIMARY KEY,
    update_id  UUID NOT NULL REFERENCES quote_updates (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
