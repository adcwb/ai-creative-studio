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
	defaultCopilotLLMTimeout = 5 * time.Minute
	defaultDramaLLMTimeout   = 5 * time.Minute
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

	isAnthropic := slot.Provider.Protocol == catalog.ProtocolAnthropicMessages
	doRequest := func(disableThinking bool) (int, []byte, error) {
		var (
			rawBody []byte
			err     error
		)
		if isAnthropic {
			rawBody, err = buildAnthropicRequestBody(slot.Model.ModelCode, input, tools, maxTokens)
		} else {
			rawBody, err = buildOpenAIRequestBodyWithOptions(slot.Model.ModelCode, input, tools, maxTokens, disableThinking)
		}
		if err != nil {
			return 0, nil, err
		}

		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
		if err != nil {
			return 0, nil, err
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
			return 0, nil, err
		}
		defer resp.Body.Close()

		rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxLLMResponseBytes))
		return resp.StatusCode, rawResp, err
	}

	disableThinking := !isAnthropic && shouldDisableCopilotThinking(slot.Model.ModelCode, slot.Provider.BaseURL)
	statusCode, rawResp, err := doRequest(disableThinking)
	if err == nil && !isAnthropic && disableThinking && statusCode == http.StatusBadRequest && strings.Contains(string(rawResp), "enable_thinking") {
		statusCode, rawResp, err = doRequest(false)
	}
	if err != nil {
		return nil, err
	}
	if statusCode < 200 || statusCode >= 300 {
		return nil, fmt.Errorf("upstream LLM HTTP %d: %s", statusCode, sanitizeErrorSnippet(rawResp))
	}

	if isAnthropic {
		return parseAnthropicResponse(rawResp)
	}
	return parseOpenAIResponse(rawResp)
}

func invokeOpenAIJSONFast(
	ctx context.Context,
	client *http.Client,
	slot *catalogapp.ResolvedSlotExecution,
	input []*schema.Message,
	defaultTimeout time.Duration,
	maxTokens int,
) (string, error) {
	if slot == nil {
		return "", fmt.Errorf("resolved model slot is nil")
	}
	endpoint := resolveChatEndpoint(slot.Provider.Protocol, slot.Provider.BaseURL)
	if err := netguard.ValidateOutboundEndpoint(endpoint); err != nil {
		return "", fmt.Errorf("invalid LLM endpoint: %w", err)
	}
	if client == nil {
		client = &http.Client{Timeout: 0}
	}
	timeout := resolveLLMTimeout(slot.Provider, defaultTimeout)
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	doCall := func(disableThinking bool) (int, []byte, error) {
		rawBody, err := buildOpenAIRequestBodyWithOptions(slot.Model.ModelCode, input, nil, maxTokens, disableThinking)
		if err != nil {
			return 0, nil, err
		}
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+slot.APIKey)
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxLLMResponseBytes))
		return resp.StatusCode, rawResp, err
	}

	status, rawResp, err := doCall(true)
	if err == nil && status == http.StatusBadRequest && strings.Contains(string(rawResp), "enable_thinking") {
		status, rawResp, err = doCall(false)
	}
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("upstream LLM HTTP %d: %s", status, sanitizeErrorSnippet(rawResp))
	}
	msg, err := parseOpenAIResponse(rawResp)
	if err != nil {
		return "", err
	}
	return msg.Content, nil
}

func shouldDisableCopilotThinking(modelCode, baseURL string) bool {
	lowerModel := strings.ToLower(strings.TrimSpace(modelCode))
	lowerURL := strings.ToLower(strings.TrimSpace(baseURL))
	return strings.Contains(lowerURL, "aliyuncs.com") ||
		strings.HasPrefix(lowerModel, "qwen") ||
		strings.HasPrefix(lowerModel, "glm") ||
		strings.HasPrefix(lowerModel, "deepseek")
}

func buildOpenAIRequestBody(modelCode string, input []*schema.Message, tools []*schema.ToolInfo) ([]byte, error) {
	return buildOpenAIRequestBodyWithOptions(modelCode, input, tools, 0, false)
}

func resolvePartImageURL(img *schema.MessageInputImage) string {
	if img == nil {
		return ""
	}
	if img.URL != nil && strings.TrimSpace(*img.URL) != "" {
		return strings.TrimSpace(*img.URL)
	}
	if img.Base64Data != nil && strings.TrimSpace(*img.Base64Data) != "" {
		mimeType := strings.TrimSpace(img.MIMEType)
		if mimeType == "" {
			mimeType = "image/png"
		}
		return "data:" + mimeType + ";base64," + strings.TrimSpace(*img.Base64Data)
	}
	return ""
}

func parseDataURI(raw string) (string, string, bool) {
	if !strings.HasPrefix(strings.ToLower(raw), "data:") {
		return "", "", false
	}
	comma := strings.IndexByte(raw, ',')
	if comma < 0 {
		return "", "", false
	}
	meta := raw[len("data:"):comma]
	b64 := strings.TrimSpace(raw[comma+1:])
	if b64 == "" || !strings.Contains(strings.ToLower(meta), ";base64") {
		return "", "", false
	}
	mediaType := strings.TrimSpace(strings.Split(meta, ";")[0])
	if mediaType == "" {
		mediaType = "image/png"
	}
	return mediaType, b64, true
}

func buildOpenAIRequestBodyWithOptions(modelCode string, input []*schema.Message, tools []*schema.ToolInfo, maxTokens int, disableThinking bool) ([]byte, error) {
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
		Content    any              `json:"content,omitempty"`
		ToolCallID string           `json:"tool_call_id,omitempty"`
		ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
	}
	msgs := make([]openAIMsg, 0, len(input))
	for _, msg := range input {
		if msg == nil {
			continue
		}
		var content any = msg.Content
		if len(msg.UserInputMultiContent) > 0 {
			parts := make([]map[string]any, 0, len(msg.UserInputMultiContent))
			for _, part := range msg.UserInputMultiContent {
				switch part.Type {
				case schema.ChatMessagePartTypeText:
					if part.Text != "" {
						parts = append(parts, map[string]any{
							"type": "text",
							"text": part.Text,
						})
					}
				case schema.ChatMessagePartTypeImageURL:
					if imgURL := resolvePartImageURL(part.Image); imgURL != "" {
						parts = append(parts, map[string]any{
							"type":      "image_url",
							"image_url": map[string]any{"url": imgURL},
						})
					}
				}
			}
			if len(parts) > 0 {
				content = parts
			}
		}
		item := openAIMsg{
			Role:       string(msg.Role),
			Content:    content,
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
	if maxTokens > 0 {
		bodyMap["max_tokens"] = maxTokens
	}
	if disableThinking {
		bodyMap["enable_thinking"] = false
	}
	if len(tools) > 0 {
		toolsPayload := make([]map[string]any, 0, len(tools))
		for _, ti := range tools {
			if ti == nil {
				continue
			}
			fn := map[string]any{"name": ti.Name, "description": ti.Desc}
			if ti.ParamsOneOf != nil {
				params, err := ti.ParamsOneOf.ToJSONSchema()
				if err != nil {
					return nil, err
				}
				fn["parameters"] = params
			}
			toolsPayload = append(toolsPayload, map[string]any{"type": "function", "function": fn})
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
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(rawResp, &decoded); err != nil || len(decoded.Choices) == 0 {
		return nil, fmt.Errorf("invalid openai chat completion payload")
	}
	ch := decoded.Choices[0].Message
	out := &schema.Message{
		Role:    schema.Assistant,
		Content: ch.Content,
	}
	inTok := decoded.Usage.PromptTokens
	if inTok <= 0 {
		inTok = decoded.Usage.InputTokens
	}
	outTok := decoded.Usage.CompletionTokens
	if outTok <= 0 {
		outTok = decoded.Usage.OutputTokens
	}
	totTok := decoded.Usage.TotalTokens
	if totTok <= 0 && (inTok > 0 || outTok > 0) {
		totTok = inTok + outTok
	}
	if inTok > 0 || outTok > 0 || totTok > 0 {
		out.ResponseMeta = &schema.ResponseMeta{
			Usage: &schema.TokenUsage{
				PromptTokens:     inTok,
				CompletionTokens: outTok,
				TotalTokens:      totTok,
			},
		}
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
			if len(msg.UserInputMultiContent) > 0 {
				blocks := make([]map[string]any, 0, len(msg.UserInputMultiContent))
				for _, part := range msg.UserInputMultiContent {
					switch part.Type {
					case schema.ChatMessagePartTypeText:
						if part.Text != "" {
							blocks = append(blocks, map[string]any{
								"type": "text",
								"text": part.Text,
							})
						}
					case schema.ChatMessagePartTypeImageURL:
						imgURL := resolvePartImageURL(part.Image)
						if imgURL == "" {
							continue
						}
						if mediaType, b64, ok := parseDataURI(imgURL); ok {
							blocks = append(blocks, map[string]any{
								"type": "image",
								"source": map[string]any{
									"type":       "base64",
									"media_type": mediaType,
									"data":       b64,
								},
							})
						} else {
							blocks = append(blocks, map[string]any{
								"type": "image",
								"source": map[string]any{
									"type": "url",
									"url":  imgURL,
								},
							})
						}
					}
				}
				if len(blocks) > 0 {
					messages = append(messages, map[string]any{
						"role":    "user",
						"content": blocks,
					})
					continue
				}
			}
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
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(rawResp, &decoded); err != nil || len(decoded.Content) == 0 {
		return nil, fmt.Errorf("invalid anthropic messages payload")
	}
	out := &schema.Message{
		Role: schema.Assistant,
	}
	if decoded.Usage.InputTokens > 0 || decoded.Usage.OutputTokens > 0 {
		out.ResponseMeta = &schema.ResponseMeta{
			Usage: &schema.TokenUsage{
				PromptTokens:     decoded.Usage.InputTokens,
				CompletionTokens: decoded.Usage.OutputTokens,
				TotalTokens:      decoded.Usage.InputTokens + decoded.Usage.OutputTokens,
			},
		}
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

// EnhanceImagePrompt calls the resolved LLM chat model to expand a brief visual idea
// into a rich, concrete image generation prompt while preserving the input language.
func EnhanceImagePrompt(
	ctx context.Context,
	client *http.Client,
	slot *catalogapp.ResolvedSlotExecution,
	rawPrompt string,
) (string, error) {
	enhanced, _, err := EnhanceImagePromptWithUsage(ctx, client, slot, rawPrompt)
	return enhanced, err
}

// EnhanceImagePromptWithUsage expands a brief prompt and returns upstream token usage if available.
func EnhanceImagePromptWithUsage(
	ctx context.Context,
	client *http.Client,
	slot *catalogapp.ResolvedSlotExecution,
	rawPrompt string,
) (string, *schema.TokenUsage, error) {
	trimmed := strings.TrimSpace(rawPrompt)
	if trimmed == "" {
		return "", nil, fmt.Errorf("prompt cannot be empty")
	}
	systemPrompt := strings.Join([]string{
		"你是一位资深跨模态视觉美术指导与摄影导演（Universal Visual Prompt Architect）。",
		"请将用户输入的简短画面描述扩写为一条高采纳率、跨生图模型（百炼/Gemini/OpenAI/Flux 等）通用的静态关键帧提示词。",
		"要求：",
		"1. 保持与用户输入一致的语言（中文输入则输出中文，英文输入则输出英文）。",
		"2. 自适应识别题材风格（写实电影 / 2D 国漫日漫 / 3D CG 渲染 / 商业海报摄影），不要强行套用单一摄影腔。",
		"3. 严格按「核心主体与表情定格 → 空间站位与景别构图 → 光学镜头/景深 → 光影方向与色彩基调 → 材质细节与画风」组织成单一连贯段落。",
		"4. 只描写单一静止瞬间，避免连续多阶段动作动词（如“转身跑过去再回头”），并自然约束为纯净单幅画面、无文字水印、无多格拼图。",
		"5. 只输出最终优化后的单段提示词正文，不要包含标题、序号、解释说明或 Markdown 代码块。",
	}, "\n")
	msg, err := invokeChatCompletion(
		ctx,
		client,
		slot,
		[]*schema.Message{
			schema.SystemMessage(systemPrompt),
			schema.UserMessage(trimmed),
		},
		nil,
		defaultCopilotLLMTimeout,
		1024,
	)
	if err != nil {
		return "", nil, err
	}
	cleaned := cleanEnhancedPrompt(msg.Content)
	if cleaned == "" {
		return "", nil, fmt.Errorf("LLM returned empty enhanced prompt")
	}
	var usage *schema.TokenUsage
	if msg.ResponseMeta != nil {
		usage = msg.ResponseMeta.Usage
	}
	return cleaned, usage, nil
}

func cleanEnhancedPrompt(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		} else {
			s = strings.TrimPrefix(s, "```")
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	return s
}
