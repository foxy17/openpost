package engagement

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/openpost/backend/internal/models"
	"github.com/stretchr/testify/require"
)

// replySettingsTest is a comment on a post whose AI replies go out by themselves.
func replySettingsTest(t *testing.T) (*Service, AutomationReplyRequest, func(string)) {
	t.Helper()
	s, request, _ := campaignTest(t)
	since := time.Now().UTC().Add(-time.Hour)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := s.db.NewRaw(query, args...).Exec(t.Context())
		require.NoError(t, err)
	}
	_, err := s.db.NewInsert().Model(&models.Publication{ID: "reel", WorkspaceID: "w", CreatedByID: "u", Title: "Reel", Status: "published"}).Exec(t.Context())
	require.NoError(t, err)
	_, err = s.db.NewInsert().Model(&models.Rendition{ID: "reel-ig", PublicationID: "reel", SocialAccountID: "a", TargetKey: "a", Platform: "instagram", Profile: "short_video", Status: "published"}).Exec(t.Context())
	require.NoError(t, err)
	exec("UPDATE engagement_items SET rendition_id = 'reel-ig', created_at = ? WHERE id = 'c'", time.Now().UTC())
	exec("INSERT INTO comment_reply_defaults (workspace_id, workflow_id, updated_at) VALUES ('w', 'wf', ?)", since)
	exec("INSERT INTO comment_reply_posts (publication_id, workspace_id, enabled, enabled_at, delivery, updated_at) VALUES ('reel', 'w', true, ?, 'automatic', ?)", since, since)
	request.Channel, request.Body = "public", "The roof was colder."
	return s, request, func(change string) { exec("UPDATE comment_reply_posts SET " + change) }
}

func sendQueuedReply(t *testing.T, s *Service, reply AutomationReply) error {
	t.Helper()
	var job models.Job
	require.NoError(t, s.db.NewSelect().Model(&job).Where("id = ?", reply.JobID).Scan(t.Context()))
	var input engagementActionJob
	require.NoError(t, json.Unmarshal([]byte(job.Payload), &input))
	return s.performEngagementAction(t.Context(), input)
}

func TestAReplyFollowsTheSettingsAtTheMomentItIsReady(t *testing.T) {
	for change, state := range map[string]string{
		"delivery = 'automatic'":    "sending",
		"delivery = 'review'":       "awaiting_review",
		"delivery = 'default'":      "awaiting_review",
		"enabled = false":           "skipped",
		"enabled_at = now() + '1h'": "skipped",
	} {
		t.Run(change, func(t *testing.T) {
			s, request, set := replySettingsTest(t)
			set(change)
			reply, err := s.AdvanceAutomationReply(t.Context(), request)
			require.NoError(t, err)
			require.Equal(t, state, reply.State)
		})
	}
}

func TestAQueuedReplyStopsWhenTheSettingsChange(t *testing.T) {
	for change, sent := range map[string]bool{"delivery = 'automatic'": true, "delivery = 'review'": false, "enabled = false": false} {
		t.Run(change, func(t *testing.T) {
			s, request, set := replySettingsTest(t)
			reply, err := s.AdvanceAutomationReply(t.Context(), request)
			require.NoError(t, err)
			set(change)
			err = sendQueuedReply(t, s, reply)
			if sent {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, "settings changed")
		})
	}
}

func TestAnApprovedReplyGoesOut(t *testing.T) {
	s, request, set := replySettingsTest(t)
	set("delivery = 'review'")
	_, err := s.AdvanceAutomationReply(t.Context(), request)
	require.NoError(t, err)
	approval := request
	approval.Approve = true
	_, err = s.AdvanceAutomationReply(t.Context(), approval)
	require.NoError(t, err)
	reply, err := s.AdvanceAutomationReply(t.Context(), request)
	require.NoError(t, err)
	require.Equal(t, "sending", reply.State)
	require.NoError(t, sendQueuedReply(t, s, reply))
}
