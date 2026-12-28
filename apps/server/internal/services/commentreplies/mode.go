// Package commentreplies answers one question for the workflow engine and the
// Inbox: what do the comment reply settings say about a comment right now?
package commentreplies

import (
	"context"
	"database/sql"
	"errors"

	"github.com/uptrace/bun"
)

const (
	// Unmanaged marks a reply that belongs to an ordinary workflow.
	Unmanaged = ""
	Off       = "off"
	Review    = "review"
	Automatic = "automatic"
)

// settings joins an engagement_item to the settings that turn its replies on.
// Only Instagram comments written after the switch count.
const settings = `FROM renditions r
	JOIN publications p ON p.id = r.publication_id
	JOIN comment_reply_defaults d ON d.workspace_id = p.workspace_id
	LEFT JOIN comment_reply_posts s ON s.publication_id = p.id
	WHERE r.id = engagement_item.rendition_id AND r.platform = 'instagram' AND p.workspace_id = engagement_item.workspace_id
		AND CASE WHEN s.publication_id IS NULL THEN p.created_at >= d.new_posts_since ELSE s.enabled END
		AND LEAST(engagement_item.remote_created_at, engagement_item.created_at) >= COALESCE(s.enabled_at, d.new_posts_since)`

// WhereOn keeps the engagement items whose post has replies on.
func WhereOn(query *bun.SelectQuery) *bun.SelectQuery {
	return query.Where("EXISTS (SELECT 1 " + settings + ")")
}

// Mode reads the current settings for a reply that a workflow wants to send.
// Runs keep the settings they started with, so check this before sending.
func Mode(ctx context.Context, db bun.IDB, workflowID, itemID string) (string, error) {
	var mode string
	err := db.NewRaw(`SELECT COALESCE((SELECT COALESCE(NULLIF(s.delivery, 'default'), d.delivery) `+settings+`), 'off')
		FROM engagement_items AS engagement_item
		JOIN comment_reply_defaults owner ON owner.workspace_id = engagement_item.workspace_id AND owner.workflow_id = ?
		WHERE engagement_item.id = ?`, workflowID, itemID).Scan(ctx, &mode)
	if errors.Is(err, sql.ErrNoRows) {
		return Unmanaged, nil
	}
	return mode, err
}
