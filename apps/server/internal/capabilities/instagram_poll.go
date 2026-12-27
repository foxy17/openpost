package capabilities

import (
	"errors"
	"strings"

	"github.com/openpost/backend/internal/providerlimits"
)

// The caption is the poll question. Meta ends voting after three days unless
// the poll is kept open; it offers no other duration.
func instagramPollSettings() []SettingDefinition {
	// Text keeps the poll available while a draft waits for its media.
	shapes := []string{MediaShapeText, MediaShapeSingleImage, MediaShapeMultipleImage, MediaShapeMixedMedia, MediaShapeVideo}
	return []SettingDefinition{
		{Key: "poll_options", Label: "Poll", Type: "textarea", Control: "poll", Scope: SettingScopeSegment, MediaShapes: shapes, Constraints: SettingConstraint{
			MinItems: providerlimits.InstagramPollMinOptions, MaxItems: providerlimits.InstagramPollMaxOptions,
			MinLength: 1, MaxLength: providerlimits.InstagramPollOptionMaxCharacters,
		}, Help: "The caption is the poll question. Voting closes after 3 days unless you keep it open."},
		{Key: "poll_keep_open", Label: "Keep voting open", Type: "boolean", Scope: SettingScopeSegment, MediaShapes: shapes, Dependencies: []SettingCondition{{Key: "poll_options", Operator: "present"}}},
	}
}

// The setting constraints cover answer count and length. These rules span the
// caption and the encoded poll.
func validateInstagramPoll(capability Capability, body string, settings map[string]any) []ValidationIssue {
	options := settingsValue(settings, "poll_options")
	if capability.Provider != ProviderInstagram || options == "" {
		return nil
	}
	issue := func(code string, err error) ValidationIssue {
		return ValidationIssue{
			Severity: "error", Code: code, Message: strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + ".",
			Provider: capability.Provider, Profile: capability.Profile, Field: "poll_options",
		}
	}
	var issues []ValidationIssue
	if err := providerlimits.ValidateInstagramPollCaption(body); err != nil {
		issues = append(issues, issue("instagram_poll_caption_required", err))
	}
	if _, err := providerlimits.InstagramPollAttachment(strings.Split(options, "\n")); errors.Is(err, providerlimits.ErrInstagramPollTooLong) {
		issues = append(issues, issue("instagram_poll_too_long", err))
	}
	return issues
}
