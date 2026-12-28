-- Fork migration. Prices turn recorded tokens into an estimated cost. A stored
-- cost never changes when a price does.
CREATE TABLE ai_prices (
    model text NOT NULL,
    source text NOT NULL CHECK (source IN ('list', 'manual')),
    maker text NOT NULL DEFAULT '',
    rates jsonb NOT NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (model, source)
);

-- At most one row holds whether prices are fetched and how the last fetch went.
-- It starts empty: a seeded row would clash with the row a backup restores.
CREATE TABLE ai_price_sync (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    automatic boolean NOT NULL DEFAULT true,
    failed boolean NOT NULL DEFAULT false,
    checked_at timestamptz,
    fetched_at timestamptz
);

-- Costs from before this migration keep an empty source: some were estimates.
ALTER TABLE workflow_ai_usage
    ADD COLUMN cached_tokens bigint NOT NULL DEFAULT 0,
    ADD COLUMN cache_write_tokens bigint NOT NULL DEFAULT 0,
    ADD COLUMN cost_source text NOT NULL DEFAULT '' CHECK (cost_source IN ('', 'reported', 'estimated'));
CREATE INDEX workflow_ai_usage_run ON workflow_ai_usage (run_id);
