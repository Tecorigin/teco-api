package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChannelMiniMaxVideoV2Submission(t *testing.T) {
	service.InitHttpClient()
	const content = `[{"type":"text","text":"\u4e00\u4e2a\u7537\u5b69\u5728\u6d77\u8fb9\u6253\u7bee\u7403\uff0c\u5915\u9633\u897f\u4e0b\uff0c\u955c\u5934\u7f13\u6162\u63a8\u8fdb"}]`
	for _, test := range []struct {
		name     string
		mapping  string
		override map[string]any
		want     string
	}{
		{name: "default", want: `{"model":"MiniMax-H3","duration":4,"resolution":"480P","ratio":"16:9","content":` + content + `}`},
		{name: "mapped", mapping: `{"video-alias":"MiniMax-H3-Lite"}`, want: `{"model":"MiniMax-H3-Lite","duration":4,"resolution":"480P","ratio":"16:9","content":` + content + `}`},
		{name: "mapped then overridden", mapping: `{"video-alias":"MiniMax-H3-Lite"}`, override: map[string]any{"model": "MiniMax-H3", "duration": 6, "resolution": "768P"}, want: `{"model":"MiniMax-H3","duration":6,"resolution":"768P","ratio":"16:9","content":` + content + `}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				assert.Equal(t, http.MethodPost, request.Method)
				assert.Equal(t, "/configured/v2/video_generation", request.URL.Path)
				assert.Equal(t, "Bearer test-key", request.Header.Get("Authorization"))
				body, err := io.ReadAll(request.Body)
				assert.NoError(t, err)
				assert.JSONEq(t, test.want, string(body))
				_, _ = io.WriteString(writer, `{"task_id":"upstream-task"}`)
			}))
			t.Cleanup(upstream.Close)
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Set("model_mapping", test.mapping)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v2/video_generation", nil)
			info := &relaycommon.RelayInfo{
				OriginModelName: "video-alias",
				ChannelMeta: &relaycommon.ChannelMeta{
					ChannelType: constant.ChannelTypeOpenAI, ChannelBaseUrl: upstream.URL + "/configured/", ApiKey: "test-key",
					ParamOverride: test.override,
				},
				TaskRelayInfo: &relaycommon.TaskRelayInfo{},
			}
			result := testMiniMaxVideoV2(ctx, info)
			require.NoError(t, result.localErr)
			require.Nil(t, result.newAPIError)
		})
	}
}

func TestChannelMiniMaxVideoV2ReportsReferenceOnlyUpstream(t *testing.T) {
	service.InitHttpClient()
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(writer, `{"type":"error","error":{"type":"bad_request_error","message":"invalid params, these inputs need the t2va weights; this server serves ref2va (2013)","http_code":"400"},"request_id":"upstream-request-id"}`)
	}))
	t.Cleanup(upstream.Close)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v2/video_generation", nil)
	ctx.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{
		OriginModelName: "video-alias",
		ChannelMeta:     &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenAI, ChannelBaseUrl: upstream.URL, ApiKey: "test-key", UpstreamModelName: "MiniMax-H3"},
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{},
	}
	result := testMiniMaxVideoV2(ctx, info)
	require.ErrorContains(t, result.localErr, `request for model "MiniMax-H3" requires text-to-video (t2va)`)
	assert.ErrorContains(t, result.localErr, "upstream-request-id")
	require.NotNil(t, result.newAPIError)
	assert.Equal(t, http.StatusBadRequest, result.newAPIError.StatusCode)
}

func TestSettleTestQuotaUsesTieredBilling(t *testing.T) {
	info := &relaycommon.RelayInfo{
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:   "tiered_expr",
			ExprString:    `param("stream") == true ? tier("stream", p * 3) : tier("base", p * 2)`,
			ExprHash:      billingexpr.ExprHashString(`param("stream") == true ? tier("stream", p * 3) : tier("base", p * 2)`),
			GroupRatio:    1,
			EstimatedTier: "stream",
			QuotaPerUnit:  common.QuotaPerUnit,
			ExprVersion:   1,
		},
		BillingRequestInput: &billingexpr.RequestInput{
			Body: []byte(`{"stream":true}`),
		},
	}

	quota, result := settleTestQuota(info, types.PriceData{
		ModelRatio:      1,
		CompletionRatio: 2,
	}, &dto.Usage{
		PromptTokens: 1000,
	})

	require.Equal(t, 1500, quota)
	require.NotNil(t, result)
	require.Equal(t, "stream", result.MatchedTier)
}

func TestSettleTestQuotaUsesSpeechSynthesisCharacters(t *testing.T) {
	info := &relaycommon.RelayInfo{
		TTSInputCharacters: 10_000,
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:   "tiered_expr",
			ExprString:    `tier("tts", tts_c * 10)`,
			ExprHash:      billingexpr.ExprHashString(`tier("tts", tts_c * 10)`),
			GroupRatio:    1,
			EstimatedTier: "tts",
			QuotaPerUnit:  common.QuotaPerUnit,
			ExprVersion:   1,
		},
	}

	quota, result := settleTestQuota(info, types.PriceData{}, &dto.Usage{})

	require.Equal(t, int(common.QuotaPerUnit*10), quota)
	require.NotNil(t, result)
	require.Equal(t, "tts", result.MatchedTier)
}

func TestBuildTestLogOtherInjectsTieredInfo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())

	info := &relaycommon.RelayInfo{
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode: "tiered_expr",
			ExprString:  `tier("base", p * 2)`,
		},
		ChannelMeta: &relaycommon.ChannelMeta{},
	}
	priceData := types.PriceData{
		GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1},
	}
	usage := &dto.Usage{
		PromptTokensDetails: dto.InputTokenDetails{
			CachedTokens: 12,
		},
	}

	other := buildTestLogOther(ctx, info, priceData, usage, &billingexpr.TieredResult{
		MatchedTier: "base",
	})

	require.Equal(t, "tiered_expr", other["billing_mode"])
	require.Equal(t, "base", other["matched_tier"])
	require.NotEmpty(t, other["expr_b64"])
}

func TestResolveChannelTestUserIDUsesRequestUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("id", 2)

	userID, err := resolveChannelTestUserID(ctx)

	require.NoError(t, err)
	require.Equal(t, 2, userID)
}

func TestSelectChannelsForAutomaticTestPassiveRecoveryOnlyUsesAutoDisabled(t *testing.T) {
	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled},
		{Id: 2, Status: common.ChannelStatusAutoDisabled},
		{Id: 3, Status: common.ChannelStatusManuallyDisabled},
	}

	selected := selectChannelsForAutomaticTest(channels, operation_setting.ChannelTestModePassiveRecovery)

	require.Len(t, selected, 1)
	require.Equal(t, 2, selected[0].Id)
}

func TestSelectChannelsForAutomaticTestScheduledSkipsManualDisabled(t *testing.T) {
	channels := []*model.Channel{
		{Id: 1, Status: common.ChannelStatusEnabled},
		{Id: 2, Status: common.ChannelStatusAutoDisabled},
		{Id: 3, Status: common.ChannelStatusManuallyDisabled},
	}

	selected := selectChannelsForAutomaticTest(channels, operation_setting.ChannelTestModeScheduledAll)

	require.Len(t, selected, 2)
	require.Equal(t, 1, selected[0].Id)
	require.Equal(t, 2, selected[1].Id)
}

func TestTestAllChannelsRejectsExistingActiveTask(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.SystemTask{}, &model.SystemTaskLock{}))

	existing, err := model.CreateSystemTask(model.SystemTaskTypeChannelTest, nil, nil)
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/channel/test", nil)

	TestAllChannels(ctx)

	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), existing.TaskID)
	require.Contains(t, recorder.Body.String(), "已有通道测试任务正在运行或等待中")
}
