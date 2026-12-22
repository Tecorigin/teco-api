package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const MMseqsTimeout = 6 * time.Second
const MMseqsTierHeader = "X-Teco-MSA-Tier"

var mmseqsResponseSecrets = regexp.MustCompile(`(?i)(sk-[a-z0-9]{12,}|(?:bearer|basic)\s+[a-z0-9_+/=.-]+|"(?:authorization|api[_-]?key|x-api-key|x-teco-key|access_token|token|password|secret)"\s*:\s*"(?:[^"\\]|\\.)*")`)
var mmseqsFormEmail = regexp.MustCompile(`(^|&)email=[^&]*`)

func mmseqsLogPreview(value string) string {
	preview := mmseqsResponseSecrets.ReplaceAllString(common.MaskSensitiveInfo(value), "[redacted]")
	if len(preview) > common.LocalLogContentLimit {
		return strings.ToValidUTF8(preview[:common.LocalLogContentLimit], "?") + " [truncated]"
	}
	return preview
}

type mmseqsCandidates struct {
	channels map[int]*model.Channel
	groups   map[int]string
	loads    map[int]mmseqsChannelLoad
	affinity string
}

func MMseqsQueryHash(query, mode string) string {
	var headers []string
	sequences := map[string]*strings.Builder{}
	var current *strings.Builder
	for _, line := range strings.Split(query, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, ">") {
			header := line[1:]
			current = sequences[header]
			if current == nil {
				current = &strings.Builder{}
				sequences[header] = current
				headers = append(headers, header)
			}
		} else if current != nil {
			current.WriteString(strings.Map(func(char rune) rune {
				if unicode.IsSpace(char) {
					return -1
				}
				return unicode.ToUpper(char)
			}, line))
		}
	}
	hash := sha256.New()
	for _, header := range headers {
		fmt.Fprintf(hash, "%s\n%s\n", header, sequences[header].String())
	}
	fmt.Fprintf(hash, "|%s", mode)
	return fmt.Sprintf("%x", hash.Sum(nil))
}

type mmseqsChannelLoad struct {
	ChannelID int
	Latest    int64
	Active    int
}

func (candidates *mmseqsCandidates) prefer(left, right *model.Channel) bool {
	if candidates.affinity != "" {
		if left.GetPriority() != right.GetPriority() {
			return left.GetPriority() > right.GetPriority()
		}
		leftScore := sha256.Sum256([]byte(candidates.affinity + ":" + strconv.Itoa(left.Id)))
		rightScore := sha256.Sum256([]byte(candidates.affinity + ":" + strconv.Itoa(right.Id)))
		return string(leftScore[:]) > string(rightScore[:])
	}
	leftLoad, rightLoad := candidates.loads[left.Id], candidates.loads[right.Id]
	if (leftLoad.Active > 0) != (rightLoad.Active > 0) {
		return leftLoad.Active == 0
	}
	if left.GetPriority() != right.GetPriority() {
		return left.GetPriority() > right.GetPriority()
	}
	if leftLoad.Latest != rightLoad.Latest {
		return leftLoad.Latest < rightLoad.Latest
	}
	return left.Id < right.Id
}

func SelectMMseqsChannel(c *gin.Context, group string, tried map[int]bool, attempt int, affinity ...string) (*model.Channel, string, error) {
	db := model.DB.WithContext(c.Request.Context())
	var channels []*model.Channel
	if err := db.Where("type = ? AND status = ?", constant.ChannelTypeMMseqs, common.ChannelStatusEnabled).Find(&channels).Error; err != nil {
		return nil, "", err
	}
	groups := []string{group}
	if group == "auto" {
		groups = GetUserAutoGroup(common.GetContextKeyString(c, constant.ContextKeyUserGroup))
	}
	candidates := &mmseqsCandidates{channels: map[int]*model.Channel{}, groups: map[int]string{}, loads: map[int]mmseqsChannelLoad{}}
	if len(affinity) > 0 {
		candidates.affinity = affinity[0]
	}
	ids := make([]int, 0, len(channels))
	for _, upstream := range channels {
		if tried[upstream.Id] {
			continue
		}
		for _, allowedGroup := range groups {
			if slices.Contains(upstream.GetGroups(), allowedGroup) {
				ids = append(ids, upstream.Id)
				candidates.channels[upstream.Id], candidates.groups[upstream.Id] = upstream, allowedGroup
				break
			}
		}
	}
	if len(ids) == 0 {
		return nil, "", nil
	}
	var loads []mmseqsChannelLoad
	if err := db.Model(&model.Task{}).
		Select("channel_id, MAX(id) AS latest, SUM(CASE WHEN status NOT IN (?, ?) THEN 1 ELSE 0 END) AS active", model.TaskStatusSuccess, model.TaskStatusFailure).
		Where("platform = ? AND channel_id IN ?", constant.TaskPlatformMMseqs, ids).Group("channel_id").Scan(&loads).Error; err != nil {
		return nil, "", err
	}
	for _, load := range loads {
		candidates.loads[load.ChannelID] = load
	}
	if RequestRoutingActive(c) {
		return selectRoutedChannel(&RetryParam{Ctx: c, TokenGroup: group, ModelName: string(constant.TaskPlatformMMseqs), RequestPath: c.Request.URL.Path, Retry: &attempt, mmseqs: candidates})
	}
	sort.Slice(ids, func(left, right int) bool {
		return candidates.prefer(candidates.channels[ids[left]], candidates.channels[ids[right]])
	})
	return candidates.channels[ids[0]], candidates.groups[ids[0]], nil
}

type MMseqsTicket struct {
	Results      []MMseqsResult `json:"results,omitempty"`
	DownloadURLs []string       `json:"download_urls,omitempty"`
	ID           string         `json:"id,omitempty"`
	TaskID       string         `json:"task_id,omitempty"`
	Status       string         `json:"status,omitempty"`
	DownloadURL  string         `json:"download_url,omitempty"`
	ExpiresIn    int64          `json:"expires_in,omitempty"`
	ExpiresAt    int64          `json:"expires_at,omitempty"`
	Error        string         `json:"error,omitempty"`
	ErrorCode    string         `json:"error_code,omitempty"`
	Message      string         `json:"message,omitempty"`
}

type MMseqsResult struct {
	Index       int    `json:"index"`
	Status      string `json:"status"`
	DownloadURL string `json:"download_url,omitempty"`
	ExpiresIn   int64  `json:"expires_in,omitempty"`
	ExpiresAt   int64  `json:"expires_at,omitempty"`
	ErrorCode   string `json:"error_code,omitempty"`
	Message     string `json:"message,omitempty"`
}

func MMseqsBatchResult(batch *model.MMseqsBatch) MMseqsTicket {
	ticket := MMseqsTicket{Results: make([]MMseqsResult, 0, len(batch.Items))}
	for index, item := range batch.Items {
		ticket.Results = append(ticket.Results, MMseqsResult{Index: index, Status: item.Status,
			DownloadURL: item.DownloadURL, ExpiresIn: item.ExpiresIn, ExpiresAt: item.ExpiresAt,
			ErrorCode: item.ErrorCode, Message: item.Message})
		if item.Status == "COMPLETE" && item.DownloadURL != "" {
			ticket.DownloadURLs = append(ticket.DownloadURLs, item.DownloadURL)
		}
	}
	return ticket
}

type mmseqsPollLogKey struct{}

type mmseqsPollLog struct {
	taskID     string
	upstreamID string
}

func DoMMseqsRequest(ctx context.Context, upstream *model.Channel, method, path, userAgent, tier string, body io.Reader) (ticket MMseqsTicket, status int, requestErr error) {
	ctx, cancel := context.WithTimeout(ctx, MMseqsTimeout)
	defer cancel()
	var data []byte
	var contentType string
	isSubmit := method == http.MethodPost && constant.IsMMseqsSubmitPath(path)
	sendAttempted := false
	defer func() {
		failed := requestErr != nil || status != http.StatusOK
		if !failed {
			switch {
			case path == "/healthz":
				failed = ticket.Status != "OK"
			case ticket.Status == "COMPLETE":
				if method == http.MethodPost {
					failed = ticket.ID == "" || (ticket.DownloadURL != "" && !ticket.ValidDownloadURL())
				} else {
					failed = !ticket.ValidDownloadURL()
				}
			case ticket.Status == "PENDING" || ticket.Status == "RUNNING":
				failed = method == http.MethodPost && ticket.ID == ""
			default:
				failed = true
			}
		}
		poll, isPoll := ctx.Value(mmseqsPollLogKey{}).(mmseqsPollLog)
		if !failed && !isPoll && !isSubmit {
			return
		}
		preview := mmseqsLogPreview(string(data))
		reason := ""
		if requestErr != nil {
			reason = mmseqsResponseSecrets.ReplaceAllString(common.MaskSensitiveInfo(requestErr.Error()), "[redacted]")
		}
		endpoint := path
		if method == http.MethodGet && strings.HasPrefix(path, "/ticket/") {
			endpoint = "/ticket/{id}"
		}
		message := fmt.Sprintf("channel_id=%d method=%s endpoint=%s http_status=%d upstream_status=%q content_type=%q error=%q response_body=%q",
			upstream.Id, method, endpoint, status, ticket.Status, contentType, reason, preview)
		if isPoll {
			message = fmt.Sprintf("MMseqs upstream poll: task_id=%q upstream_task_id=%q %s", poll.taskID, poll.upstreamID, message)
		} else if isSubmit {
			message = fmt.Sprintf("MMseqs upstream submit response: send_attempted=%t %s", sendAttempted, message)
		} else {
			message = "MMseqs upstream failure: " + message
		}
		if failed {
			logger.LogWarn(ctx, message)
		} else {
			logger.LogInfo(ctx, message)
		}
	}()
	if !ValidMMseqsBaseURL(upstream.GetBaseURL()) {
		return ticket, 0, fmt.Errorf("invalid MMseqs base URL")
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(upstream.GetBaseURL(), "/")+path, body)
	if err != nil {
		return ticket, 0, err
	}
	request.Header.Set("Accept", "application/json")
	if tier != "" {
		request.Header.Set(MMseqsTierHeader, tier)
	}
	if userAgent != "" {
		request.Header.Set("User-Agent", userAgent)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	client, err := GetHttpClientWithProxy(upstream.GetSetting().Proxy)
	if err != nil {
		return ticket, 0, err
	}
	bounded := *client
	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if isSubmit {
		preview := ""
		if request.GetBody != nil {
			if copyBody, err := request.GetBody(); err == nil {
				raw, readErr := io.ReadAll(io.LimitReader(copyBody, common.LocalLogContentLimit+1))
				_ = copyBody.Close()
				if readErr == nil {
					preview = mmseqsLogPreview(mmseqsFormEmail.ReplaceAllString(string(raw), "${1}email=[redacted]"))
					if len(raw) > common.LocalLogContentLimit && !strings.HasSuffix(preview, " [truncated]") {
						preview += " [truncated]"
					}
				}
			}
		}
		logger.LogInfo(ctx, fmt.Sprintf("MMseqs upstream submit request: channel_id=%d method=%s upstream_host=%q endpoint=%s tier=%q content_type=%q request_body=%q",
			upstream.Id, method, request.URL.Host, path, tier, request.Header.Get("Content-Type"), preview))
		sendAttempted = true
	}
	response, err := bounded.Do(request)
	if err != nil {
		return ticket, 0, err
	}
	defer response.Body.Close()
	contentType = response.Header.Get("Content-Type")
	data, err = io.ReadAll(io.LimitReader(response.Body, 65537))
	if err == nil && len(data) > 65536 {
		err = fmt.Errorf("MMseqs response too large")
	}
	if err == nil {
		if decodeErr := common.Unmarshal(data, &ticket); decodeErr != nil {
			err = fmt.Errorf("invalid MMseqs JSON response: %w", decodeErr)
		}
	}
	ticket.Status = strings.ToUpper(ticket.Status)
	return ticket, response.StatusCode, err
}

func ValidMMseqsBaseURL(baseURL string) bool {
	parsed, err := url.Parse(baseURL)
	return err == nil && parsed.Hostname() != "" && (parsed.Scheme == "http" || parsed.Scheme == "https") &&
		parsed.User == nil && parsed.RawQuery == "" && !parsed.ForceQuery && parsed.Fragment == ""
}

func (ticket MMseqsTicket) ValidDownloadURL() bool {
	parsed, err := url.Parse(ticket.DownloadURL)
	return err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func queryMMseqsUpstream(ctx context.Context, upstream *model.Channel, taskID, upstreamID string) (MMseqsTicket, int, error) {
	ctx = context.WithValue(ctx, mmseqsPollLogKey{}, mmseqsPollLog{taskID: taskID, upstreamID: upstreamID})
	return DoMMseqsRequest(ctx, upstream, http.MethodGet, "/ticket/"+url.PathEscape(upstreamID), "", "", nil)
}

func pollMMseqsTask(ctx context.Context, task *model.Task) error {
	if task.PrivateData.MMseqsBatch != nil {
		return pollMMseqsBatch(ctx, task)
	}
	return RefreshMMseqsSingleTask(ctx, task)
}

func RefreshMMseqsSingleTask(ctx context.Context, task *model.Task) error {
	upstream, err := model.GetChannelById(task.ChannelId, false)
	if err != nil {
		return err
	}
	if upstream.Type != constant.ChannelTypeMMseqs {
		return fmt.Errorf("MMseqs task channel has changed type")
	}
	ticket, status, err := queryMMseqsUpstream(ctx, upstream, task.TaskID, task.GetUpstreamTaskID())
	if err != nil {
		return err
	}
	if status != http.StatusOK || (ticket.ID != "" && ticket.ID != task.GetUpstreamTaskID()) {
		return fmt.Errorf("invalid MMseqs polling response (HTTP %d)", status)
	}
	previous := task.Snapshot()
	now := time.Now().Unix()
	switch ticket.Status {
	case "PENDING":
		if task.Status != model.TaskStatusInProgress {
			task.Status, task.Progress = model.TaskStatusQueued, "20%"
		}
	case "RUNNING":
		task.Status, task.Progress = model.TaskStatusInProgress, "30%"
		if task.StartTime == 0 {
			task.StartTime = now
		}
	case "COMPLETE":
		if !ticket.ValidDownloadURL() {
			return fmt.Errorf("invalid MMseqs download URL")
		}
		task.Status, task.Progress, task.FinishTime = model.TaskStatusSuccess, "100%", now
		task.PrivateData.ResultURL = ticket.DownloadURL
	case "ERROR", "UNKNOWN":
		task.Status, task.Progress, task.FinishTime = model.TaskStatusFailure, "100%", now
		task.FailReason = ticket.Message
		if task.FailReason == "" {
			task.FailReason = ticket.Status
		}
	default:
		return fmt.Errorf("unrecognized MMseqs task status")
	}
	ticket.ID, ticket.TaskID = "", ""
	task.SetData(ticket)
	if previous.Equal(task.Snapshot()) {
		return nil
	}
	updated, err := task.UpdateWithStatus(previous.Status)
	if err == nil && updated && task.Status == model.TaskStatusFailure && previous.Status != model.TaskStatusFailure {
		errorCode := "upstream_task_failed"
		if ticket.Status == "UNKNOWN" {
			errorCode = "upstream_task_unknown"
		}
		recordMMseqsTaskFailure(task, errorCode)
		RefundTaskQuota(ctx, task, task.FailReason)
	}
	return err
}

func pollMMseqsBatch(ctx context.Context, task *model.Task) error {
	previous := task.Snapshot()
	batch := task.PrivateData.MMseqsBatch
	previousItems := slices.Clone(batch.Items)
	done, failed := 0, 0
	active := false
	for index := range batch.Items {
		item := &batch.Items[index]
		if ctx.Err() == nil && item.UpstreamID != "" && !item.Terminal() {
			upstream, err := model.GetChannelById(item.ChannelID, false)
			if err == nil && upstream.Type == constant.ChannelTypeMMseqs {
				ticket, status, err := queryMMseqsUpstream(ctx, upstream, task.TaskID, item.UpstreamID)
				if err == nil && status == http.StatusOK && (ticket.ID == "" || ticket.ID == item.UpstreamID) {
					switch ticket.Status {
					case "RUNNING", "ERROR", "UNKNOWN":
						item.Status, item.ErrorCode, item.Message = ticket.Status, ticket.ErrorCode, ticket.Message
					case "COMPLETE":
						if ticket.ValidDownloadURL() {
							item.Status, item.DownloadURL = ticket.Status, ticket.DownloadURL
							item.ExpiresIn, item.ExpiresAt = ticket.ExpiresIn, ticket.ExpiresAt
						}
					}
				}
			}
		}
	}
	var dispatchErr error
	if ctx.Err() == nil {
		dispatchErr = dispatchMMseqsBatch(ctx, task)
	}
	waiting := 0
	for _, item := range batch.Items {
		if item.UpstreamID == "" && !item.Terminal() {
			waiting++
		}
		switch item.Status {
		case "ERROR", "UNKNOWN":
			failed++
			done++
		case "COMPLETE":
			done++
		case "RUNNING":
			active = true
		}
	}
	if waiting > 0 {
		logger.LogInfo(ctx, fmt.Sprintf("MMseqs waiting for upstream dispatch: task_id=%q pending_items=%d", task.TaskID, waiting))
	}
	if done == len(batch.Items) {
		task.Status, task.Progress, task.FinishTime = model.TaskStatusSuccess, "100%", time.Now().Unix()
		if failed > 0 {
			task.Status = model.TaskStatusFailure
			task.FailReason = fmt.Sprintf("%d of %d MMseqs queries failed", failed, len(batch.Items))
		}
	} else if active || done > 0 {
		task.Status = model.TaskStatusInProgress
		task.Progress = fmt.Sprintf("%d%%", done*100/len(batch.Items))
		if task.StartTime == 0 {
			task.StartTime = time.Now().Unix()
		}
	}
	result := MMseqsBatchResult(batch)
	if len(result.DownloadURLs) > 0 {
		task.PrivateData.ResultURL = result.DownloadURLs[0]
	}
	task.SetData(result)
	if previous.Equal(task.Snapshot()) && slices.Equal(previousItems, batch.Items) {
		return dispatchErr
	}
	updated, err := task.UpdateWithStatus(previous.Status)
	if err == nil && updated && task.Status == model.TaskStatusFailure {
		recordMMseqsTaskFailure(task, "upstream_task_failed")
		RefundTaskQuota(ctx, task, task.FailReason)
	}
	if err != nil {
		return err
	}
	return dispatchErr
}

func dispatchMMseqsBatch(ctx context.Context, task *model.Task) error {
	batch := task.PrivateData.MMseqsBatch
	queued := slices.ContainsFunc(batch.Items, func(item model.MMseqsBatchItem) bool {
		return item.UpstreamID == "" && !item.Terminal()
	})
	if !queued {
		return nil
	}
	saved := task.Properties.MMseqsRequest
	if saved == nil {
		return fmt.Errorf("missing MMseqs batch input")
	}
	queries := saved.Queries
	if len(queries) == 0 && len(batch.Items) == 1 {
		queries = []string{saved.Query}
	}
	if len(queries) != len(batch.Items) {
		return fmt.Errorf("missing MMseqs batch input")
	}
	busy, err := model.MMseqsBusyChannels(ctx, task.ID)
	if err != nil {
		return err
	}
	for _, item := range batch.Items {
		if item.ChannelID > 0 && !item.Terminal() {
			busy[item.ChannelID] = true
		}
	}
	mode := "env"
	if saved.Mode != nil {
		mode = *saved.Mode
	}
	for index := range batch.Items {
		item := &batch.Items[index]
		if ctx.Err() != nil || item.UpstreamID != "" || item.Terminal() {
			continue
		}
		form := url.Values{"q": {queries[index]}}
		if saved.Mode != nil {
			form.Set("mode", *saved.Mode)
		}
		if saved.Email != nil {
			form.Set("email", *saved.Email)
		}
		if err := dispatchMMseqsItem(ctx, task, item, form, MMseqsQueryHash(queries[index], mode), busy); err != nil {
			return err
		}
	}
	return nil
}

func dispatchMMseqsItem(ctx context.Context, task *model.Task, item *model.MMseqsBatchItem, form url.Values, affinity string, busy map[int]bool) error {
	encoded := form.Encode()
	routing, _ := gin.CreateTestContext(httptest.NewRecorder())
	endpoint := constant.MMseqsSubmitPath
	if task.Action == "PAIR" {
		endpoint = constant.MMseqsPairPath
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(encoded))
	if err != nil {
		return err
	}
	routing.Request = request
	common.SetContextKey(routing, constant.ContextKeyUserGroup, task.PrivateData.MMseqsBatch.UserGroup)
	defer common.CleanupBodyStorage(routing)
	defer ReleaseRoutingAttempt(routing)
	if err := PrepareRequestRouting(routing, string(task.Platform), task.Group); err != nil {
		return err
	}
	upstream, _, err := SelectMMseqsChannel(routing, task.Group, busy, 0, affinity)
	if err != nil || upstream == nil {
		return err
	}
	busy[upstream.Id] = true
	if err := AcquireManagedRoutingChannel(routing, upstream.Id); err != nil {
		return err
	}
	ticket, status, err := DoMMseqsRequest(ctx, upstream, http.MethodPost, endpoint,
		task.Properties.UserAgent, task.Properties.MSATier, strings.NewReader(encoded))
	if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity || ticket.ErrorCode == "invalid_mode" {
		item.Status, item.ErrorCode, item.Message = "ERROR", "invalid_parameter", ticket.Message
		if ticket.ErrorCode != "" {
			item.ErrorCode = ticket.ErrorCode
		}
		return nil
	}
	if err != nil || status != http.StatusOK || ticket.ID == "" || ticket.ID == "." || ticket.ID == ".." || strings.ContainsAny(ticket.ID, "/\\") {
		return nil
	}
	switch ticket.Status {
	case "PENDING", "RUNNING":
		item.Status = ticket.Status
	case "COMPLETE":
		if ticket.ValidDownloadURL() {
			item.Status, item.DownloadURL = "COMPLETE", ticket.DownloadURL
			item.ExpiresIn, item.ExpiresAt = ticket.ExpiresIn, ticket.ExpiresAt
		}
	default:
		return nil
	}
	item.ChannelID, item.UpstreamID = upstream.Id, ticket.ID
	return nil
}

func recordMMseqsTaskFailure(task *model.Task, code string) {
	if !constant.ErrorLogEnabled {
		return
	}
	request := map[string]any{"user_agent": task.Properties.UserAgent, "msa_tier": task.Properties.MSATier}
	if saved := task.Properties.MMseqsRequest; saved != nil {
		request["q"] = saved.Query
		if saved.Mode != nil {
			request["mode"] = *saved.Mode
		}
		if saved.Email != nil {
			request["email"] = *saved.Email
		}
	}
	var ticket MMseqsTicket
	if code != "task_timeout" {
		_ = task.GetData(&ticket)
	}
	diagnostic := map[string]any{"channel_id": task.ChannelId, "status": ticket.Status,
		"error_code": ticket.ErrorCode, "reason": common.MaskSensitiveInfo(common.LocalLogPreview(task.FailReason))}
	model.RecordTaskBillingLog(model.RecordTaskBillingLogParams{
		UserId: task.UserId, LogType: model.LogTypeError, Content: code,
		ChannelId: task.ChannelId, ModelName: string(task.Platform), TokenId: task.PrivateData.TokenId,
		Group: task.Group, NodeName: task.PrivateData.NodeName,
		Other: map[string]any{"is_task": true, "task_id": task.TaskID, "msa_tier": task.Properties.MSATier, "error_code": code,
			"mmseqs_request": request, "admin_info": map[string]any{"mmseqs_upstream_attempts": []any{diagnostic}}},
	})
}
