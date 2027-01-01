package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/platform"
)

// PostPoll is the latest stored result of the poll on one published output.
type PostPoll struct {
	RenditionID string    `json:"rendition_id"`
	AccountID   string    `json:"account_id"`
	Platform    string    `json:"platform"`
	CheckedAt   time.Time `json:"checked_at"`
	platform.PollResults
}

// syncPoll reads the votes of an output that was published with a poll. A
// failure keeps the last result and never costs the post its other numbers.
func (s *Service) syncPoll(ctx context.Context, adapter platform.AnalyticsAdapter, token string, rendition models.Rendition) {
	source, ok := adapter.(platform.PollResultsAdapter)
	if !ok || rendition.ExternalID == "" {
		return
	}
	if err := s.readPoll(ctx, source, token, rendition); err != nil {
		log.Printf("poll results for %s: %v", rendition.ID, err)
	}
}

func (s *Service) readPoll(ctx context.Context, source platform.PollResultsAdapter, token string, rendition models.Rendition) error {
	var wanted bool
	// The answers can sit in the output's settings, its part's or the post's.
	// A day after voting ends the votes are final.
	if err := s.db.NewRaw(`SELECT EXISTS (
    SELECT 1 FROM renditions AS output
    LEFT JOIN rendition_segments AS part ON part.rendition_id = output.id
    LEFT JOIN publication_segments AS shared ON shared.id = part.publication_segment_id
    WHERE output.id = ?
      AND (output.settings_json ->> 'poll_options' <> '' OR part.settings_json ->> 'poll_options' <> '' OR shared.settings_json ->> 'poll_options' <> ''))
  AND NOT EXISTS (
    SELECT 1 FROM rendition_polls
    WHERE rendition_id = ? AND checked_at >= (result_json ->> 'ends_at')::timestamptz + interval '1 day')`, rendition.ID, rendition.ID).
		Scan(ctx, &wanted); err != nil {
		return fmt.Errorf("look for a poll: %w", err)
	}
	if !wanted {
		return nil
	}
	results, err := source.FetchPollResults(ctx, token, rendition.ExternalID)
	if err != nil || results == nil {
		return err
	}
	encoded, err := json.Marshal(results)
	if err != nil {
		return fmt.Errorf("encode poll results: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO rendition_polls (rendition_id, result_json, checked_at) VALUES (?, ?::jsonb, ?)
    ON CONFLICT (rendition_id) DO UPDATE SET result_json = EXCLUDED.result_json, checked_at = EXCLUDED.checked_at`,
		rendition.ID, string(encoded), s.now()); err != nil {
		return fmt.Errorf("save poll results: %w", err)
	}
	return nil
}

// PostPolls returns the stored poll results of one post.
func (s *Service) PostPolls(ctx context.Context, workspaceID, publicationID string) ([]PostPoll, error) {
	var rows []struct {
		RenditionID string
		AccountID   string
		Platform    string
		ResultJSON  string
		CheckedAt   time.Time
	}
	if err := s.db.NewRaw(`SELECT poll.rendition_id, output.social_account_id AS account_id, output.platform, poll.result_json, poll.checked_at
    FROM rendition_polls AS poll
    JOIN renditions AS output ON output.id = poll.rendition_id
    JOIN publications AS post ON post.id = output.publication_id
    WHERE post.id = ? AND post.workspace_id = ?
    ORDER BY output.position, output.id`, publicationID, workspaceID).Scan(ctx, &rows); err != nil {
		return nil, fmt.Errorf("load poll results: %w", err)
	}
	polls := make([]PostPoll, 0, len(rows))
	for _, row := range rows {
		poll := PostPoll{RenditionID: row.RenditionID, AccountID: row.AccountID, Platform: row.Platform, CheckedAt: row.CheckedAt}
		if err := json.Unmarshal([]byte(row.ResultJSON), &poll.PollResults); err != nil {
			return nil, fmt.Errorf("decode poll results: %w", err)
		}
		polls = append(polls, poll)
	}
	return polls, nil
}
