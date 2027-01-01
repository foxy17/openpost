package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// PollResults is how people voted in one published poll so far.
type PollResults struct {
	Options    []PollOptionResult `json:"options" nullable:"false"`
	TotalVotes int64              `json:"total_votes"`
	// EndsAt is when voting closes. A poll that stays open has none.
	EndsAt *time.Time `json:"ends_at,omitempty"`
}

type PollOptionResult struct {
	Text string `json:"text"`
	// Share is this answer's part of all votes, from 0 to 1.
	Share float64 `json:"share"`
}

// PollResultsAdapter reads the votes of a published poll. It returns nil for a
// post without one.
type PollResultsAdapter interface {
	FetchPollResults(ctx context.Context, accessToken, externalID string) (*PollResults, error)
}

// FetchPollResults reads a caption poll, which Instagram shares only with
// accounts connected through Facebook Login:
// https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-media/poll_attachment
func (i *InstagramAdapter) FetchPollResults(ctx context.Context, accessToken, externalID string) (*PollResults, error) {
	if i.instagramLogin {
		return nil, nil
	}
	body, err := doMetaRequest(ctx, http.MethodGet, i.graphURL(url.PathEscape(externalID)+"/poll_attachment")+"?date_format=U", nil, bearerHeaders(accessToken))
	if err != nil {
		return nil, fmt.Errorf("instagram poll results: %w", normalizeMetaPublishError(err))
	}
	var response struct {
		Poll map[string]json.RawMessage `json:"poll_attachment"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decoding instagram poll results: %w", err)
	}
	if response.Poll == nil {
		return nil, nil
	}
	return instagramPollResults(response.Poll)
}

func instagramPollResults(poll map[string]json.RawMessage) (*PollResults, error) {
	results := &PollResults{Options: []PollOptionResult{}}
	for _, key := range []string{"option_a", "option_b", "option_c", "option_d"} {
		raw, present := poll[key]
		if !present {
			continue
		}
		var text string
		share, known := analyticsFloat(poll[key+"_votes_percentage"])
		if json.Unmarshal(raw, &text) != nil || !known || share < 0 || share > 1 {
			return nil, fmt.Errorf("instagram poll results: unexpected value for %s", key)
		}
		results.Options = append(results.Options, PollOptionResult{Text: text, Share: share})
	}
	total, known := analyticsInt(poll["total_votes"])
	if len(results.Options) == 0 || !known {
		return nil, errors.New("instagram poll results: no answers or total in the response")
	}
	results.TotalVotes = total
	if seconds, ok := analyticsInt(poll["expiration_timestamp"]); ok && seconds > 0 {
		end := time.Unix(seconds, 0).UTC()
		results.EndsAt = &end
	}
	return results, nil
}
