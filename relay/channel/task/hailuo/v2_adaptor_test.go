package hailuo

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMiniMaxV2PerSecondBilling(t *testing.T) {
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		saved[key] = value
		return nil
	}))
	previousQuotaPerUnit := common.QuotaPerUnit
	t.Cleanup(func() {
		common.QuotaPerUnit = previousQuotaPerUnit
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
	})
	common.QuotaPerUnit = 500000
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode":    `{"MiniMax-H3":"tiered_expr"}`,
		"billing_setting.billing_expr":    `{"MiniMax-H3":"tier(\"video\", vid_s * 0.02)"}`,
		"group_ratio_setting.group_ratio": `{"default":1}`,
	}))

	for _, test := range []struct {
		duration int
		quota    int
	}{{5, 50000}, {10, 100000}} {
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		payload := fmt.Sprintf(`{"model":"MiniMax-H3","duration":%d,"resolution":"768P","ratio":"16:9","content":[{"type":"text","text":"A calm lake"}]}`, test.duration)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v2/video_generation", strings.NewReader(payload))
		ctx.Request.Header.Set("Content-Type", "application/json")
		info := &relaycommon.RelayInfo{
			ChannelMeta:     &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI},
			TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
			OriginModelName: "MiniMax-H3",
			UserGroup:       "default",
			UsingGroup:      "default",
		}
		adaptor := &V2TaskAdaptor{}
		require.Nil(t, adaptor.ValidateRequestAndSetAction(ctx, info))
		price, err := helper.ModelPriceHelper(ctx, info, 0, &types.TokenCountMeta{})
		require.NoError(t, err)
		assert.Equal(t, test.quota, price.QuotaToPreConsume, "duration: %d", test.duration)
	}
}

func TestMiniMaxV2TranslatesOnlyConfiguredMediaOrigin(t *testing.T) {
	t.Setenv("TRANS_BASE_URL_FROM", "https://files.example.com/")
	t.Setenv("UPLOAD_BASE_URL", ", http://192.0.2.10:5000/, http://192.0.2.11:5000")
	const content = `[
		{"type":"text","text":"https://files.example.com/d/prompt"},
		{"type":"image_url","image_url":{"url":"https://files.example.com/d/a%2Fb?sig=x%2By"},"role":"first_frame"},
		{"type":"video_url","video_url":{"url":"https://files.example.com/d/video"}},
		{"type":"audio_url","audio_url":{"url":"https://files.example.com/d/audio"}},
		{"type":"audio_url","audio_url":{"url":"data:audio/wav;base64,AAAA"}},
		{"type":"image_url","image_url":{"url":"https://files.example.com.other.test/d/image"}}
	]`
	adaptor := &V2TaskAdaptor{request: videoV2Request{Content: []byte(content)}}
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "MiniMax-H3"}}
	for _, enabled := range []bool{true, false} {
		if enabled {
			t.Setenv("TRANS_BASE_URL", "true")
		} else {
			t.Setenv("TRANS_BASE_URL", "false")
		}
		body, err := adaptor.BuildRequestBody(nil, info)
		require.NoError(t, err)
		var request videoV2Request
		require.NoError(t, common.DecodeJson(body, &request))
		if enabled {
			assert.JSONEq(t, `[
				{"type":"text","text":"https://files.example.com/d/prompt"},
				{"type":"image_url","image_url":{"url":"http://192.0.2.10:5000/d/a%2Fb?sig=x%2By"},"role":"first_frame"},
				{"type":"video_url","video_url":{"url":"http://192.0.2.10:5000/d/video"}},
				{"type":"audio_url","audio_url":{"url":"http://192.0.2.10:5000/d/audio"}},
				{"type":"audio_url","audio_url":{"url":"data:audio/wav;base64,AAAA"}},
				{"type":"image_url","image_url":{"url":"https://files.example.com.other.test/d/image"}}
			]`, string(request.Content))
		} else {
			assert.JSONEq(t, content, string(request.Content))
		}
	}
}

func TestMiniMaxV2QueryCompatibility(t *testing.T) {
	service.InitHttpClient()
	for _, test := range []struct {
		name   string
		status int
	}{
		{name: "fallback after not found", status: http.StatusNotFound},
		{name: "preserve authentication error", status: http.StatusUnauthorized},
	} {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
				assert.Equal(t, http.MethodGet, req.Method)
				assert.Equal(t, "Bearer upstream-key", req.Header.Get("Authorization"))
				switch req.URL.Path {
				case "/v2/query/video_generation/upstream-id":
					writer.WriteHeader(test.status)
				case "/v2/video_generation/upstream-id":
					assert.Equal(t, http.StatusNotFound, test.status)
					fmt.Fprint(writer, `{"task":{"id":"upstream-id","status":"succeeded","duration":4.458,"content":{"url":"https://example.com/video.mp4"}}}`)
				default:
					assert.Fail(t, "unexpected query path", req.URL.Path)
					writer.WriteHeader(http.StatusBadRequest)
				}
			}))
			t.Cleanup(upstream.Close)
			adaptor := &V2TaskAdaptor{}
			resp, err := adaptor.FetchTask(upstream.URL, "upstream-key", map[string]any{"task_id": "upstream-id"}, "")
			if test.status == http.StatusUnauthorized {
				require.ErrorContains(t, err, "HTTP 401")
				return
			}
			require.NoError(t, err)
			defer resp.Body.Close()
			data, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			result, err := adaptor.ParseTaskResult(data)
			require.NoError(t, err)
			assert.Equal(t, model.TaskStatusSuccess, result.Status)
			assert.Equal(t, "https://example.com/video.mp4", result.Url)
		})
	}
}

func TestMiniMaxV2SubmissionAndPolling(t *testing.T) {
	const extra = `{"seed":123,"steps":9,"flow_shift":12.0,"context_ir":false,"lora":true}`
	service.InitHttpClient()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer upstream-key", r.Header.Get("Authorization"))
		switch r.Method + " " + r.URL.Path {
		case "POST /v2/video_generation":
			var request videoV2Request
			if assert.NoError(t, common.DecodeJson(r.Body, &request)) {
				assert.Equal(t, "MiniMax-H3", request.Model)
				assert.Equal(t, 5, request.Duration)
				assert.Equal(t, "1080P", request.Resolution)
				assert.JSONEq(t, extra, string(request.Extra))
				assert.JSONEq(t, `[{"type":"text","text":"A calm lake"},{"type":"image_url","image_url":{"url":"https://example.com/frame.png"},"role":"first_frame"}]`, string(request.Content))
				if assert.NotNil(t, request.GenerateAudio) {
					assert.False(t, *request.GenerateAudio)
				}
			}
			fmt.Fprint(w, `{"task_id":"upstream-id"}`)
		case "GET /v2/query/video_generation/upstream-id":
			fmt.Fprint(w, `{"task":{"id":"upstream-id","status":"succeeded","content":{"url":"https://example.com/video.mp4"}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v2/video_generation", strings.NewReader(`{"model":"MiniMax-H3","duration":5,"resolution":"1080P","extra":`+extra+`,"generate_audio":false,"content":[{"type":"text","text":"A calm lake"},{"type":"image_url","image_url":{"url":"https://example.com/frame.png"},"role":"first_frame"}]}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{
		ChannelType: constant.ChannelTypeOpenAI, ChannelBaseUrl: upstream.URL + "/", ApiKey: "upstream-key", UpstreamModelName: "MiniMax-H3",
	}, OriginModelName: "MiniMax-H3", TaskRelayInfo: &relaycommon.TaskRelayInfo{PublicTaskID: "task_public"}}
	adaptor := &V2TaskAdaptor{}
	require.Nil(t, adaptor.ValidateRequestAndSetAction(ctx, info))
	assert.Equal(t, float64(5), info.VideoGenerationSeconds)
	body, err := adaptor.BuildRequestBody(ctx, info)
	require.NoError(t, err)
	resp, err := adaptor.DoRequest(ctx, info, body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	upstreamID, initial, taskErr := adaptor.DoResponse(ctx, resp, info)
	require.Nil(t, taskErr)
	assert.Equal(t, "upstream-id", upstreamID)
	assert.JSONEq(t, `{"task_id":"task_public"}`, recorder.Body.String())
	queued, err := adaptor.ParseTaskResult(initial)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusQueued, queued.Status)

	resp, err = adaptor.FetchTask(upstream.URL, "upstream-key", map[string]any{"task_id": upstreamID}, "")
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	var result map[string]any
	require.NoError(t, common.DecodeJson(resp.Body, &result))
	data, err := common.Marshal(result)
	require.NoError(t, err)
	parsed, err := adaptor.ParseTaskResult(data)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusSuccess, parsed.Status)
	assert.Equal(t, "https://example.com/video.mp4", parsed.Url)
	response, err := MiniMaxV2TaskResponse(&model.Task{TaskID: "task_public", Data: data})
	require.NoError(t, err)
	assert.JSONEq(t, `{"task":{"id":"task_public","status":"succeeded","content":{"url":"https://example.com/video.mp4"}}}`, string(response))
}

func TestMiniMaxV2ValidationAndFlatCancellation(t *testing.T) {
	adaptor := &V2TaskAdaptor{}
	request := videoV2Request{Model: "MiniMax-H3-Max", Resolution: "768P", Duration: 4, Content: []byte(`[{"type":"text","text":"A calm lake"}]`)}
	require.ErrorContains(t, request.validate(), "between 5 and 15")
	request.Duration = 16
	require.ErrorContains(t, request.validate(), "between 5 and 15")
	request.Duration = 5
	for _, resolution := range []string{"480P", "768P", "1080P"} {
		request.Resolution = resolution
		require.NoError(t, request.validate())
	}
	request.Resolution = "2K"
	require.ErrorContains(t, request.validate(), "2K is not supported by MiniMax-H3-Max")
	for _, modelName := range []string{"MiniMax-H3", "MiniMax-H3-MG"} {
		request.Model = modelName
		require.NoError(t, request.validate())
	}
	data := []byte(`{"id":"upstream-id","status":"cancelled"}`)
	parsed, err := adaptor.ParseTaskResult(data)
	require.NoError(t, err)
	assert.Equal(t, model.TaskStatusFailure, parsed.Status)
	response, err := MiniMaxV2TaskResponse(&model.Task{TaskID: "task_public", Status: model.TaskStatusFailure, Data: data})
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":"task_public","status":"cancelled"}`, string(response))
}
