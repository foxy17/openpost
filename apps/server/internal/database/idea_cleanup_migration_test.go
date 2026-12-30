package database_test

import (
	"testing"

	"github.com/openpost/backend/internal/database"
	"github.com/openpost/backend/internal/testdb"
	"github.com/stretchr/testify/require"
)

// Ideas saved before the update learn which workflow step saved them, and
// nothing is given a date to be deleted.
func TestMigrateNamesTheWorkflowOfSavedIdeas(t *testing.T) {
	t.Parallel()
	db := testdb.New(t)
	ctx := t.Context()
	idea := `INSERT INTO scratchpad_items (id, workspace_id, text, source_url, source_author, source_excerpt, draft_text) VALUES `
	run := `INSERT INTO workflow_runs (id, workflow_id, workspace_id, workflow_name, workflow_revision, mode, state, definition_json, authority_json, source_json, remaining_json, results_json, created_at, updated_at) VALUES `
	for _, statement := range []string{
		`INSERT INTO users (id, email, created_at) VALUES ('user-1', 'owner@example.test', now())`,
		`INSERT INTO organizations (id, name, created_by) VALUES ('org-1', 'Org', 'user-1')`,
		`INSERT INTO workspaces (id, organization_id, name) VALUES ('ws-1', 'org-1', 'Studio')`,
		`INSERT INTO workflows (id, workspace_id, name, draft_json, created_at, updated_at) VALUES ('story', 'ws-1', 'Story', '{}', now(), now())`,
		idea + `('saved', 'ws-1', 'Script', '', '', '', ''), ('typed', 'ws-1', 'Mine', '', '', '', '')`,
		run + `('good', 'story', 'ws-1', 'Story', 1, 'live', 'succeeded', '{}', '{}', '{}', '[]', '[{"step_id":"plan","kind":"ai_text","output":{"id":"typed"}},{"step_id":"save","kind":"save_idea","output":{"id":"saved"}}]', now(), now())`,
		run + `('odd', 'story', 'ws-1', 'Story', 1, 'live', 'failed', '{}', '{}', '{}', '[]', 'null', now(), now())`,
		`ALTER TABLE scratchpad_items DROP COLUMN workflow_id, DROP COLUMN workflow_step_id, DROP COLUMN delete_at`,
		`DELETE FROM schema_versions WHERE version = 9005`,
	} {
		_, err := db.ExecContext(ctx, statement)
		require.NoError(t, err, statement)
	}

	require.NoError(t, database.Migrate(ctx, db))

	var origins []string
	require.NoError(t, db.NewRaw(`SELECT concat_ws('/', id, workflow_id, workflow_step_id, delete_at) FROM scratchpad_items ORDER BY id`).Scan(ctx, &origins))
	require.Equal(t, []string{"saved/story/save", "typed/"}, origins)
}
