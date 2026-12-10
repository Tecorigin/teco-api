package doubao

import (
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVideoReferenceImageRoles(t *testing.T) {
	adaptor := TaskAdaptor{}
	const firstURL = "https://example.com/scene.png"
	const secondURL = "https://example.com/character.png"
	request := relaycommon.TaskSubmitReq{
		Model: "doubao-seedance-2-0-260128", Prompt: "Use image 1 for the scene and image 2 for the character",
		Images: []string{firstURL, secondURL},
	}
	body, err := adaptor.convertToRequestPayload(&request)
	require.NoError(t, err)
	assert.Equal(t, []ContentItem{
		{Type: "image_url", Role: "reference_image", ImageURL: &MediaURL{URL: firstURL}},
		{Type: "image_url", Role: "reference_image", ImageURL: &MediaURL{URL: secondURL}},
		{Type: "text", Text: request.Prompt},
	}, body.Content)

	request.Images = []string{firstURL}
	body, err = adaptor.convertToRequestPayload(&request)
	require.NoError(t, err)
	assert.Equal(t, []ContentItem{
		{Type: "image_url", ImageURL: &MediaURL{URL: firstURL}},
		{Type: "text", Text: request.Prompt},
	}, body.Content)
}

func TestVideoMixedReferences(t *testing.T) {
	request := relaycommon.TaskSubmitReq{
		Prompt:  "Use all three references",
		Content: []byte(`[{"type":"image_url","image_url":{"url":"https://example.com/image.png"},"role":"reference_image"},{"type":"video_url","video_url":{"url":"https://example.com/video.mp4"},"role":"reference_video"},{"type":"audio_url","audio_url":{"url":"data:audio/wav;base64,AAAA"},"role":"reference_audio"}]`),
	}
	body, err := (&TaskAdaptor{}).convertToRequestPayload(&request)
	require.NoError(t, err)
	assert.Equal(t, []ContentItem{
		{Type: "image_url", Role: "reference_image", ImageURL: &MediaURL{URL: "https://example.com/image.png"}},
		{Type: "video_url", Role: "reference_video", VideoURL: &MediaURL{URL: "https://example.com/video.mp4"}},
		{Type: "audio_url", Role: "reference_audio", AudioURL: &MediaURL{URL: "data:audio/wav;base64,AAAA"}},
		{Type: "text", Text: request.Prompt},
	}, body.Content)
}
