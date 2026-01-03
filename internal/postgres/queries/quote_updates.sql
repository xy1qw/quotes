-- name: CreateQuoteUpdate :one
INSERT INTO
    quote_updates (id, base, quote, idempotency_key)
VALUES
    ($1, $2, $3, $4) ON CONFLICT (base, quote, idempotency_key)
DO
UPDATE
SET
    id = quote_updates.id
RETURNING
    quote_updates.id;

-- name: MarkQuoteUpdateDone :exec
UPDATE quote_updates
SET
    status = 'done'::quote_update_status,
    finished_at = now(),
    error = NULL
WHERE
    id = $1;

-- name: MarkQuoteUpdateFailed :exec
UPDATE quote_updates
SET
    status = 'failed'::quote_update_status,
    finished_at = now(),
    error = $2
WHERE
    id = $1;

-- name: RequeueJob :exec
UPDATE quote_updates
SET
    status = 'pending'::quote_update_status,
    started_at = NULL,
    retry_count = retry_count + 1
WHERE
    id = $1;

-- name: ClaimPendingQuoteUpdatesBatch :many
WITH
    next AS (
        SELECT
            id
        FROM
            quote_updates
        WHERE
            status = 'pending'::quote_update_status
        ORDER BY
            created_at FOR
        UPDATE SKIP LOCKED
        LIMIT
            $1
    )
UPDATE quote_updates u
SET
    status = 'in_progress'::quote_update_status,
    started_at = now()
FROM
    next
WHERE
    u.id = next.id
RETURNING
    u.id,
    u.base,
    u.quote,
    u.retry_count;