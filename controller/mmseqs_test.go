package controller

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMMseqsFASTANormalization(t *testing.T) {
	records, counts, ends, err := normalizeMMseqsFASTA([]string{">first description: 1.\r\na c\r\ndE\r\n>second\r\nxbz\r\nj u o\r\n"})
	assert.Equal(t, []int{2}, ends)
	require.NoError(t, err)
	assert.Equal(t, []string{">first description: 1.\nACDE", ">second\nXBZJUO"}, records)
	assert.Equal(t, []int{4, 6}, counts)
	for _, residue := range []string{"1", "中", "*", "-", ".", ":", "?"} {
		_, _, _, err := normalizeMMseqsFASTA([]string{">example\nAC" + residue})
		require.ErrorContains(t, err, "position 3 (line 2)")
	}
}

func TestMMseqsGatewayLifecycle(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	service.InitHttpClient()
	require.NoError(t, db.AutoMigrate(&model.UserModelUsageCounter{}))
	common.OptionMapRWMutex.Lock()
	oldOptions, oldQuotaPerUnit := common.OptionMap, common.QuotaPerUnit
	common.OptionMap = map[string]string{
		operation_setting.MMseqsFastPriceOption:          "2",
		operation_setting.MMseqsServicePriceOption:       "3",
		operation_setting.MMseqsDeepPriceOption:          "4",
		operation_setting.MMseqsStandardExpressionOption: `tier("progressive", min(total_residue_count, 3) * 0.01 + max(total_residue_count - 3, 0) * 0.02)`,
	}
	common.QuotaPerUnit = 1000
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		common.OptionMap, common.QuotaPerUnit = oldOptions, oldQuotaPerUnit
	})
	require.NoError(t, db.AutoMigrate(&model.Task{}, &model.Token{}, &model.TwoFA{}, &model.Log{}))
	oldConsumeLogs, oldErrorLogs := common.LogConsumeEnabled, constant.ErrorLogEnabled
	common.LogConsumeEnabled, constant.ErrorLogEnabled = true, true
	t.Cleanup(func() { common.LogConsumeEnabled, constant.ErrorLogEnabled = oldConsumeLogs, oldErrorLogs })
	password, err := common.Password2Hash("test-password")
	require.NoError(t, err)
	user := model.User{Username: "mmseqs-user", Password: password, Group: "default", Status: common.UserStatusEnabled, Role: common.RoleCommonUser}
	user.Quota = 10000
	user.SetSetting(dto.UserSetting{BillingPreference: "wallet_only"})
	require.NoError(t, db.Create(&user).Error)
	key := model.Token{UserId: user.Id, Key: "mmseqstestkey", Status: common.TokenStatusEnabled, ExpiredTime: -1, UnlimitedQuota: true}
	require.NoError(t, db.Create(&key).Error)
	oldRetries, oldPassword, oldLimit := common.RetryTimes4xx, common.PasswordLoginEnabled, constant.TaskQueryLimit
	common.RetryTimes4xx, common.PasswordLoginEnabled, constant.TaskQueryLimit = 1, true, 10
	t.Cleanup(func() {
		common.RetryTimes4xx, common.PasswordLoginEnabled, constant.TaskQueryLimit = oldRetries, oldPassword, oldLimit
	})

	forwardedTiers := make(chan string, 16)
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		assert.Equal(t, "/ticket/msa", request.URL.Path)
		forwardedTiers <- request.Header.Get(service.MMseqsTierHeader)
		_, _ = io.WriteString(w, `{"status":"RATELIMIT"}`)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/healthz":
			assert.Equal(t, http.MethodGet, request.Method)
			_, _ = io.WriteString(w, `{"status":"ok"}`)
		case "/ticket/msa":
			if query := request.PostFormValue("q"); query == ">batch-a\nACDE" || query == ">batch-b\nAC" || query == ">batch-c\nA" || query == ">failed-id\nAC" {
				assert.Len(t, request.PostForm["q"], 1)
				id := strings.TrimPrefix(strings.SplitN(query, "\n", 2)[0], ">")
				_, _ = io.WriteString(w, `{"id":"`+id+`","status":"PENDING"}`)
				return
			}
			forwardedTiers <- request.Header.Get(service.MMseqsTierHeader)
			assert.Equal(t, http.MethodPost, request.Method)
			assert.Empty(t, request.Header.Get("Authorization"))
			assert.Empty(t, request.URL.RawQuery)
			assert.Equal(t, "mmseqs-integration", request.UserAgent())
			assert.Equal(t, ">example\nACDE", request.PostFormValue("q"))
			if request.Header.Get(service.MMseqsTierHeader) == "deep" {
				_, _ = io.WriteString(w, `{"id":"upstream-id","status":"COMPLETE"}`)
				return
			}
			_, _ = io.WriteString(w, `{"id":"upstream-id","status":"PENDING"}`)
		case "/ticket/upstream-id":
			_, _ = io.WriteString(w, `{"id":"upstream-id","status":"COMPLETE","download_url":"https://example.test/result.tar.gz","expires_in":7200}`)
		case "/ticket/pair":
			assert.Equal(t, "pairgreedy", request.PostFormValue("mode"))
			assert.Contains(t, request.PostFormValue("q"), "\n>chain2\n")
			assert.Len(t, request.PostForm["q"], 1)
			_, _ = io.WriteString(w, `{"id":"upstream-id","status":"PENDING"}`)
		case "/ticket/failed-id":
			_, _ = io.WriteString(w, `{"status":"ERROR","message":"mock upstream failure"}`)
		case "/ticket/batch-a", "/ticket/batch-b", "/ticket/batch-c":
			id := strings.TrimPrefix(request.URL.Path, "/ticket/")
			_, _ = io.WriteString(w, `{"id":"`+id+`","status":"COMPLETE","download_url":"https://example.test/`+id+`.tar.gz"}`)
		default:
			t.Errorf("unexpected upstream path %q", request.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer second.Close()
	for idx, address := range []string{first.URL, second.URL} {
		upstream := model.Channel{Type: constant.ChannelTypeMMseqs, Name: address, BaseURL: common.GetPointer(address), Group: "default", Priority: common.GetPointer(int64(2 - idx))}
		require.NoError(t, validateChannel(&upstream, true))
		require.NoError(t, db.Create(&upstream).Error)
	}
	var upstream model.Channel
	require.NoError(t, db.Where("base_url = ?", second.URL).First(&upstream).Error)
	require.NoError(t, testChannel(context.Background(), &upstream, 0, "", "", false).localErr)

	engine := gin.New()
	engine.Use(MMseqsGateway)
	engine.NoRoute(func(c *gin.Context) { c.String(http.StatusNotFound, "fallback") })
	tests := []struct{ path, contentType, body, header, tier string }{
		{"/region/t/sk-mmseqstestkey/deep/ticket/msa?not-forwarded=yes", gin.MIMEJSON, `{"q":">example\nACDE","mode":"env","email":"test@example.invalid"}`, "", "deep"},
		{"/ticket/msa", gin.MIMEPOSTForm, "q=%3Eexample%0AACDE", "", "standard"},
		{"/deep/ticket/msa", gin.MIMEPOSTForm, "q=%3Eexample%0AACDE", "fast", "fast"},
		{"/ticket/msa", gin.MIMEPOSTForm, "q=%3Eexample%0AACDE", "unknown", ""},
	}
	for _, tt := range tests {
		request := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
		if tt.contentType == gin.MIMEPOSTForm {
			request.Header.Set("X-Teco-Key", "sk-"+key.Key)
		}
		request.Header.Set("Content-Type", tt.contentType)
		request.Header.Set("User-Agent", "mmseqs-integration")
		request.Header.Set(service.MMseqsTierHeader, tt.header)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		if tt.tier == "" {
			assert.Equal(t, http.StatusBadRequest, response.Code)
			assert.Contains(t, response.Body.String(), "invalid_msa_tier")
			assert.Empty(t, forwardedTiers)
			continue
		}
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		require.Len(t, forwardedTiers, 2)
		assert.Equal(t, tt.tier, <-forwardedTiers)
		assert.Equal(t, tt.tier, <-forwardedTiers)
		var ticket service.MMseqsTicket
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &ticket))
		require.NotEmpty(t, ticket.TaskID)
		assert.Equal(t, "PENDING", ticket.Status)
		assert.Empty(t, ticket.DownloadURL)
		assert.NotContains(t, response.Body.String(), "upstream-id")
		stored, exists, err := model.GetByTaskId(user.Id, ticket.TaskID)
		require.NoError(t, err)
		require.True(t, exists)
		assert.Equal(t, upstream.Id, stored.ChannelId)
		assert.Equal(t, "mmseqs-integration", stored.Properties.UserAgent)
		assert.Equal(t, tt.tier, stored.Properties.MSATier)
		assert.Equal(t, model.TaskStatus(model.TaskStatusQueued), stored.Status)
		busyContext, _ := gin.CreateTestContext(httptest.NewRecorder())
		busyContext.Request = httptest.NewRequest(http.MethodPost, constant.MMseqsSubmitPath, nil)
		if tt.contentType == gin.MIMEJSON {
			var highPriority model.Channel
			require.NoError(t, db.Where("base_url = ?", first.URL).First(&highPriority).Error)
			require.NoError(t, db.Model(stored).Update("channel_id", highPriority.Id).Error)
			selected, _, err := service.SelectMMseqsChannel(busyContext, "default", nil, 0)
			require.NoError(t, err)
			require.NotNil(t, selected)
			assert.Equal(t, upstream.Id, selected.Id)
			require.NoError(t, db.Model(stored).Update("channel_id", upstream.Id).Error)
		}
		query := httptest.NewRequest(http.MethodGet, "/ticket/"+ticket.TaskID, nil)
		query.Header.Set("X-API-Key", key.Key)
		liveResponse := httptest.NewRecorder()
		engine.ServeHTTP(liveResponse, query)
		require.Equal(t, http.StatusOK, liveResponse.Code)
		assert.Contains(t, liveResponse.Body.String(), `"status":"COMPLETE"`)
		assert.Contains(t, liveResponse.Body.String(), `"download_url":"https://example.test/result.tar.gz"`)
		assert.NotContains(t, liveResponse.Body.String(), "upstream-id")
		service.RunTaskPollingOnce(context.Background(), nil)
		stored, _, err = model.GetByTaskId(user.Id, ticket.TaskID)
		require.NoError(t, err)
		assert.Equal(t, model.TaskStatus(model.TaskStatusSuccess), stored.Status)
		requestDetails := stored.Properties.MMseqsRequest
		require.NotNil(t, requestDetails)
		assert.Equal(t, ">example\nACDE", requestDetails.Query)
		if tt.contentType == gin.MIMEJSON {
			require.NotNil(t, requestDetails.Mode)
			require.NotNil(t, requestDetails.Email)
			assert.Equal(t, "env", *requestDetails.Mode)
			assert.Equal(t, "test@example.invalid", *requestDetails.Email)
		} else {
			assert.Nil(t, requestDetails.Mode)
			assert.Nil(t, requestDetails.Email)
		}

		for _, auth := range []string{"basic", "bearer", "", "key"} {
			query := httptest.NewRequest(http.MethodGet, "/any/tier/ticket/"+ticket.TaskID, nil)
			switch auth {
			case "basic":
				query.SetBasicAuth(user.Username, "test-password")
			case "bearer":
				query.Header.Set("Authorization", "Bearer sk-"+key.Key)
			case "key":
				query.Header.Set("X-API-Key", key.Key)
			}
			output := httptest.NewRecorder()
			engine.ServeHTTP(output, query)
			if auth == "" {
				assert.Equal(t, http.StatusUnauthorized, output.Code)
				continue
			}
			assert.Equal(t, http.StatusOK, output.Code)
			assert.Contains(t, output.Body.String(), `"status":"COMPLETE"`)
			assert.Contains(t, output.Body.String(), `"download_url":"https://example.test/result.tar.gz"`)
		}
	}

	rejected := httptest.NewRequest(http.MethodPost, "/ticket/msa", strings.NewReader(`{}`))
	rejected.Header.Set("Content-Type", gin.MIMEJSON)
	rejected.Header.Set("X-API-Key", key.Key)
	rejection := httptest.NewRecorder()
	engine.ServeHTTP(rejection, rejected)
	require.Equal(t, http.StatusUnprocessableEntity, rejection.Code)

	failed := model.Task{TaskID: "task_failed", Platform: constant.TaskPlatformMMseqs,
		UserId: user.Id, Group: user.Group, ChannelId: upstream.Id, SubmitTime: common.GetTimestamp(),
		Status: model.TaskStatusQueued, Progress: "20%", Quota: 100,
		PrivateData: model.TaskPrivateData{UpstreamTaskID: "failed-id", TokenId: key.Id, BillingSource: service.BillingSourceWallet}}
	require.NoError(t, model.DecreaseUserQuota(user.Id, failed.Quota, false))
	require.NoError(t, model.DecreaseTokenQuota(key.Id, key.Key, failed.Quota))
	require.NoError(t, failed.Insert())
	service.RunTaskPollingOnce(context.Background(), nil)
	service.RunTaskPollingOnce(context.Background(), nil)

	var usageLogs []model.Log
	require.NoError(t, db.Where("model_name = ?", constant.TaskPlatformMMseqs).Order("id").Find(&usageLogs).Error)
	require.Len(t, usageLogs, 6)
	for index, entry := range usageLogs[:3] {
		assert.Equal(t, model.LogTypeConsume, entry.Type)
		assert.Equal(t, user.Id, entry.UserId)
		assert.Equal(t, upstream.Id, entry.ChannelId)
		assert.Equal(t, user.Group, entry.Group)
		assert.Equal(t, []int{160, 50, 80}[index], entry.Quota)
		assert.Contains(t, entry.Other, `"billing_mode":"per_residue"`)
		assert.Contains(t, entry.Other, `"total_residue_count":4`)
		assert.Contains(t, entry.Other, `"residue_counts":[4]`)
		if index == 2 {
			assert.Contains(t, entry.Other, `"mmseqs_billing_formula":"total_residue_count / 100 * 2"`)
		}
		assert.Contains(t, entry.Other, `"task_id":"task_`)
		assert.Contains(t, entry.Other, "ACDE")
		assert.Contains(t, entry.Other, `"status":"RATELIMIT"`)
		assert.NotContains(t, entry.Other, key.Key)
	}
	var chargedUser model.User
	require.NoError(t, db.First(&chargedUser, user.Id).Error)
	assert.Equal(t, user.Quota-160-50-80, chargedUser.Quota)
	assert.Equal(t, model.LogTypeError, usageLogs[3].Type)
	assert.Equal(t, "invalid_parameter", usageLogs[3].Content)
	assert.Equal(t, model.LogTypeError, usageLogs[4].Type)
	assert.Equal(t, "upstream_task_failed", usageLogs[4].Content)
	assert.Contains(t, usageLogs[4].Other, `"task_id":"task_failed"`)
	assert.Equal(t, model.LogTypeRefund, usageLogs[5].Type)
	assert.Equal(t, failed.Quota, usageLogs[5].Quota)
	var chargedToken model.Token
	require.NoError(t, db.First(&chargedToken, key.Id).Error)
	assert.Equal(t, 160+50+80, chargedToken.UsedQuota)

	var legacyTask model.Task
	require.NoError(t, db.Where("user_id = ? AND platform = ?", user.Id, constant.TaskPlatformMMseqs).Order("id").First(&legacyTask).Error)
	legacyTask.Properties.MMseqsRequest = nil
	legacyTask.Properties.UserAgent = ""
	legacyTask.Properties.MSATier = ""
	items := tasksToDto([]*model.Task{&legacyTask}, false)
	properties, ok := items[0].Properties.(model.Properties)
	require.True(t, ok)
	require.NotNil(t, properties.MMseqsRequest)
	assert.Equal(t, ">example\nACDE", properties.MMseqsRequest.Query)
	require.NotNil(t, properties.MMseqsRequest.Mode)
	require.NotNil(t, properties.MMseqsRequest.Email)
	assert.Equal(t, "env", *properties.MMseqsRequest.Mode)
	assert.Equal(t, "test@example.invalid", *properties.MMseqsRequest.Email)
	assert.Equal(t, "mmseqs-integration", properties.UserAgent)
	assert.Equal(t, "deep", properties.MSATier)

	var beforeRejected model.User
	require.NoError(t, db.First(&beforeRejected, user.Id).Error)
	var taskCount int64
	require.NoError(t, db.Model(&model.Task{}).Count(&taskCount).Error)
	for _, invalid := range []struct{ body, message string }{
		{`{"q":[">valid\nACDE",">bad\nAC\nD-E"]}`, `q2 sequence "bad": invalid residue '-' at position 4 (line 3)`},
		{`{"q":">example\n"}`, `sequence "example" is empty`},
		{`{"q":">same first\nAC\n>same second\nDE"}`, `duplicate FASTA name "same"`},
	} {
		request := httptest.NewRequest(http.MethodPost, constant.MMseqsSubmitPath, strings.NewReader(invalid.body))
		request.Header.Set("Content-Type", gin.MIMEJSON)
		request.Header.Set("X-API-Key", key.Key)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		assert.Equal(t, http.StatusBadRequest, response.Code)
		var rejectedTicket service.MMseqsTicket
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &rejectedTicket))
		assert.Equal(t, "invalid_parameter", rejectedTicket.Error)
		assert.Contains(t, rejectedTicket.Message, invalid.message)
	}
	assert.Empty(t, forwardedTiers)
	var afterRejected model.User
	require.NoError(t, db.First(&afterRejected, user.Id).Error)
	assert.Equal(t, beforeRejected.Quota, afterRejected.Quota)
	var afterTaskCount int64
	require.NoError(t, db.Model(&model.Task{}).Count(&afterTaskCount).Error)
	assert.Equal(t, taskCount, afterTaskCount)

	legacyTask.UserId++
	items = tasksToDto([]*model.Task{&legacyTask}, false)
	assert.Nil(t, items[0].Properties.(model.Properties).MMseqsRequest)

	staleTask := model.Task{
		TaskID: "task_legacy_pending", Platform: constant.TaskPlatformMMseqs,
		UserId: user.Id, ChannelId: upstream.Id, Status: model.TaskStatusQueued,
		Progress: "100%", SubmitTime: common.GetTimestamp(),
		PrivateData: model.TaskPrivateData{UpstreamTaskID: "upstream-id"},
	}
	require.NoError(t, staleTask.Insert())
	require.True(t, model.HasUnfinishedSyncTasks())
	service.RunTaskPollingOnce(context.Background(), nil)
	updatedTask, exists, err := model.GetByTaskId(user.Id, staleTask.TaskID)
	require.NoError(t, err)
	require.True(t, exists)
	assert.EqualValues(t, model.TaskStatusSuccess, updatedTask.Status)
	assert.Equal(t, "https://example.test/result.tar.gz", updatedTask.GetResultURL())

	assert.Equal(t, service.MMseqsQueryHash(">example\nACDE", "env"),
		service.MMseqsQueryHash("ignored\n>example\na c\n>example\nd e", "env"))
	assert.NotEqual(t, service.MMseqsQueryHash(">example\nACDE", "all"),
		service.MMseqsQueryHash(">example\nACDE", "env"))
	require.NoError(t, db.Model(&model.Channel{}).Where("type = ?", constant.ChannelTypeMMseqs).
		Update("priority", 0).Error)
	affinityContext, _ := gin.CreateTestContext(httptest.NewRecorder())
	affinityContext.Request = httptest.NewRequest(http.MethodPost, constant.MMseqsSubmitPath, nil)
	preferred, _, err := service.SelectMMseqsChannel(affinityContext, user.Group, nil, 0,
		service.MMseqsQueryHash(">example\nACDE", "env"))
	require.NoError(t, err)
	require.NotNil(t, preferred)
	busyTask := model.Task{TaskID: "affinity_busy", Platform: constant.TaskPlatformMMseqs,
		UserId: user.Id, ChannelId: preferred.Id, Status: model.TaskStatusQueued, Progress: "20%"}
	require.NoError(t, busyTask.Insert())
	selected, _, err := service.SelectMMseqsChannel(affinityContext, user.Group, nil, 0,
		service.MMseqsQueryHash("ignored\n>example\na c\n>example\nd e", "env"))
	require.NoError(t, err)
	require.NotNil(t, selected)
	assert.Equal(t, preferred.Id, selected.Id)
	require.NoError(t, db.Delete(&busyTask).Error)
	require.NoError(t, db.Model(&model.Channel{}).Where("base_url = ?", first.URL).Update("status", common.ChannelStatusManuallyDisabled).Error)
	third := httptest.NewServer(second.Config.Handler)
	defer third.Close()
	thirdChannel := model.Channel{Type: constant.ChannelTypeMMseqs, Name: "batch-capacity", BaseURL: common.GetPointer(third.URL), Group: user.Group}
	require.NoError(t, db.Create(&thirdChannel).Error)
	for _, payload := range []struct{ contentType, body string }{
		{gin.MIMEJSON, `{"q":[">batch-a\nACDE",">batch-b\nAC",">batch-c\nA"]}`},
		{gin.MIMEPOSTForm, "q=%3Ebatch-a%0AACDE&q=%3Ebatch-b%0AAC&q=%3Ebatch-c%0AA"},
	} {
		request := httptest.NewRequest(http.MethodPost, constant.MMseqsSubmitPath, strings.NewReader(payload.body))
		request.Header.Set("Content-Type", payload.contentType)
		request.Header.Set("X-API-Key", key.Key)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var submitted service.MMseqsTicket
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &submitted))
		require.NotEmpty(t, submitted.TaskID)
		var batchLog model.Log
		require.NoError(t, db.Where("type = ? AND model_name = ?", model.LogTypeConsume, constant.TaskPlatformMMseqs).Order("id DESC").First(&batchLog).Error)
		assert.Equal(t, 110, batchLog.Quota)
		assert.Contains(t, batchLog.Other, `"sequence_count":3`)
		assert.Contains(t, batchLog.Other, `"residue_counts":[4,2,1]`)
		assert.Contains(t, batchLog.Other, `"total_residue_count":7`)
		assert.Contains(t, batchLog.Other, `"mmseqs_billing_formula":"tier(`)
		assert.Equal(t, "PENDING", submitted.Status)
		require.Len(t, submitted.Results, 3)
		assert.NotContains(t, response.Body.String(), "batch-a")
		service.RunTaskPollingOnce(context.Background(), nil)
		queuedTask, exists, err := model.GetByTaskId(user.Id, submitted.TaskID)
		require.NoError(t, err)
		require.True(t, exists)
		require.NotNil(t, queuedTask.PrivateData.MMseqsBatch)
		assert.NotEmpty(t, queuedTask.PrivateData.MMseqsBatch.Items[0].UpstreamID)
		assert.NotEmpty(t, queuedTask.PrivateData.MMseqsBatch.Items[1].UpstreamID)
		assert.NotEqual(t, queuedTask.PrivateData.MMseqsBatch.Items[0].ChannelID, queuedTask.PrivateData.MMseqsBatch.Items[1].ChannelID)
		assert.Empty(t, queuedTask.PrivateData.MMseqsBatch.Items[2].UpstreamID)
		expectedChannels := []int{
			queuedTask.PrivateData.MMseqsBatch.Items[0].ChannelID,
			queuedTask.PrivateData.MMseqsBatch.Items[1].ChannelID,
			0,
		}
		assert.Equal(t, expectedChannels, tasksToDto([]*model.Task{queuedTask}, true)[0].MMseqsChannelIDs)
		assert.Empty(t, tasksToDto([]*model.Task{queuedTask}, false)[0].MMseqsChannelIDs)
		otherOwnerLog := batchLog
		otherOwnerLog.UserId++
		attachMMseqsLogChannels([]*model.Log{&batchLog, &otherOwnerLog})
		assert.Equal(t, expectedChannels, batchLog.MMseqsChannelIDs)
		assert.Empty(t, otherOwnerLog.MMseqsChannelIDs)
		service.RunTaskPollingOnce(context.Background(), nil)
		partialRequest := httptest.NewRequest(http.MethodGet, "/ticket/"+submitted.TaskID, nil)
		partialRequest.Header.Set("X-API-Key", key.Key)
		partialResponse := httptest.NewRecorder()
		engine.ServeHTTP(partialResponse, partialRequest)
		require.Equal(t, http.StatusOK, partialResponse.Code)
		var partial service.MMseqsTicket
		require.NoError(t, common.Unmarshal(partialResponse.Body.Bytes(), &partial))
		require.Len(t, partial.Results, 3)
		assert.Equal(t, "RUNNING", partial.Status)
		assert.Equal(t, "COMPLETE", partial.Results[0].Status)
		assert.Equal(t, "https://example.test/batch-a.tar.gz", partial.Results[0].DownloadURL)
		assert.Equal(t, "COMPLETE", partial.Results[1].Status)
		assert.Equal(t, "PENDING", partial.Results[2].Status)
		assert.Equal(t, []string{"https://example.test/batch-a.tar.gz", "https://example.test/batch-b.tar.gz"}, partial.DownloadURLs)
		service.RunTaskPollingOnce(context.Background(), nil)
		query := httptest.NewRequest(http.MethodGet, "/ticket/"+submitted.TaskID, nil)
		query.Header.Set("X-API-Key", key.Key)
		result := httptest.NewRecorder()
		engine.ServeHTTP(result, query)
		require.Equal(t, http.StatusOK, result.Code)
		var completed service.MMseqsTicket
		require.NoError(t, common.Unmarshal(result.Body.Bytes(), &completed))
		assert.Equal(t, submitted.TaskID, completed.TaskID)
		assert.Equal(t, "COMPLETE", completed.Status)
		assert.Equal(t, []string{"https://example.test/batch-a.tar.gz", "https://example.test/batch-b.tar.gz", "https://example.test/batch-c.tar.gz"}, completed.DownloadURLs)
		require.Len(t, completed.Results, 3)
		assert.Equal(t, 0, completed.Results[0].Index)
		assert.Equal(t, 1, completed.Results[1].Index)
		assert.NotContains(t, result.Body.String(), `"upstream_id"`)
	}
	require.NoError(t, db.Delete(&thirdChannel).Error)
	t.Run("charged batch refunds after upstream query failure", func(t *testing.T) {
		var walletBefore model.User
		var tokenBefore model.Token
		require.NoError(t, db.First(&walletBefore, user.Id).Error)
		require.NoError(t, db.First(&tokenBefore, key.Id).Error)
		request := httptest.NewRequest(http.MethodPost, constant.MMseqsSubmitPath,
			strings.NewReader(`{"q":[">failed-id\nAC",">batch-a\nACDE"]}`))
		request.Header.Set("Content-Type", gin.MIMEJSON)
		request.Header.Set("X-API-Key", key.Key)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var submitted service.MMseqsTicket
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &submitted))
		require.NotEmpty(t, submitted.TaskID)
		charged, exists, err := model.GetByTaskId(user.Id, submitted.TaskID)
		require.NoError(t, err)
		require.True(t, exists)
		require.Positive(t, charged.Quota)
		service.RunTaskPollingOnce(context.Background(), nil)
		service.RunTaskPollingOnce(context.Background(), nil)
		partial, exists, err := model.GetByTaskId(user.Id, submitted.TaskID)
		require.NoError(t, err)
		require.True(t, exists)
		require.NotNil(t, partial.PrivateData.MMseqsBatch)
		assert.Equal(t, "ERROR", partial.PrivateData.MMseqsBatch.Items[0].Status)
		assert.Equal(t, "PENDING", partial.PrivateData.MMseqsBatch.Items[1].Status)
		var wallet model.User
		require.NoError(t, db.First(&wallet, user.Id).Error)
		assert.Equal(t, walletBefore.Quota-charged.Quota, wallet.Quota)
		service.RunTaskPollingOnce(context.Background(), nil)
		service.RunTaskPollingOnce(context.Background(), nil)
		finished, exists, err := model.GetByTaskId(user.Id, submitted.TaskID)
		require.NoError(t, err)
		require.True(t, exists)
		assert.EqualValues(t, model.TaskStatusFailure, finished.Status)
		require.NoError(t, db.First(&wallet, user.Id).Error)
		assert.Equal(t, walletBefore.Quota, wallet.Quota)
		var token model.Token
		require.NoError(t, db.First(&token, key.Id).Error)
		assert.Equal(t, tokenBefore.UsedQuota, token.UsedQuota)
		var refunds []model.Log
		require.NoError(t, db.Where("type = ? AND user_id = ? AND other LIKE ?", model.LogTypeRefund, user.Id, "%"+submitted.TaskID+"%").Find(&refunds).Error)
		require.Len(t, refunds, 1)
		assert.Equal(t, charged.Quota, refunds[0].Quota)
	})
	require.NoError(t, db.Model(&model.Channel{}).Where("base_url = ?", first.URL).Update("status", common.ChannelStatusEnabled).Error)

	var queuedFailureID string
	var queuedFailureBalance int
	for _, busy := range []struct{ name, url string }{
		{name: "upstream queue full", url: second.URL},
		{name: "no enabled channel", url: first.URL},
	} {
		t.Run(busy.name, func(t *testing.T) {
			require.NoError(t, db.Model(&model.Channel{}).Where("base_url = ?", busy.url).
				Update("status", common.ChannelStatusManuallyDisabled).Error)
			body := `{"q":">example\nACDE"}`
			if busy.url == first.URL {
				body = `{"q":">failed-id\nAC"}`
				var wallet model.User
				require.NoError(t, db.First(&wallet, user.Id).Error)
				queuedFailureBalance = wallet.Quota
			}
			request := httptest.NewRequest(http.MethodPost, constant.MMseqsSubmitPath, strings.NewReader(body))
			request.Header.Set("Content-Type", gin.MIMEJSON)
			request.Header.Set("X-API-Key", key.Key)
			request.Header.Set("User-Agent", "mmseqs-integration")
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			var ticket service.MMseqsTicket
			require.NoError(t, common.Unmarshal(response.Body.Bytes(), &ticket))
			assert.Equal(t, "PENDING", ticket.Status)
			require.NotEmpty(t, ticket.TaskID)
			assert.Equal(t, ticket.TaskID, ticket.ID)
			if busy.url == first.URL {
				queuedFailureID = ticket.TaskID
			}
		})
	}
	require.NotEmpty(t, queuedFailureID)
	require.NoError(t, db.Model(&model.Channel{}).Where("base_url = ?", second.URL).Update("status", common.ChannelStatusEnabled).Error)
	for range 4 {
		service.RunTaskPollingOnce(context.Background(), nil)
	}
	queuedFailure, exists, err := model.GetByTaskId(user.Id, queuedFailureID)
	require.NoError(t, err)
	require.True(t, exists)
	assert.EqualValues(t, model.TaskStatusFailure, queuedFailure.Status)
	var wallet model.User
	require.NoError(t, db.First(&wallet, user.Id).Error)
	assert.Equal(t, queuedFailureBalance, wallet.Quota)
	var refunds []model.Log
	require.NoError(t, db.Where("type = ? AND user_id = ? AND other LIKE ?", model.LogTypeRefund, user.Id, "%"+queuedFailureID+"%").Find(&refunds).Error)
	require.Len(t, refunds, 1)
	assert.Equal(t, queuedFailure.Quota, refunds[0].Quota)

	common.OptionMapRWMutex.Lock()
	common.OptionMap[operation_setting.MMseqsDailyFreeOption] = "2"
	common.OptionMapRWMutex.Unlock()
	for _, body := range []string{
		`{"q":">chain1\nAC\n>chain2\nDE"}`,
		`{"mode":"all","q":">chain1\nAC\n>chain2\nDE"}`,
	} {
		request := httptest.NewRequest(http.MethodPost, constant.MMseqsPairPath, strings.NewReader(body))
		request.Header.Set("Content-Type", gin.MIMEJSON)
		request.Header.Set("X-API-Key", key.Key)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		assert.Equal(t, http.StatusBadRequest, response.Code)
		assert.Contains(t, response.Body.String(), `"error_code":"invalid_mode"`)
	}
	for _, example := range []struct {
		path, body string
		quota      int
	}{
		{constant.MMseqsSubmitPath, `{"q":">example\nACDE"}`, 0},
		{constant.MMseqsPairPath, `{"mode":"pairgreedy","q":[">chain1\nAC\n>chain2\nDE",">chain1\nACDE\n>chain2\nAC"]}`, 120},
	} {
		request := httptest.NewRequest(http.MethodPost, example.path, strings.NewReader(example.body))
		request.Header.Set("Content-Type", gin.MIMEJSON)
		request.Header.Set("X-API-Key", key.Key)
		request.Header.Set("User-Agent", "mmseqs-integration")
		if example.path == constant.MMseqsPairPath {
			request.Header.Set(service.MMseqsTierHeader, "fast")
		}
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var ticket service.MMseqsTicket
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &ticket))
		task, exists, err := model.GetByTaskId(user.Id, ticket.TaskID)
		require.NoError(t, err)
		require.True(t, exists)
		if example.path == constant.MMseqsPairPath {
			assert.Equal(t, "PAIR", task.Action)
		}
		assert.Equal(t, example.quota, task.Quota)
		for range 3 {
			service.RunTaskPollingOnce(context.Background(), nil)
		}
		task, _, err = model.GetByTaskId(user.Id, ticket.TaskID)
		require.NoError(t, err)
		assert.EqualValues(t, model.TaskStatusSuccess, task.Status)
	}

	const visualExpression = "total_residue_count <= 5 ? tier(\"tier_1\", total_residue_count / 100 * 1) :\ntier(\"fallback\", total_residue_count / 100 * 2)"
	for _, example := range []struct {
		expression string
		body       string
		quota      int
		match      string
	}{
		{"per_query:" + visualExpression, `{"q":[">free-a\nAC\n>free-b\nDE",">paid-a\nACD\n>paid-b\nEF",">paid-c\nACDE"]}`, 90, "tier_1, tier_1"},
		{visualExpression, `{"q":[">paid-a\nACD\n>paid-b\nEF",">paid-c\nACDE"]}`, 180, "fallback"},
	} {
		common.OptionMapRWMutex.Lock()
		common.OptionMap[operation_setting.MMseqsDailyFreeOption] = "3"
		common.OptionMap[operation_setting.MMseqsStandardExpressionOption] = example.expression
		common.OptionMapRWMutex.Unlock()
		request := httptest.NewRequest(http.MethodPost, constant.MMseqsSubmitPath, strings.NewReader(example.body))
		request.Header.Set("Content-Type", gin.MIMEJSON)
		request.Header.Set("X-API-Key", key.Key)
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var ticket service.MMseqsTicket
		require.NoError(t, common.Unmarshal(response.Body.Bytes(), &ticket))
		task, exists, err := model.GetByTaskId(user.Id, ticket.TaskID)
		require.NoError(t, err)
		require.True(t, exists)
		assert.Equal(t, example.quota, task.Quota)
		var log model.Log
		require.NoError(t, db.Where("type = ? AND user_id = ?", model.LogTypeConsume, user.Id).Order("id DESC").First(&log).Error)
		assert.Equal(t, example.quota, log.Quota)
		assert.Contains(t, log.Other, `"mmseqs_billable_residues":9`)
		assert.Contains(t, log.Other, `"mmseqs_matched_tier":"`+example.match+`"`)
	}
}
