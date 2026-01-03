-- +goose Up
-- +goose StatementBegin
CREATE TYPE quote_update_status AS ENUM('pending', 'in_progress', 'done', 'failed');

CREATE TABLE
    quote_updates (
        id UUID PRIMARY KEY,
        base CHAR(3) NOT NULL,
        quote CHAR(3) NOT NULL,
        idempotency_key TEXT NULL,
        status quote_update_status NOT NULL DEFAULT 'pending',
        retry_count SMALLINT NOT NULL DEFAULT 0,
        created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
        started_at TIMESTAMPTZ,
        finished_at TIMESTAMPTZ,
        error TEXT,
        CONSTRAINT chk_idem_len CHECK (
            idempotency_key IS NULL
            OR char_length(idempotency_key) <= 128
        )
    );

CREATE UNIQUE INDEX ux_quote_updates_pair_idem ON quote_updates (base, quote, idempotency_key);

CREATE INDEX idx_quote_updates_status_created ON quote_updates (status, created_at);

CREATE INDEX idx_quote_updates_pair_done_finished ON quote_updates (base, quote, finished_at DESC)
WHERE
    status = 'done';

CREATE TABLE
    quotes (
        update_id UUID PRIMARY KEY REFERENCES quote_updates (id) ON DELETE CASCADE,
        price DECIMAL(20, 10) NOT NULL,
        fetched_at TIMESTAMPTZ NOT NULL DEFAULT now()
    );

-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS quotes;

DROP TABLE IF EXISTS quote_updates;

DROP TYPE IF EXISTS quote_update_status;

-- +goose StatementEnd