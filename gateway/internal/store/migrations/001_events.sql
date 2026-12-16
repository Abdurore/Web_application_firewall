-- 001: the events table. One row per gateway decision.
CREATE TABLE events (
    id               BIGSERIAL   PRIMARY KEY,
    ts               TIMESTAMPTZ NOT NULL,
    request_id       TEXT        NOT NULL,
    method           TEXT        NOT NULL,
    path             TEXT        NOT NULL,
    client_ip        INET,
    score            INTEGER     NOT NULL DEFAULT 0,
    matched_rule_ids TEXT[]      NOT NULL DEFAULT '{}',
    categories       TEXT[]      NOT NULL DEFAULT '{}',
    action           TEXT        NOT NULL
                     CHECK (action IN ('allowed', 'blocked', 'would_block', 'blocked_oversize')),
    mode             TEXT        NOT NULL,
    upstream_status  INTEGER     NOT NULL DEFAULT 0,
    duration_ms      BIGINT      NOT NULL DEFAULT 0,
    excerpt          TEXT        NOT NULL DEFAULT ''
);

-- Time-range queries, stats windows and retention all filter on ts.
CREATE INDEX events_ts_idx        ON events (ts);
CREATE INDEX events_action_idx    ON events (action);
CREATE INDEX events_client_ip_idx ON events (client_ip);
-- GIN index makes "categories @> ARRAY['xss']" fast (an index over array elements).
CREATE INDEX events_categories_idx ON events USING GIN (categories);
