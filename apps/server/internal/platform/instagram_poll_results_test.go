package platform

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// answerPoll plays Instagram's poll edge and returns the requested addresses.
func answerPoll(t *testing.T, status int, body string) *[]string {
	t.Helper()
	t.Setenv("META_GRAPH_API_VERSION", "v25.0")
	original := httpClient
	t.Cleanup(func() { httpClient = original })
	asked := &[]string{}
	httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "Bearer token", r.Header.Get("Authorization"))
		*asked = append(*asked, r.URL.String())
		response := jsonResponse(r, body)
		response.StatusCode = status
		return response, nil
	})}
	return asked
}

func TestInstagramPollResults(t *testing.T) {
	asked := answerPoll(t, http.StatusOK, `{"poll_attachment":{"option_a":"Let her in","option_b":"Trust the dog","option_c":"Run",
		"option_a_votes_percentage":0.25,"option_b_votes_percentage":0.75,"option_c_votes_percentage":0,"total_votes":8,"expiration_timestamp":1798914600}}`)
	results, err := NewInstagramAdapter("id", "secret", "").FetchPollResults(t.Context(), "token", "123")
	require.NoError(t, err)
	require.Equal(t, []string{"https://graph.facebook.com/v25.0/123/poll_attachment?date_format=U"}, *asked)
	end := time.Unix(1798914600, 0).UTC()
	require.Equal(t, &PollResults{TotalVotes: 8, EndsAt: &end, Options: []PollOptionResult{
		{Text: "Let her in", Share: 0.25}, {Text: "Trust the dog", Share: 0.75}, {Text: "Run", Share: 0},
	}}, results)
}

func TestInstagramPollThatStaysOpenHasNoEnd(t *testing.T) {
	answerPoll(t, http.StatusOK, `{"poll_attachment":{"option_a":"A","option_b":"B","option_a_votes_percentage":0,"option_b_votes_percentage":0,"total_votes":0}}`)
	results, err := NewInstagramAdapter("id", "secret", "").FetchPollResults(t.Context(), "token", "123")
	require.NoError(t, err)
	require.Nil(t, results.EndsAt)
	require.Zero(t, results.TotalVotes)
}

func TestInstagramPollResultsNeverGuess(t *testing.T) {
	adapter := NewInstagramAdapter("id", "secret", "")
	answerPoll(t, http.StatusOK, `{"poll_attachment":null}`)
	results, err := adapter.FetchPollResults(t.Context(), "token", "123")
	require.NoError(t, err)
	require.Nil(t, results)

	for name, body := range map[string]string{
		"share missing": `{"poll_attachment":{"option_a":"A","option_b":"B","option_a_votes_percentage":1,"total_votes":3}}`,
		"whole percent": `{"poll_attachment":{"option_a":"A","option_b":"B","option_a_votes_percentage":62,"option_b_votes_percentage":38,"total_votes":3}}`,
		"no total":      `{"poll_attachment":{"option_a":"A","option_b":"B","option_a_votes_percentage":1,"option_b_votes_percentage":0}}`,
		"no answers":    `{"poll_attachment":{"total_votes":3}}`,
	} {
		answerPoll(t, http.StatusOK, body)
		_, err := adapter.FetchPollResults(t.Context(), "token", "123")
		require.Error(t, err, name)
	}
	answerPoll(t, http.StatusBadRequest, `{"error":{"message":"refused","code":100}}`)
	_, err = adapter.FetchPollResults(t.Context(), "token", "123")
	require.Error(t, err)
}
