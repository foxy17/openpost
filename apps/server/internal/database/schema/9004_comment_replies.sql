-- Fork migration. AI replies to comments: one row of defaults per workspace,
-- and one row per post that was set up on its own. All posts share one
-- automation, which reads these rows when a comment arrives.
CREATE TABLE comment_reply_defaults (
    workspace_id text PRIMARY KEY REFERENCES workspaces (id) ON DELETE CASCADE,
    workflow_id text REFERENCES workflows (id) ON DELETE SET NULL,
    context text NOT NULL DEFAULT '',
    model text NOT NULL DEFAULT '',
    delivery text NOT NULL DEFAULT 'review' CHECK (delivery IN ('review', 'automatic')),
    daily_limit integer NOT NULL DEFAULT 50 CHECK (daily_limit BETWEEN 1 AND 1000),
    -- Posts created from this moment on start with replies on. Empty is off.
    new_posts_since timestamptz,
    updated_at timestamptz NOT NULL
);

CREATE TABLE comment_reply_posts (
    publication_id text PRIMARY KEY REFERENCES publications (id) ON DELETE CASCADE,
    workspace_id text NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    enabled boolean NOT NULL,
    -- Older comments never get a reply.
    enabled_at timestamptz,
    context text NOT NULL DEFAULT '',
    context_mode text NOT NULL DEFAULT 'add' CHECK (context_mode IN ('add', 'replace')),
    model text NOT NULL DEFAULT '',
    delivery text NOT NULL DEFAULT 'default' CHECK (delivery IN ('default', 'review', 'automatic')),
    updated_at timestamptz NOT NULL,
    CHECK (NOT enabled OR enabled_at IS NOT NULL)
);
CREATE INDEX comment_reply_posts_workspace ON comment_reply_posts (workspace_id);

-- A person approved this reply, so later settings no longer hold it back.
ALTER TABLE engagement_automation_replies ADD COLUMN approved_at timestamptz;
