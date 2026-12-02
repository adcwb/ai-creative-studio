package einort

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
	"github.com/cloudwego/eino/schema"
)

const (
	defaultCopilotLLMTimeout = 120 * time.Second
	defaultDramaLLMTimeout   = 180 * time.Second
	maxLLMTimeout            = 600 * time.Second
	maxLLMResponseBytes      = 4 << 20
	maxErrorSnippetBytes     = 512
)

func resolveLLMTimeout(provider catalog.Provider, defaultTimeout time.Duration) time.Duration {
	d := defaultTimeout
	if d <= 0 {
		d = defaultCopilotLLMTimeout
	}
	if provider.TimeoutMS > 0 {
		cfg := time.Duration(provider.TimeoutMS) * time.Millisecond
		if cfg > d {
			d = cfg
		}
	}
	if d > maxLLMTimeout {
		d = maxLLMTimeout
	}
	return d
}

func resolveChatEndpoint(protocol catalog.Protocol, rawBaseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(rawBaseURL), "/")
	if base == "" {
		return ""
	}
	if protocol == catalog.ProtocolAnthropicMessages {
		switch {
		case strings.HasSuffix(base, "/v1/messages") || strings.HasSuffix(base, "/messages"):
			return base
		case strings.HasSuffix(base, "/v1"):
			return base + "/messages"
		default:
			return base + "/v1/messages"
		}
	}

	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	if u, err := url.Parse(base); err == nil && (u.Path == "" || u.Path == "/") {
		h := strings.ToLower(u.Hostname())
		switch {
		case (strings.HasPrefix(h, "token-plan.") && strings.HasSuffix(h, ".aliyuncs.com")) ||
			h == "dashscope.aliyuncs.com" ||
			h == "dashscope-intl.aliyuncs.com":
			return base + "/compatible-mode/v1/chat/completions"
		case h == "coding.dashscope.aliyuncs.com" || h == "coding-intl.dashscope.aliyuncs.com":
			return base + "/v1/chat/completions"
		}
	}
	return base + "/chat/completions"
}

func invokeChatCompletion(
	ctx context.Context,
	client *http.Client,
	slot *catalogapp.ResolvedSlotExecution,
	input []*schema.Message,
	tools []*schema.ToolInfo,
	defaultTimeout time.Duration,
	maxTokens int,
) (*schema.Message, error) {
	if slot == nil {
		return nil, fmt.Errorf("resolved model slot is nil")
	}
	endpoint := resolveChatEndpoint(slot.Provider.Protocol, slot.Provider.BaseURL)
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return nil, fmt.Errorf("invalid LLM endpoint: %w", err)
	}
	if client == nil {
		client = &http.Client{Timeout: 0}
	}

	timeout := resolveLLMTimeout(slot.Provider, defaultTimeout)
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		rawBody []byte
		err     error
	)
	isAnthropic := slot.Provider.Protocol == catalog.ProtocolAnthropicMessages
	if isAnthropic {
		rawBody, err = buildAnthropicRequestBody(slot.Model.ModelCode, input, tools, maxTokens)
	} else {
		rawBody, err = buildOpenAIRequestBody(slot.Model.ModelCode, input, tools)
	}
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if isAnthropic {
		req.Header.Set("x-api-key", slot.APIKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+slot.APIKey)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxLLMResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read upstream response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream LLM HTTP %d: %s", resp.StatusCode, sanitizeErrorSnippet(rawResp))
	}

	if isAnthropic {
		return parseAnthropicResponse(rawResp)
	}
	return parseOpenAIResponse(rawResp)
}

func buildOpenAIRequestBody(modelCode string, input []*schema.Message, tools []*schema.ToolInfo) ([]byte, error) {
	type openAIToolCall struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	type openAIMsg struct {
		Role       string           `json:"role"`
		Content    string           `json:"content,omitempty"`
		ToolCallID string           `json:"tool_call_id,omitempty"`
		ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	}
	msgs := make([]openAIMsg, 0, len(input))
	for _, msg := range input {
		if msg == nil {
			continue
		}
		item := openAIMsg{
			Role:       string(msg.Role),
			Content:    msg.Content,
			ToolCallID: msg.ToolCallID,
		}
		for _, tc := range msg.ToolCalls {
			var call openAIToolCall
			call.ID = tc.ID
			call.Type = "function"
			call.Function.Name = tc.Function.Name
			call.Function.Arguments = tc.Function.Arguments
			item.ToolCalls = append(item.ToolCalls, call)
		}
		msgs = append(msgs, item)
	}

	bodyMap := map[string]any{
		"model":    modelCode,
		"messages": msgs,
	}
	if len(tools) > 0 {
		toolsPayload := make([]map[string]any, 0, len(tools))
		for _, ti := range tools {
			if ti == nil {
				continue
			}
			toolsPayload = append(toolsPayload, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        ti.Name,
					"description": ti.Desc,
				},
			})
		}
		if len(toolsPayload) > 0 {
			bodyMap["tools"] = toolsPayload
		}
	}
	return json.Marshal(bodyMap)
}

func parseOpenAIResponse(rawResp []byte) (*schema.Message, error) {
	var decoded struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rawResp, &decoded); err != nil || len(decoded.Choices) == 0 {
		return nil, fmt.Errorf("invalid openai chat completion payload")
	}
	ch := decoded.Choices[0].Message
	out := &schema.Message{
		Role:    schema.Assistant,
		Content: ch.Content,
	}
	for _, tc := range ch.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, schema.ToolCall{
			ID: tc.ID,
			Function: schema.FunctionCall{
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			},
		})
	}
	return out, nil
}

func buildAnthropicRequestBody(modelCode string, input []*schema.Message, tools []*schema.ToolInfo, maxTokens int) ([]byte, error) {
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	var systemParts []string
	messages := make([]map[string]any, 0, len(input))

	for _, msg := range input {
		if msg == nil {
			continue
		}
		switch msg.Role {
		case schema.System:
			if strings.TrimSpace(msg.Content) != "" {
				systemParts = append(systemParts, msg.Content)
			}
		case schema.Tool:
			messages = append(messages, map[string]any{
				"role": "user",
				"content": []map[string]any{
					{
						"type":        "tool_result",
						"tool_use_id": msg.ToolCallID,
						"content":     msg.Content,
					},
				},
			})
		case schema.Assistant:
			if len(msg.ToolCalls) > 0 {
				blocks := make([]map[string]any, 0, len(msg.ToolCalls)+1)
				if msg.Content != "" {
					blocks = append(blocks, map[string]any{
						"type": "text",
						"text": msg.Content,
					})
				}
				for _, tc := range msg.ToolCalls {
					inputObj := map[string]any{}
					if strings.TrimSpace(tc.Function.Arguments) != "" {
						_ = json.Unmarshal([]byte(tc.Function.Arguments), &inputObj)
					}
					blocks = append(blocks, map[string]any{
						"type":  "tool_use",
						"id":    tc.ID,
						"name":  tc.Function.Name,
						"input": inputObj,
					})
				}
				messages = append(messages, map[string]any{
					"role":    "assistant",
					"content": blocks,
				})
			} else {
				messages = append(messages, map[string]any{
					"role":    "assistant",
					"content": msg.Content,
				})
			}
		default:
			messages = append(messages, map[string]any{
				"role":    "user",
				"content": msg.Content,
			})
		}
	}

	bodyMap := map[string]any{
		"model":      modelCode,
		"max_tokens": maxTokens,
		"messages":   messages,
	}
	if len(systemParts) > 0 {
		bodyMap["system"] = strings.Join(systemParts, "\n\n")
	}
	if len(tools) > 0 {
		toolsPayload := make([]map[string]any, 0, len(tools))
		for _, ti := range tools {
			if ti == nil {
				continue
			}
			toolsPayload = append(toolsPayload, map[string]any{
				"name":        ti.Name,
				"description": ti.Desc,
				"input_schema": map[string]any{
					"type":       "object",
					"properties": map[string]any{},
				},
			})
		}
		if len(toolsPayload) > 0 {
			bodyMap["tools"] = toolsPayload
		}
	}
	return json.Marshal(bodyMap)
}

func parseAnthropicResponse(rawResp []byte) (*schema.Message, error) {
	var decoded struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(rawResp, &decoded); err != nil || len(decoded.Content) == 0 {
		return nil, fmt.Errorf("invalid anthropic messages payload")
	}
	out := &schema.Message{
		Role: schema.Assistant,
	}
	var textParts []string
	for _, block := range decoded.Content {
		switch block.Type {
		case "text":
			if block.Text != "" {
				textParts = append(textParts, block.Text)
			}
		case "tool_use":
			args := "{}"
			if trimmed := strings.TrimSpace(string(block.Input)); trimmed != "" {
				args = trimmed
			}
			out.ToolCalls = append(out.ToolCalls, schema.ToolCall{
				ID: block.ID,
				Function: schema.FunctionCall{
					Name:      block.Name,
					Arguments: args,
				},
			})
		}
	}
	out.Content = strings.Join(textParts, "")
	return out, nil
}

func sanitizeErrorSnippet(raw []byte) string {
	if len(raw) == 0 {
		return "empty response"
	}
	if len(raw) > maxErrorSnippetBytes {
		raw = raw[:maxErrorSnippetBytes]
	}
	collapsed := strings.Join(strings.Fields(string(raw)), " ")
	if collapsed == "" {
		return "empty response"
	}
	return collapsed
}
