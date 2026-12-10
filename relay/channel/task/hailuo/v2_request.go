package hailuo

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

type videoV2Request struct {
	Model          string          `json:"model"`
	Content        json.RawMessage `json:"content"`
	Resolution     string          `json:"resolution"`
	Duration       int             `json:"duration"`
	Ratio          string          `json:"ratio,omitempty"`
	Extra          json.RawMessage `json:"extra,omitempty"`
	GenerateAudio  *bool           `json:"generate_audio,omitempty"`
	CallbackURL    string          `json:"callback_url,omitempty"`
	ResponseFormat string          `json:"response_format,omitempty"`
}

func (request *videoV2Request) validate() error {
	model := strings.ToLower(request.Model)
	minDuration := 4
	switch model {
	case "minimax-h3-max", "minimax-h3-max-turbo":
		minDuration = 5
	case "minimax-h3", "minimax-h3-highspeed", "minimax-h3-lite", "minimax-h3-mg", "minimax-h3-nc":
	default:
		return fmt.Errorf("unsupported MiniMax video v2 model: %q", request.Model)
	}
	if request.Duration < minDuration || request.Duration > 15 {
		return fmt.Errorf("duration must be between %d and 15 seconds", minDuration)
	}
	switch request.Resolution {
	case "480P":
		if model == "minimax-h3-mg" {
			return fmt.Errorf("480P is not supported by %s", request.Model)
		}
	case "768P":
	case "2K":
		if model != "minimax-h3" && model != "minimax-h3-mg" {
			return fmt.Errorf("2K is not supported by %s", request.Model)
		}
	default:
		return fmt.Errorf("resolution must be 480P, 768P or 2K")
	}
	if request.CallbackURL != "" {
		return fmt.Errorf("callback_url is not supported; poll the gateway with the returned task ID")
	}
	switch request.ResponseFormat {
	case "", "task", "flat":
	default:
		return fmt.Errorf("response_format must be task or flat")
	}
	var items []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := common.Unmarshal(request.Content, &items); err != nil {
		return fmt.Errorf("invalid content: %w", err)
	}
	for _, item := range items {
		if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
			return nil
		}
	}
	return fmt.Errorf("content must include a non-empty text item")
}
