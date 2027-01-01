-- Fork migration. The latest votes of the poll on a published output.
CREATE TABLE rendition_polls (
    rendition_id text PRIMARY KEY REFERENCES renditions (id) ON DELETE CASCADE,
    result_json jsonb NOT NULL,
    checked_at timestamptz NOT NULL
);
