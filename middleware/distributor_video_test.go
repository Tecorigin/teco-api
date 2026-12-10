package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMiniMaxV2VideoRequestRouting(t *testing.T) {
	engine := gin.New()
	engine.POST("/v2/video_generation", func(ctx *gin.Context) {
		request, selectChannel, err := getModelRequest(ctx)
		if assert.NoError(t, err) {
			assert.Equal(t, "MiniMax-H3", request.Model)
			assert.True(t, selectChannel)
			assert.Equal(t, string(constant.TaskPlatformMiniMaxV2), ctx.GetString("platform"))
			assert.Equal(t, relayconstant.RelayModeVideoSubmit, ctx.GetInt("relay_mode"))
		}
		ctx.Status(http.StatusNoContent)
	})
	engine.GET("/v2/query/video_generation/:task_id", func(ctx *gin.Context) {
		_, selectChannel, err := getModelRequest(ctx)
		assert.NoError(t, err)
		assert.False(t, selectChannel)
		assert.Equal(t, relayconstant.RelayModeVideoFetchByID, ctx.GetInt("relay_mode"))
		ctx.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodPost, "/v2/video_generation", strings.NewReader(`{"model":"MiniMax-H3","content":[{"type":"text","text":"A calm lake"}]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusNoContent, recorder.Code)

	recorder = httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v2/query/video_generation/task_public", nil))
	require.Equal(t, http.StatusNoContent, recorder.Code)
}
