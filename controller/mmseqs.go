package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func MMseqsGateway(c *gin.Context) {
	if c.FullPath() != "" {
		return
	}
	path := c.Request.URL.Path
	index := strings.LastIndex(path, "/ticket/")
	if index < 0 {
		return
	}
	ticketID := path[index+len("/ticket/"):]
	if ticketID == "" || strings.Contains(ticketID, "/") ||
		(c.Request.Method != http.MethodGet && (c.Request.Method != http.MethodPost || !constant.IsMMseqsSubmitPath("/ticket/"+ticketID))) {
		return
	}
	prefix := strings.Split(strings.Trim(path[:index], "/"), "/")
	pathKey := ""
	prefixTier := prefix[len(prefix)-1]
	for position := 0; position+1 < len(prefix); position++ {
		if prefix[position] == "t" {
			pathKey = prefix[position+1]
			if position+1 == len(prefix)-1 {
				prefixTier = ""
			}
			break
		}
	}
	c.Request.URL.Path = "/ticket/" + ticketID
	c.Request.URL.RawPath = ""
	c.Request.URL.RawQuery = ""
	c.Request.RequestURI = c.Request.URL.Path
	c.Set(middleware.RouteTagKey, "relay")
	c.Set(middleware.LogPathOverrideKey, c.Request.URL.Path)
	c.Abort()
	if !authenticateMMseqs(c, pathKey) {
		c.JSON(http.StatusUnauthorized, service.MMseqsTicket{Error: "unauthorized"})
		return
	}
	modelLimits, _ := common.GetContextKeyType[map[string]bool](c, constant.ContextKeyTokenModelLimit)
	if common.GetContextKeyBool(c, constant.ContextKeyTokenModelLimitEnabled) && !modelLimits[string(constant.TaskPlatformMMseqs)] {
		c.JSON(http.StatusForbidden, service.MMseqsTicket{Error: "token_model_forbidden"})
		return
	}
	if c.Request.Method == http.MethodGet {
		getMMseqsTicket(c, ticketID)
		return
	}
	tier := strings.TrimSpace(c.GetHeader(service.MMseqsTierHeader))
	if tier == "" {
		switch prefixTier {
		case "fast", "standard", "deep":
			tier = prefixTier
		default:
			tier = "standard"
		}
	}
	switch tier {
	case "fast", "standard", "deep":
		submitMMseqsTicket(c, tier)
	default:
		c.JSON(http.StatusBadRequest, service.MMseqsTicket{Error: "invalid_msa_tier"})
	}
}

func authenticateMMseqs(c *gin.Context, pathKey string) bool {
	key := firstNonEmptyString(pathKey, c.GetHeader("X-API-Key"), c.GetHeader("X-Teco-Key"))
	if key == "" {
		if username, password, ok := c.Request.BasicAuth(); ok {
			user := model.User{Username: username, Password: password}
			if !common.PasswordLoginEnabled || user.ValidateAndFill() != nil {
				return false
			}
			twoFactor, err := model.GetTwoFAByUserId(user.Id)
			if err != nil || (twoFactor != nil && twoFactor.IsEnabled) {
				return false
			}
			user.ToBaseUser().WriteContext(c)
			c.Set("id", user.Id)
			common.SetContextKey(c, constant.ContextKeyUsingGroup, user.Group)
			return true
		}
		scheme, value, _ := strings.Cut(c.GetHeader("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") {
			return false
		}
		key = value
	}
	token, err := model.ValidateUserToken(strings.TrimPrefix(strings.TrimSpace(key), "sk-"))
	if err != nil {
		return false
	}
	if limits := token.GetIpLimits(); len(limits) > 0 && !common.IsIpInCIDRList(net.ParseIP(c.ClientIP()), limits) {
		return false
	}
	user, err := model.GetUserCache(token.UserId)
	if err != nil || user.Status != common.UserStatusEnabled {
		return false
	}
	group := user.Group
	if token.Group != "" {
		if !service.GroupInUserUsableGroups(group, token.Group) || (token.Group != "auto" && !ratio_setting.ContainsGroupRatio(token.Group)) {
			return false
		}
		group = token.Group
	}
	user.WriteContext(c)
	common.SetContextKey(c, constant.ContextKeyUsingGroup, group)
	return middleware.SetupContextForToken(c, token) == nil
}

func submitMMseqsTicket(c *gin.Context, tier string) {
	endpoint := c.Request.URL.Path
	if !constant.IsMMseqsSubmitPath(endpoint) {
		endpoint = constant.MMseqsSubmitPath
	}
	action := "MSA"
	if endpoint == constant.MMseqsPairPath {
		action = "PAIR"
	}
	const retryLaterMessage = "服务繁忙，请稍后重试"
	started := time.Now()
	logChannelID := 0
	logGroup := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	logErrorCode := ""
	requestDetails := map[string]any{"user_agent": c.Request.UserAgent(), "msa_tier": tier}
	var upstreamAttempts []map[string]any
	defer func() {
		if !constant.ErrorLogEnabled || logErrorCode == "" {
			return
		}
		other := map[string]any{"is_task": true, "request_path": endpoint, "msa_tier": tier,
			"error_code": logErrorCode, "status_code": c.Writer.Status(), "mmseqs_request": requestDetails}
		if len(upstreamAttempts) > 0 {
			other["admin_info"] = map[string]any{"mmseqs_upstream_attempts": upstreamAttempts}
		}
		model.RecordErrorLog(c, c.GetInt("id"), logChannelID, string(constant.TaskPlatformMMseqs),
			c.GetString("token_name"), logErrorCode, c.GetInt("token_id"), int(time.Since(started).Seconds()), false, logGroup,
			other)
	}()
	ctx, cancel := context.WithTimeout(c.Request.Context(), service.MMseqsTimeout)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	defer common.CleanupBodyStorage(c)
	defer service.ReleaseRoutingAttempt(c)
	var input struct {
		Query json.RawMessage `json:"q" form:"q"`
		Mode  *string         `json:"mode" form:"mode"`
		Email *string         `json:"email" form:"email"`
	}
	if c.ContentType() != gin.MIMEJSON && c.ContentType() != gin.MIMEPOSTForm {
		logErrorCode = "unsupported_media_type"
		c.JSON(http.StatusUnsupportedMediaType, service.MMseqsTicket{Error: "unsupported_media_type"})
		return
	}
	var queries []string
	err := common.UnmarshalBodyReusable(c, &input)
	if err == nil && len(input.Query) > 0 {
		var single *string
		if common.Unmarshal(input.Query, &single) == nil && single != nil {
			queries = []string{*single}
		} else {
			var entries []*string
			err = common.Unmarshal(input.Query, &entries)
			if err == nil && len(entries) <= 16 {
				for _, entry := range entries {
					if entry == nil {
						err = errors.New("q must contain only strings")
						break
					}
					queries = append(queries, *entry)
				}
			}
		}
	}
	if err != nil || len(queries) == 0 || len(queries) > 16 {
		logErrorCode = "invalid_parameter"
		status := http.StatusUnprocessableEntity
		if common.IsRequestBodyTooLargeError(err) {
			status = http.StatusRequestEntityTooLarge
		}
		c.JSON(status, service.MMseqsTicket{Error: "invalid_parameter"})
		return
	}
	if len(queries) == 1 {
		requestDetails["q"] = queries[0]
	} else {
		requestDetails["queries"] = queries
	}
	inputs := queries
	queries, residueCounts, queryEnds, err := normalizeMMseqsInputs(inputs, endpoint == constant.MMseqsPairPath)
	if err != nil {
		logErrorCode = "invalid_parameter"
		c.JSON(http.StatusBadRequest, service.MMseqsTicket{Error: logErrorCode, Message: err.Error()})
		return
	}
	form := url.Values{}
	savedRequest := &model.MMseqsTaskRequest{Mode: input.Mode, Email: input.Email}
	if len(queries) == 1 {
		savedRequest.Query = queries[0]
	} else {
		savedRequest.Queries = queries
	}
	mode := "env"
	if input.Mode != nil {
		mode = *input.Mode
		form.Set("mode", *input.Mode)
		requestDetails["mode"] = *input.Mode
	}
	if endpoint == constant.MMseqsPairPath {
		switch mode {
		case "pairgreedy", "paircomplete", "pairgreedy-env", "paircomplete-env":
		default:
			logErrorCode = "invalid_mode"
			c.JSON(http.StatusBadRequest, service.MMseqsTicket{Status: "ERROR", ErrorCode: logErrorCode,
				Message: "Pair mode must be pairgreedy, paircomplete, pairgreedy-env or paircomplete-env."})
			return
		}
	}
	if input.Email != nil {
		form.Set("email", *input.Email)
		requestDetails["email"] = *input.Email
	}
	group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	if err := service.PrepareRequestRouting(c, string(constant.TaskPlatformMMseqs), group); err != nil {
		logErrorCode = "routing_unavailable"
		c.JSON(http.StatusServiceUnavailable, service.MMseqsTicket{Error: "routing_unavailable", Message: retryLaterMessage})
		return
	}
	residues := 0
	for _, count := range residueCounts {
		residues += count
	}
	unitPrice, priceErr := operation_setting.MMseqsPricePer100Characters(tier)
	if priceErr != nil || unitPrice < 0 || math.IsNaN(unitPrice) || math.IsInf(unitPrice, 0) {
		logErrorCode = "invalid_service_price"
		c.JSON(http.StatusInternalServerError, service.MMseqsTicket{Error: logErrorCode})
		return
	}
	accepted := false
	day := started.UTC().Truncate(24 * time.Hour).Unix()
	userID := c.GetInt("id")
	freeQueries, err := model.ReserveMMseqsDailyFree(userID, len(inputs), operation_setting.MMseqsDailyFreeQueries(), day)
	if err != nil {
		logErrorCode = "free_quota_unavailable"
		c.JSON(http.StatusServiceUnavailable, service.MMseqsTicket{Error: logErrorCode})
		return
	}
	defer func() {
		if !accepted && freeQueries > 0 {
			if err := model.ReleaseMMseqsDailyFree(userID, freeQueries, day); err != nil {
				common.SysError("MMseqs free quota release failed: " + err.Error())
			}
		}
	}()
	paidStart := 0
	if freeQueries > 0 {
		paidStart = queryEnds[freeQueries-1]
	}
	paidResidues := 0
	paidQueryResidues := make([]int, 0, len(inputs)-freeQueries)
	start := paidStart
	for _, end := range queryEnds[freeQueries:] {
		queryResidues := 0
		for _, count := range residueCounts[start:end] {
			queryResidues += count
		}
		paidQueryResidues = append(paidQueryResidues, queryResidues)
		paidResidues += queryResidues
		start = end
	}
	cost := float64(paidResidues) / 100 * unitPrice
	expression := operation_setting.MMseqsPriceExpression(tier)
	formula := expression
	if formula == "" {
		formula = "total_residue_count / 100 * " + strconv.FormatFloat(unitPrice, 'g', -1, 64)
	}
	matchedTier := ""
	if expression != "" && len(paidQueryResidues) > 0 {
		paidRecords := float64(len(residueCounts) - paidStart)
		metrics := billingexpr.TokenParams{SequenceCount: paidRecords, ResidueCount: float64(paidResidues) / paidRecords, TotalResidueCount: float64(paidResidues)}
		cost, matchedTier, priceErr = billingexpr.RunMMseqsExpr(expression, metrics, paidQueryResidues)
	}
	if priceErr != nil || cost < 0 || math.IsNaN(cost) || math.IsInf(cost, 0) {
		logErrorCode = "invalid_service_price"
		c.JSON(http.StatusInternalServerError, service.MMseqsTicket{Error: logErrorCode})
		return
	}
	quota, clamp := common.QuotaRoundChecked(cost * common.QuotaPerUnit)
	if clamp != nil || quota < 0 {
		logErrorCode = "service_price_out_of_range"
		c.JSON(http.StatusForbidden, service.MMseqsTicket{Error: logErrorCode})
		return
	}
	var billing *relaycommon.RelayInfo
	defer func() {
		if !accepted && billing != nil && billing.Billing != nil {
			billing.Billing.Refund(c)
		}
	}()
	reserve := func() bool {
		if quota == 0 || billing != nil {
			return true
		}
		billing, _ = relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
		billing.OriginModelName = string(constant.TaskPlatformMMseqs)
		billing.ForcePreConsume = true
		billing.IsPlayground = billing.TokenId == 0
		if billingErr := service.PreConsumeBilling(c, quota, billing); billingErr != nil {
			logErrorCode = string(billingErr.GetErrorCode())
			c.JSON(billingErr.StatusCode, service.MMseqsTicket{Error: logErrorCode})
			return false
		}
		return true
	}
	save := func(ticket service.MMseqsTicket, batch *model.MMseqsBatch) {
		task := &model.Task{TaskID: model.GenerateTaskID(), Platform: constant.TaskPlatformMMseqs, UserId: c.GetInt("id"), Group: logGroup,
			ChannelId: logChannelID, Action: action, Status: model.TaskStatusQueued, Progress: "0%", SubmitTime: common.GetTimestamp(), Quota: quota,
			Properties:  model.Properties{UserAgent: strings.ToValidUTF8(c.Request.UserAgent(), "?"), MSATier: tier, MMseqsRequest: savedRequest},
			PrivateData: model.TaskPrivateData{UpstreamTaskID: ticket.ID, TokenId: c.GetInt("token_id"), NodeName: common.NodeName, MMseqsBatch: batch}}
		switch ticket.Status {
		case "RUNNING":
			task.Status, task.Progress, task.StartTime = model.TaskStatusInProgress, "30%", task.SubmitTime
		case "COMPLETE":
			task.Status, task.Progress, task.FinishTime = model.TaskStatusSuccess, "100%", task.SubmitTime
			task.PrivateData.ResultURL = ticket.DownloadURL
		default:
			if batch == nil {
				task.Progress = "20%"
			}
		}
		ticket.ID, ticket.TaskID = "", ""
		task.SetData(ticket)
		if billing != nil {
			task.PrivateData.BillingSource = billing.BillingSource
			task.PrivateData.SubscriptionId = billing.SubscriptionId
		}
		if err := task.Insert(); err != nil {
			logErrorCode = "task_save_failed"
			c.JSON(http.StatusInternalServerError, service.MMseqsTicket{Error: logErrorCode})
			return
		}
		accepted = true
		if billing != nil {
			if err := service.SettleBilling(c, billing, quota); err != nil {
				common.SysError("MMseqs billing settlement failed: " + err.Error())
			}
		}
		model.RecordConsumeLog(c, task.UserId, model.RecordConsumeLogParams{
			ChannelId: task.ChannelId, ModelName: string(task.Platform), TokenName: c.GetString("token_name"),
			Quota: task.Quota, Content: "MMseqs " + action, UseTimeSeconds: int(time.Since(started).Seconds()),
			TokenId: task.PrivateData.TokenId, Group: task.Group, TaskID: task.TaskID, RequestCount: 1,
			Other: map[string]any{"is_task": true, "task_id": task.TaskID, "request_path": endpoint, "msa_tier": tier,
				"mmseqs_request": requestDetails, "admin_info": map[string]any{"mmseqs_upstream_attempts": upstreamAttempts},
				"billing_mode": "per_residue", "sequence_count": len(queries), "residue_count": float64(residues) / float64(len(queries)),
				"mmseqs_free_queries": freeQueries, "mmseqs_paid_queries": len(inputs) - freeQueries, "mmseqs_billable_residues": paidResidues,
				"residue_counts": residueCounts, "total_residue_count": residues, "mmseqs_price_per_100_residues": unitPrice,
				"mmseqs_billing_formula":  formula,
				"mmseqs_price_expression": expression, "mmseqs_matched_tier": matchedTier},
		})
		model.UpdateUserUsedQuotaAndRequestCount(task.UserId, quota)
		if task.ChannelId > 0 {
			model.UpdateChannelUsedQuota(task.ChannelId, quota)
		}
		ticket.ID, ticket.TaskID = task.TaskID, task.TaskID
		c.JSON(http.StatusOK, ticket)
	}
	enqueue := func() {
		if !reserve() {
			return
		}
		batch := &model.MMseqsBatch{Items: make([]model.MMseqsBatchItem, len(queries)),
			UserGroup: common.GetContextKeyString(c, constant.ContextKeyUserGroup)}
		for index := range batch.Items {
			batch.Items[index].Status = "PENDING"
		}
		result := service.MMseqsTicket{Status: "PENDING"}
		if len(queries) > 1 {
			result.Results = service.MMseqsBatchResult(batch).Results
		}
		save(result, batch)
	}
	if len(queries) > 1 {
		enqueue()
		return
	}
	{
		query := queries[0]
		form.Set("q", query)
		affinity := service.MMseqsQueryHash(query, mode)
		tried := map[int]bool{}
		last := service.MMseqsTicket{Status: "ERROR", ErrorCode: "no_available_channel"}
		lastStatus := http.StatusServiceUnavailable
		for attempt := 0; attempt <= getMaxRetryTimes() && ctx.Err() == nil; attempt++ {
			upstream, selectedGroup, err := service.SelectMMseqsChannel(c, group, tried, attempt, affinity)
			if err != nil || upstream == nil {
				break
			}
			tried[upstream.Id] = true
			if err := service.AcquireManagedRoutingChannel(c, upstream.Id); err != nil {
				continue
			}
			logChannelID, logGroup = upstream.Id, selectedGroup
			if !reserve() {
				return
			}
			ticket, status, err := service.DoMMseqsRequest(ctx, upstream, http.MethodPost, endpoint, c.Request.UserAgent(), tier, strings.NewReader(form.Encode()))
			service.ReleaseRoutingAttempt(c)
			diagnostic := map[string]any{"channel_id": upstream.Id, "http_status": status, "status": ticket.Status, "error_code": ticket.ErrorCode}
			if err != nil {
				diagnostic["reason"] = common.MaskSensitiveInfo(common.LocalLogPreview(err.Error()))
			} else if message := firstNonEmptyString(ticket.Message, ticket.Error); message != "" {
				diagnostic["reason"] = common.MaskSensitiveInfo(common.LocalLogPreview(message))
			} else if status == http.StatusOK {
				switch ticket.Status {
				case "PENDING", "RUNNING", "COMPLETE":
					if !validMMseqsUpstreamID(ticket.ID) {
						diagnostic["reason"] = "missing or invalid upstream task ID"
					} else if ticket.Status == "COMPLETE" && ticket.DownloadURL != "" && !ticket.ValidDownloadURL() {
						diagnostic["reason"] = "invalid download URL"
					}
				case "RATELIMIT", "MAINTENANCE", "ERROR":
				default:
					diagnostic["reason"] = "missing or unrecognized upstream status"
				}
			}
			upstreamAttempts = append(upstreamAttempts, diagnostic)
			if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity || (status == http.StatusOK && ticket.ErrorCode == "invalid_mode") {
				logErrorCode = "invalid_parameter"
				if ticket.ErrorCode == "invalid_mode" {
					logErrorCode = "invalid_mode"
				}
				if err != nil {
					ticket = service.MMseqsTicket{Error: "invalid_parameter"}
				}
				c.JSON(status, ticket)
				return
			}
			if err == nil && status == http.StatusOK && validMMseqsUpstreamID(ticket.ID) &&
				(ticket.Status == "PENDING" || ticket.Status == "RUNNING" || (ticket.Status == "COMPLETE" && (ticket.DownloadURL == "" || ticket.ValidDownloadURL()))) {
				if ticket.Status == "COMPLETE" && ticket.DownloadURL == "" {
					ticket.Status = "PENDING"
				}
				save(ticket, nil)
				return
			}
			last, lastStatus = service.MMseqsTicket{Status: "ERROR", ErrorCode: "upstream_error"}, http.StatusBadGateway
			retryStatus := lastStatus
			if err == nil && status == http.StatusOK {
				switch ticket.Status {
				case "RATELIMIT":
					last, lastStatus, retryStatus = service.MMseqsTicket{Status: "RATELIMIT"}, http.StatusServiceUnavailable, http.StatusTooManyRequests
				case "MAINTENANCE":
					last, lastStatus = service.MMseqsTicket{Status: ticket.Status, ErrorCode: ticket.ErrorCode}, http.StatusServiceUnavailable
				case "ERROR":
					last.ErrorCode = firstNonEmptyString(ticket.ErrorCode, last.ErrorCode)
				}
			} else if status >= 400 && status < 600 {
				retryStatus = status
				if status == http.StatusTooManyRequests {
					last, lastStatus = service.MMseqsTicket{Status: "RATELIMIT"}, http.StatusServiceUnavailable
				} else if status == http.StatusServiceUnavailable {
					last, lastStatus = service.MMseqsTicket{Status: "MAINTENANCE", ErrorCode: ticket.ErrorCode}, http.StatusServiceUnavailable
				}
			}
			if !shouldRetryTaskRelay(c, upstream.Id, &dto.TaskError{StatusCode: retryStatus}, attempt) {
				break
			}
		}
		if ctx.Err() == context.DeadlineExceeded {
			logErrorCode = "request_timeout"
			c.JSON(http.StatusGatewayTimeout, service.MMseqsTicket{Error: "request_timeout", Message: "提交超时，无法确认上游是否已接单，请稍后再试。"})
			return
		}
		if lastStatus == http.StatusServiceUnavailable {
			logChannelID, logGroup = 0, group
			enqueue()
			return
		}
		logErrorCode = last.ErrorCode
		switch last.Status {
		case "RATELIMIT":
			logErrorCode = "upstream_rate_limited"
		case "MAINTENANCE":
			logErrorCode = "upstream_maintenance"
		default:
			if logErrorCode != "no_available_channel" {
				logErrorCode = "upstream_error"
			}
		}
		if lastStatus == http.StatusServiceUnavailable {
			last.Message = retryLaterMessage
		} else {
			last.Message = "服务繁忙，请稍后重试"
		}
		c.JSON(lastStatus, last)
		return
	}
}

func normalizeMMseqsInputs(inputs []string, pair bool) ([]string, []int, []int, error) {
	if !pair {
		return normalizeMMseqsFASTA(inputs)
	}
	queries := make([]string, 0, len(inputs))
	counts := make([]int, 0, len(inputs))
	ends := make([]int, 0, len(inputs))
	for index, input := range inputs {
		chains, chainCounts, _, err := normalizeMMseqsFASTA([]string{input})
		if err != nil {
			return nil, nil, nil, fmt.Errorf("pair q%d: %w", index+1, err)
		}
		total := 0
		for _, count := range chainCounts {
			total += count
		}
		if len(chains) < 2 || total > 20000 {
			return nil, nil, nil, fmt.Errorf("pair q%d requires at least two FASTA records and at most 20000 total residues", index+1)
		}
		queries = append(queries, strings.Join(chains, "\n"))
		counts = append(counts, total)
		ends = append(ends, len(queries))
	}
	return queries, counts, ends, nil
}

func normalizeMMseqsFASTA(inputs []string) (queries []string, counts, ends []int, err error) {
	const aminoAcids = "ACDEFGHIKLMNPQRSTVWYXBZJUO"
	for inputIndex, input := range inputs {
		names := map[string]bool{}
		header := ""
		var sequence strings.Builder
		finish := func() error {
			if sequence.Len() == 0 {
				return fmt.Errorf("q%d: sequence %q is empty", inputIndex+1, header)
			}
			queries = append(queries, ">"+header+"\n"+sequence.String())
			counts = append(counts, sequence.Len())
			sequence.Reset()
			return nil
		}
		for lineIndex, line := range strings.Split(input, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if strings.HasPrefix(line, ">") {
				if header != "" {
					if err := finish(); err != nil {
						return nil, nil, nil, err
					}
				}
				if len(queries) >= 16 {
					return nil, nil, nil, errors.New("An MSA request supports at most 16 FASTA records")
				}
				header = line[1:]
				fields := strings.Fields(header)
				if len(fields) == 0 {
					return nil, nil, nil, fmt.Errorf("q%d line %d: empty FASTA name", inputIndex+1, lineIndex+1)
				}
				name := fields[0]
				if names[name] {
					return nil, nil, nil, fmt.Errorf("q%d line %d: duplicate FASTA name %q", inputIndex+1, lineIndex+1, name)
				}
				names[name] = true
				continue
			}
			for _, char := range line {
				if unicode.IsSpace(char) {
					continue
				}
				if header == "" {
					return nil, nil, nil, fmt.Errorf("q%d line %d: expected a FASTA header starting with >", inputIndex+1, lineIndex+1)
				}
				if char >= 'a' && char <= 'z' {
					char -= 'a' - 'A'
				}
				if !strings.ContainsRune(aminoAcids, char) {
					return nil, nil, nil, fmt.Errorf("q%d sequence %q: invalid residue %q at position %d (line %d)", inputIndex+1, header, char, sequence.Len()+1, lineIndex+1)
				}
				if sequence.Len() >= 4096 {
					return nil, nil, nil, fmt.Errorf("q%d sequence %q exceeds 4096 residues", inputIndex+1, header)
				}
				sequence.WriteRune(char)
			}
		}
		if header == "" {
			return nil, nil, nil, fmt.Errorf("q%d: no FASTA records", inputIndex+1)
		}
		if err := finish(); err != nil {
			return nil, nil, nil, err
		}
		ends = append(ends, len(queries))
	}
	return queries, counts, ends, nil
}

func validMMseqsUpstreamID(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/\\")
}

func getMMseqsTicket(c *gin.Context, id string) {
	task, exists, err := model.GetByTaskId(c.GetInt("id"), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, service.MMseqsTicket{Error: "task_lookup_failed"})
		return
	}
	if !exists || task.Platform != constant.TaskPlatformMMseqs {
		c.JSON(http.StatusOK, service.MMseqsTicket{Status: "UNKNOWN"})
		return
	}
	if task.PrivateData.MMseqsBatch == nil && task.ChannelId > 0 && task.PrivateData.UpstreamTaskID != "" &&
		task.Status != model.TaskStatusSuccess && task.Status != model.TaskStatusFailure {
		_ = service.RefreshMMseqsSingleTask(c.Request.Context(), task)
		task, exists, err = model.GetByTaskId(c.GetInt("id"), id)
		if err != nil {
			c.JSON(http.StatusInternalServerError, service.MMseqsTicket{Error: "task_lookup_failed"})
			return
		}
		if !exists {
			c.JSON(http.StatusOK, service.MMseqsTicket{Status: "UNKNOWN"})
			return
		}
	}
	var ticket service.MMseqsTicket
	_ = task.GetData(&ticket)
	if batch := task.PrivateData.MMseqsBatch; batch != nil {
		ticket = service.MMseqsBatchResult(batch)
		if len(batch.Items) == 1 {
			item := batch.Items[0]
			ticket = service.MMseqsTicket{Status: item.Status, DownloadURL: item.DownloadURL,
				ExpiresIn: item.ExpiresIn, ExpiresAt: item.ExpiresAt, ErrorCode: item.ErrorCode, Message: item.Message}
		}
	}
	ticket.ID, ticket.TaskID = task.TaskID, task.TaskID
	switch task.Status {
	case model.TaskStatusSuccess:
		ticket.Status = "COMPLETE"
		if task.PrivateData.MMseqsBatch == nil {
			ticket.DownloadURL = task.PrivateData.ResultURL
		}
	case model.TaskStatusFailure:
		if ticket.Status != "UNKNOWN" {
			ticket.Status = "ERROR"
		}
		ticket.Message = task.FailReason
	case model.TaskStatusInProgress:
		ticket.Status = "RUNNING"
	default:
		ticket.Status = "PENDING"
	}
	c.JSON(http.StatusOK, ticket)
}
