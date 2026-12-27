package providerlimits

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Caption polls, documented by Meta:
// https://developers.facebook.com/documentation/instagram-platform/content-publishing/caption-add-ons
const (
	InstagramPollMinOptions              = 2
	InstagramPollMaxOptions              = 4
	InstagramPollOptionMaxCharacters     = 25
	InstagramPollAttachmentMaxCharacters = 200
)

var (
	ErrInstagramPollTooLong         = errors.New("these Instagram poll answers are too long together. Shorten them")
	ErrInstagramPollCaptionRequired = errors.New("an Instagram poll needs a caption, which is the poll question")
)

// InstagramPollSupported covers the containers that accept poll_attachment.
// Stories and carousel items do not.
func InstagramPollSupported(profile string) bool {
	return profile == "image_post" || profile == "short_video" || profile == "carousel"
}

func ValidateInstagramPollCaption(caption string) error {
	if strings.TrimSpace(caption) == "" {
		return ErrInstagramPollCaptionRequired
	}
	return nil
}

// InstagramPollAttachment encodes answers as Meta's poll_attachment value.
func InstagramPollAttachment(answers []string) (string, error) {
	if len(answers) < InstagramPollMinOptions || len(answers) > InstagramPollMaxOptions {
		return "", fmt.Errorf("an Instagram poll needs %d to %d answers", InstagramPollMinOptions, InstagramPollMaxOptions)
	}
	values := map[string]string{}
	for index, answer := range answers {
		answer = strings.TrimSpace(answer)
		if answer == "" {
			return "", errors.New("each Instagram poll answer needs text")
		}
		if utf8.RuneCountInString(answer) > InstagramPollOptionMaxCharacters {
			return "", fmt.Errorf("instagram poll answers support at most %d characters", InstagramPollOptionMaxCharacters)
		}
		values["option_"+string(rune('a'+index))] = answer
	}
	// The default encoder expands characters such as & and spends the limit.
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(values); err != nil {
		return "", fmt.Errorf("encoding Instagram poll: %w", err)
	}
	attachment := strings.TrimSpace(encoded.String())
	if utf8.RuneCountInString(attachment) > InstagramPollAttachmentMaxCharacters {
		return "", ErrInstagramPollTooLong
	}
	return attachment, nil
}
