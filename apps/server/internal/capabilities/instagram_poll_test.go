package capabilities

import (
	"slices"
	"strings"
	"testing"

	"github.com/openpost/backend/internal/models"
	"github.com/stretchr/testify/require"
)

func TestInstagramCaptionPollFormats(t *testing.T) {
	t.Parallel()
	photo := MediaItem{ID: "photo", MimeType: "image/jpeg", Size: 1024, Width: 1080, Height: 1080, AnalysisStatus: "ready", PublicURLReady: true}
	reel := MediaItem{ID: "clip", MimeType: "video/mp4", Size: 1024, Width: 1080, Height: 1920, DurationMS: 15000, AnalysisStatus: "ready", PublicURLReady: true}
	for _, tc := range []struct {
		profile string
		media   []MediaItem
	}{
		{models.ContentProfileImagePost, []MediaItem{photo}},
		{models.ContentProfileCarousel, []MediaItem{photo, reel}},
		{models.ContentProfileShortVideo, []MediaItem{reel}},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			issues := Validate(ProviderInstagram, tc.profile, "Tea or coffee?", "", "", tc.media, map[string]any{"poll_options": "Tea\nCoffee", "poll_keep_open": true})
			for _, issue := range issues {
				require.NotContains(t, issue.Field, "poll", "%+v", issue)
			}
			require.NotEmpty(t, Validate(ProviderInstagram, tc.profile, "Tea?", "", "", tc.media, map[string]any{"poll_options": "Tea"}))
			requireIssueCode(t, Validate(ProviderInstagram, tc.profile, "Tea?", "", "", tc.media, map[string]any{"poll_options": "Tea\n" + strings.Repeat("a", 26)}), "setting_item_too_long")
			requireIssueCode(t, Validate(ProviderInstagram, tc.profile, "Tea?", "", "", tc.media, map[string]any{"poll_options": strings.Join(slices.Repeat([]string{strings.Repeat(`"`, 25)}, 4), "\n")}), "instagram_poll_too_long")
			requireIssueCode(t, Validate(ProviderInstagram, tc.profile, " ", "", "", tc.media, map[string]any{"poll_options": "Tea\nCoffee"}), "instagram_poll_caption_required")
		})
	}
	require.False(t, slices.ContainsFunc(instagramSettings(models.ContentProfileStory), func(field SettingDefinition) bool { return strings.HasPrefix(field.Key, "poll_") }))
}

func TestInstagramLoginCannotPublishPolls(t *testing.T) {
	t.Parallel()
	capability, ok := FindOutput(ProviderInstagram, "instagram.reel")
	require.True(t, ok)
	// The catalog is shared; resolving copies its settings.
	capability.Settings = slices.Clone(capability.Settings)
	resolved := ResolvedCapability{Capability: capability, Compatible: true}
	ApplyInstagramLoginSettings(&resolved, map[string]any{"poll_options": "Tea\nCoffee"})
	require.False(t, resolved.Compatible)
	index := slices.IndexFunc(resolved.Settings, func(field SettingDefinition) bool { return field.Key == "poll_options" })
	require.GreaterOrEqual(t, index, 0)
	require.NotEmpty(t, resolved.Settings[index].UnavailableReason)
}

// The composer offers "Add poll" before any media is attached.
func TestInstagramOffersPollsBeforeMediaIsAttached(t *testing.T) {
	t.Parallel()
	resolved := Resolve(ProviderInstagram, ResolveInput{Segments: []ResolveSegment{{Body: "Tea or coffee?"}}})
	require.True(t, slices.ContainsFunc(resolved.Settings, func(field SettingDefinition) bool { return field.Key == "poll_options" }), "%s", resolved.OutputProfile)
}
