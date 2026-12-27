package platform

import (
	"encoding/json"
	"errors"

	"github.com/openpost/backend/internal/providerlimits"
)

// InstagramPublishedWithoutPoll is the provider state of a live post whose
// caption poll Instagram could not create. A poll cannot be added afterwards.
const InstagramPublishedWithoutPoll = "instagram:v1:published_without_poll"

func instagramHasPoll(req *PublishRequest) bool {
	return req != nil && settingString(req.Settings, "poll_options") != ""
}

func validateInstagramPollRequest(req *PublishRequest) error {
	if !instagramHasPoll(req) {
		return nil
	}
	profile := req.Profile
	if instagramIsReel(req) {
		profile = "short_video"
	}
	if req.ReplyToID != "" || instagramIsStory(req) || !providerlimits.InstagramPollSupported(profile) {
		return errors.New("an Instagram poll requires a feed post, carousel or Reel")
	}
	if err := providerlimits.ValidateInstagramPollCaption(req.Content); err != nil {
		return err
	}
	_, err := providerlimits.InstagramPollAttachment(separatedSettingValues(req.Settings, "poll_options"))
	return err
}

// addInstagramPoll adds the poll to the container that is published. Carousel
// items must not carry it.
func addInstagramPoll(values map[string]string, req *PublishRequest) error {
	if !instagramHasPoll(req) {
		return nil
	}
	attachment, err := providerlimits.InstagramPollAttachment(separatedSettingValues(req.Settings, "poll_options"))
	if err != nil {
		return err
	}
	values["poll_attachment"] = attachment
	if settingBool(req.Settings, "poll_keep_open") {
		values["is_poll_duration_extended"] = "true"
	}
	return nil
}

// noteInstagramPollFailure reads Meta's add-on status from a successful
// publish response. Meta omits the field when the poll was created.
func noteInstagramPollFailure(req *PublishRequest, respBody []byte) {
	if !instagramHasPoll(req) {
		return
	}
	var response struct {
		Status string `json:"caption_add_on_attachment_status"`
	}
	if json.Unmarshal(respBody, &response) == nil && response.Status == "POLL_CREATION_FAILURE" {
		req.acceptedProviderState = InstagramPublishedWithoutPoll
	}
}
