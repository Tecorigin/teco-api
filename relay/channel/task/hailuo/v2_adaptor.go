package hailuo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type V2TaskAdaptor struct {
	taskcommon.BaseBilling
	request videoV2Request
}

const videoV2CreatePath = "/v2/video_generation"
const videoV2QueryPath = "/v2/query/video_generation/"

func (*V2TaskAdaptor) Init(*relaycommon.RelayInfo) {}

func (adaptor *V2TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	if info.ChannelType != constant.ChannelTypeOpenAI {
		return service.TaskErrorWrapperLocal(fmt.Errorf("MiniMax video v2 requires an OpenAI channel"), "invalid_channel_type", http.StatusBadRequest)
	}
	if c.ContentType() != "application/json" {
		return service.TaskErrorWrapperLocal(fmt.Errorf("MiniMax video v2 requires application/json"), "invalid_content_type", http.StatusBadRequest)
	}
	if err := common.UnmarshalBodyReusable(c, &adaptor.request); err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if info.UpstreamModelName != "" {
		adaptor.request.Model = info.UpstreamModelName
	}
	if err := adaptor.request.validate(); err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	info.Action = constant.TaskActionGenerate
	info.VideoGenerationSeconds = float64(adaptor.request.Duration)
	return nil
}

func (*V2TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	return strings.TrimRight(info.ChannelBaseUrl, "/") + videoV2CreatePath, nil
}

func (*V2TaskAdaptor) BuildRequestHeader(_ *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+info.ApiKey)
	return nil
}

func (adaptor *V2TaskAdaptor) BuildRequestBody(_ *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	request := adaptor.request
	request.Model = info.UpstreamModelName
	translate, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv("TRANS_BASE_URL")))
	if translate {
		from, err := url.Parse(strings.TrimSpace(os.Getenv("TRANS_BASE_URL_FROM")))
		if err == nil && from.Hostname() != "" && (from.Scheme == "http" || from.Scheme == "https") && from.User == nil && (from.Path == "" || from.Path == "/") && !from.ForceQuery && from.RawQuery == "" && from.Fragment == "" {
			endpoints, err := common.ParseUploadBaseURLs(os.Getenv("UPLOAD_BASE_URL"))
			if err != nil || len(endpoints) == 0 {
				return nil, fmt.Errorf("invalid UPLOAD_BASE_URL for MiniMax V2 media URL translation")
			}
			for index, item := range gjson.ParseBytes(request.Content).Array() {
				kind := item.Get("type").String()
				switch kind {
				case "image_url", "video_url", "audio_url":
				default:
					continue
				}
				link, err := url.Parse(item.Get(kind + ".url").String())
				if err != nil || link.User != nil || link.Scheme != from.Scheme || !strings.EqualFold(link.Host, from.Host) {
					continue
				}
				link.Scheme, link.Host = endpoints[0].Scheme, endpoints[0].Host
				request.Content, err = sjson.SetBytes(request.Content, strconv.Itoa(index)+"."+kind+".url", link.String())
				if err != nil {
					return nil, err
				}
			}
		}
	}
	payload, err := common.Marshal(request)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(payload), nil
}

func (adaptor *V2TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, body io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(adaptor, c, info, body)
}

func (adaptor *V2TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (string, []byte, *dto.TaskError) {
	defer resp.Body.Close()
	var result struct {
		TaskID string `json:"task_id"`
	}
	if err := common.DecodeJson(resp.Body, &result); err != nil {
		return "", nil, service.TaskErrorWrapper(err, "invalid_upstream_response", http.StatusBadGateway)
	}
	if result.TaskID == "" {
		return "", nil, service.TaskErrorWrapper(fmt.Errorf("missing upstream task_id"), "invalid_upstream_response", http.StatusBadGateway)
	}
	var initial any = map[string]any{
		"id": info.PublicTaskID, "model": info.OriginModelName, "status": "queued", "created_at": time.Now().Unix(),
		"duration": adaptor.request.Duration, "resolution": adaptor.request.Resolution, "task_type": "generation", "modality": "video",
	}
	if adaptor.request.ResponseFormat != "flat" {
		initial = map[string]any{"task": initial}
	}
	data, err := common.Marshal(initial)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "marshal_response_failed", http.StatusInternalServerError)
	}
	c.JSON(http.StatusOK, gin.H{"task_id": info.PublicTaskID})
	return result.TaskID, data, nil
}

func (*V2TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || taskID == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, err
	}
	baseURL = strings.TrimRight(baseURL, "/")
	paths := []string{videoV2QueryPath, videoV2CreatePath + "/"}
	for index, prefix := range paths {
		path := prefix + url.PathEscape(taskID)
		req, err := http.NewRequest(http.MethodGet, baseURL+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("MiniMax video v2 query GET %s: %w", path, err)
		}
		if resp.StatusCode == http.StatusOK {
			return resp, nil
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound || index == len(paths)-1 {
			return nil, fmt.Errorf("MiniMax video v2 query GET %s returned HTTP %d", path, resp.StatusCode)
		}
	}
	return nil, fmt.Errorf("MiniMax video v2 query failed")
}

func (*V2TaskAdaptor) GetModelList() []string {
	return []string{"MiniMax-H3", "MiniMax-H3-Highspeed", "MiniMax-H3-Lite", "MiniMax-H3-Max", "MiniMax-H3-Max-Turbo", "MiniMax-H3-MG", "MiniMax-H3-NC"}
}

func (*V2TaskAdaptor) GetChannelName() string { return "minimax-video-v2" }

type videoV2Task struct {
	Status  string `json:"status"`
	Content struct {
		URL string `json:"url"`
	} `json:"content"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (*V2TaskAdaptor) ParseTaskResult(data []byte) (*relaycommon.TaskInfo, error) {
	var response struct {
		videoV2Task
		Task *videoV2Task `json:"task"`
	}
	if err := common.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	result := &response.videoV2Task
	if response.Task != nil {
		result = response.Task
	}
	switch result.Status {
	case "queued":
		return &relaycommon.TaskInfo{Status: model.TaskStatusQueued}, nil
	case "running":
		return &relaycommon.TaskInfo{Status: model.TaskStatusInProgress}, nil
	case "succeeded":
		if result.Content.URL == "" {
			return nil, fmt.Errorf("MiniMax video v2 result has no video URL")
		}
		return &relaycommon.TaskInfo{Status: model.TaskStatusSuccess, Url: result.Content.URL}, nil
	case "failed", "cancelled":
		return &relaycommon.TaskInfo{Status: model.TaskStatusFailure, Reason: taskcommon.DefaultString(result.Error.Message, result.Status)}, nil
	default:
		return nil, fmt.Errorf("unknown MiniMax video v2 task status: %q", result.Status)
	}
}

func MiniMaxV2TaskResponse(task *model.Task) ([]byte, error) {
	var response map[string]json.RawMessage
	if err := common.Unmarshal(task.Data, &response); err != nil {
		return nil, err
	}
	wrapped, isWrapped := response["task"]
	fields := response
	if isWrapped {
		fields = nil
		if err := common.Unmarshal(wrapped, &fields); err != nil {
			return nil, err
		}
	}
	if fields == nil {
		return nil, fmt.Errorf("missing MiniMax video v2 task data")
	}
	publicID, err := common.Marshal(task.TaskID)
	if err != nil {
		return nil, err
	}
	fields["id"] = publicID
	if task.Status == model.TaskStatusFailure {
		var status string
		_ = common.Unmarshal(fields["status"], &status)
		if status != "failed" && status != "cancelled" {
			fields["status"] = json.RawMessage(`"failed"`)
			taskError, err := common.Marshal(map[string]string{"message": task.FailReason})
			if err != nil {
				return nil, err
			}
			fields["error"] = taskError
		}
	}
	if isWrapped {
		return common.Marshal(map[string]any{"task": fields})
	}
	return common.Marshal(fields)
}
