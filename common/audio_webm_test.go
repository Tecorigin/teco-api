package common

import (
	"bytes"
	"encoding/hex"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetWebMDurationASRSample(t *testing.T) {
	sample, err := os.Open("../test/asr_zh_test_sample.webm")
	require.NoError(t, err)
	t.Cleanup(func() { _ = sample.Close() })
	seconds, err := GetAudioDuration(t.Context(), sample, ".webm")
	require.NoError(t, err)
	assert.InDelta(t, 4.202438, seconds, 1e-6)
}

func TestGetWebMDuration(t *testing.T) {
	const header = "1a45dfa3874282847765626d18538067ff"
	const opusTrack = "1654ae6b90ae8ed781018381028686415f4f505553"
	for _, test := range []struct {
		name string
		body string
		want float64
	}{
		{"scaled duration without reading clusters", "1549a9668d448984447a00002ad7b18207d0" + "1f43b675ff00", 0.002},
		{"streaming Opus across unknown-size clusters", opusTrack + "1f43b675ffe78100a38581000080f8" + "1f43b675ffe78114a38581000080f8", 0.04},
		{"Xiph lacing with distinct packet durations", opusTrack + "1f43b6758ee78100a389810000820101f8f0ff", 0.03},
		{"fixed lacing with distinct packet durations", opusTrack + "1f43b6758ce78100a3878100008401f8f0", 0.03},
		{"EBML lacing with a negative size delta", opusTrack + "1f43b67591e78100a38c810000860282bef8fff0f8ff", 0.05},
		{"truncated Opus frame count bounded by the lace", opusTrack + "1f43b6758ce78100a3878100008401fbf0", 0},
		{"Opus codec delay and discard padding", "1654ae6b96ae94d781018381028686415f4f50555356aa83632ea0" + "1f43b67595e78100a090a18581000000f89b811475a2833567e0", 0.01},
		{"missing duration and blocks", opusTrack, 0},
		{"truncated cluster", opusTrack + "1f43b675a0e78100", 0},
		{"nonfinite duration", "1549a966874489847f800000", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			data, err := hex.DecodeString(header + test.body)
			require.NoError(t, err)
			seconds, err := GetAudioDuration(t.Context(), bytes.NewReader(data), ".webm")
			if test.want == 0 {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.InDelta(t, test.want, seconds, 1e-9)
		})
	}
}
