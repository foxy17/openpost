package publicationpoll_test

import (
	"testing"

	"github.com/openpost/backend/internal/services/publicationpoll"
	"github.com/stretchr/testify/require"
)

func TestJoinedPollsRequireExplicitTextOrOmission(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		mode, body string
		rejected   bool
	}{
		{"text", "First post.\n\nSecond post.\n\nNext?\n1. Yes, please\n2. No", false},
		{"omit", "First post.\n\nSecond post.", false},
		{"native", "", true},
		{"custom", "", true},
		{"legacy", "", true},
		{"", "", true},
	} {
		t.Run(test.mode, func(t *testing.T) {
			draft := publicationpoll.Draft{Content: publicationpoll.Content{Question: "Next?", Options: []publicationpoll.Option{{ID: "yes", Text: "Yes, please"}, {ID: "no", Text: "No"}}, DurationSeconds: 86400}, Destinations: map[string]publicationpoll.Destination{"account": {Mode: publicationpoll.Mode(test.mode)}}}
			body, settings, err := publicationpoll.ResolveJoined([]map[string]any{{}, {"poll": draft}}, "account", "linkedin", "linkedin.post", "First post.\n\nSecond post.", map[string]any{"visibility": "PUBLIC"})
			if test.rejected {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.body, body)
			require.Equal(t, map[string]any{"visibility": "PUBLIC"}, settings)
		})
	}
}

func TestInstagramPollUsesTheCaptionAsItsQuestion(t *testing.T) {
	t.Parallel()
	draft := publicationpoll.Draft{
		Content: publicationpoll.Content{
			Question: "Tea or coffee?", Options: []publicationpoll.Option{{ID: "a", Text: "Tea"}, {ID: "b", Text: "Coffee"}},
			DurationSeconds: 86400, KeepOpen: true,
		},
		Destinations: map[string]publicationpoll.Destination{"ig": {Mode: publicationpoll.ModeNative}, "threads": {Mode: publicationpoll.ModeNative}},
	}
	body, settings, err := publicationpoll.Resolve(map[string]any{"poll": draft}, "ig", "instagram", "instagram.reel", "Morning routine.", nil)
	require.NoError(t, err)
	require.Equal(t, "Morning routine.\n\nTea or coffee?", body)
	require.Equal(t, map[string]any{"poll_options": "Tea\nCoffee", "poll_keep_open": true}, settings)

	_, _, err = publicationpoll.Resolve(map[string]any{"poll": draft}, "threads", "threads", "threads.post", "", nil)
	require.ErrorContains(t, err, "keep open")
}
