-- name: UpsertQuote :exec
INSERT INTO
  quotes (update_id, price, fetched_at)
VALUES
  ($1, $2, $3) ON CONFLICT (update_id)
DO
UPDATE
SET
  price = EXCLUDED.price,
  fetched_at = EXCLUDED.fetched_at;

-- name: GetQuoteUpdateWithResult :one
SELECT
  u.id,
  u.base,
  u.quote,
  u.status,
  u.created_at,
  u.started_at,
  u.finished_at,
  u.error,
  r.price,
  r.fetched_at
FROM
  quote_updates u
  LEFT JOIN quotes r ON r.update_id = u.id
WHERE
  u.id = $1;

-- name: GetLastQuoteByPair :one
SELECT
  r.price,
  r.fetched_at,
  u.finished_at,
  u.id AS update_id
FROM
  quote_updates u
  JOIN quotes r ON r.update_id = u.id
WHERE
  u.base = $1
  AND u.quote = $2
  AND u.status = 'done'::quote_update_status
ORDER BY
  u.finished_at DESC
LIMIT
  1;