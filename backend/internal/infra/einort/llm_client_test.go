package einort

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/dramaapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/cloudwego/eino/schema"
)

type stubSlotResolver struct {
	slot *catalogapp.ResolvedSlotExecution
	err  error
}

func (r stubSlotResolver) ResolveSlotExecution(_ context.Context, _ string) (*catalogapp.ResolvedSlotExecution, error) {
	return r.slot, r.err
}

func TestResolveChatEndpoint(t *testing.T) {
	cases := []struct {
		name     string
		protocol catalog.Protocol
		baseURL  string
		want     string
	}{
		{
			name:     "token plan openai compatible path",
			protocol: catalog.ProtocolOpenAIChat,
			baseURL:  "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1",
			want:     "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/chat/completions",
		},
		{
			name:     "token plan bare root host",
			protocol: catalog.ProtocolOpenAIChat,
			baseURL:  "https://token-plan.cn-beijing.maas.aliyuncs.com/",
			want:     "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/chat/completions",
		},
		{
			name:     "token plan full endpoint already present",
			protocol: catalog.ProtocolOpenAIChat,
			baseURL:  "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/chat/completions",
			want:     "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/chat/completions",
		},
		{
			name:     "token plan anthropic messages",
			protocol: catalog.ProtocolAnthropicMessages,
			baseURL:  "https://token-plan.cn-beijing.maas.aliyuncs.com/apps/anthropic",
			want:     "https://token-plan.cn-beijing.maas.aliyuncs.com/apps/anthropic/v1/messages",
		},
		{
			name:     "coding plan bare root host",
			protocol: catalog.ProtocolOpenAIChat,
			baseURL:  "https://coding.dashscope.aliyuncs.com",
			want:     "https://coding.dashscope.aliyuncs.com/v1/chat/completions",
		},
		{
			name:     "coding plan v1 path",
			protocol: catalog.ProtocolOpenAIChat,
			baseURL:  "https://coding.dashscope.aliyuncs.com/v1",
			want:     "https://coding.dashscope.aliyuncs.com/v1/chat/completions",
		},
		{
			name:     "standard openai v1 path",
			protocol: catalog.ProtocolOpenAIChat,
			baseURL:  "https://api.openai.com/v1",
			want:     "https://api.openai.com/v1/chat/completions",
		},
		{
			name:     "standard anthropic v1 path",
			protocol: catalog.ProtocolAnthropicMessages,
			baseURL:  "https://api.anthropic.com/v1",
			want:     "https://api.anthropic.com/v1/messages",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveChatEndpoint(tc.protocol, tc.baseURL); got != tc.want {
				t.Fatalf("resolveChatEndpoint(%q, %q) = %q, want %q", tc.protocol, tc.baseURL, got, tc.want)
			}
		})
	}
}

func TestResolveLLMTimeout(t *testing.T) {
	if got := resolveLLMTimeout(catalog.Provider{TimeoutMS: 60000}, 180*time.Second); got != 180*time.Second {
		t.Fatalf("expected minimum default 180s to be preserved, got %v", got)
	}
	if got := resolveLLMTimeout(catalog.Provider{TimeoutMS: 240000}, 180*time.Second); got != 240*time.Second {
		t.Fatalf("expected larger provider timeout 240s to be honored, got %v", got)
	}
	if got := resolveLLMTimeout(catalog.Provider{TimeoutMS: 900000}, 180*time.Second); got != 600*time.Second {
		t.Fatalf("expected timeout >600s to clamp to 600s, got %v", got)
	}
}

func TestDramaScriptGeneratorOpenAIAndAnthropic(t *testing.T) {
	payloadJSON := `{"episode_title":"第1集 灯塔重启","script_text":"林岚：收到信号。","assets":[{"kind":"character","name":"林岚","description":"黄色雨衣少女","voice_id":"voice_linlan"}],"shots":[{"paragraph_index":0,"title":"镜头1","ten_elements":{"shot_size":"全景","camera_angle":"平视","camera_movement":"缓慢推进","subject_action":"登上礁石","dialogue":"收到信号","lighting":"冷暖逆光","atmosphere":"悬疑科幻","sound_fx":"海浪声","duration_sec":4,"aspect_ratio":"16:9"}}]}`

	t.Run("openai_chat with fenced json and duplicate suffix", func(t *testing.T) {
		var gotAuth, gotPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{
					{
						"message": map[string]any{
							"content": "以下是结果：\n```json\n" + payloadJSON + "\n```",
						},
					},
				},
			})
		}))
		defer srv.Close()

		gen := NewDramaScriptGenerator(stubSlotResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode: "drama.script_writer",
				Provider: catalog.Provider{
					ProviderCode: "bailian-token-plan",
					Protocol:     catalog.ProtocolOpenAIChat,
					BaseURL:      srv.URL + "/compatible-mode/v1/chat/completions",
				},
				APIKey: "sk-sp-test-key",
				Model:  catalog.Model{ModelCode: "qwen3.5-plus"},
			},
		}, srv.Client())

		res, err := gen.GenerateScript(context.Background(), dramaapp.GenerateScriptRequest{
			SeriesTitle: "海岛冒险记",
			SceneIdea:   "灯塔重启",
			TargetShots: 8,
		})
		if err != nil {
			t.Fatalf("GenerateScript failed: %v", err)
		}
		if gotPath != "/compatible-mode/v1/chat/completions" || gotAuth != "Bearer sk-sp-test-key" {
			t.Fatalf("unexpected request path=%q auth=%q", gotPath, gotAuth)
		}
		if res.EngineSource != "qwen3.5-plus" || res.EpisodeTitle != "第1集 灯塔重启" || len(res.Shots) != 1 {
			t.Fatalf("unexpected parsed result: %+v", res)
		}
	})

	t.Run("anthropic_messages protocol", func(t *testing.T) {
		var gotKey, gotVer, gotPath string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotKey = r.Header.Get("x-api-key")
			gotVer = r.Header.Get("anthropic-version")
			gotPath = r.URL.Path
			_ = json.NewEncoder(w).Encode(map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": payloadJSON},
				},
			})
		}))
		defer srv.Close()

		gen := NewDramaScriptGenerator(stubSlotResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode: "drama.script_writer",
				Provider: catalog.Provider{
					ProviderCode: "bailian-anthropic",
					Protocol:     catalog.ProtocolAnthropicMessages,
					BaseURL:      srv.URL + "/apps/anthropic",
				},
				APIKey: "sk-sp-ant-key",
				Model:  catalog.Model{ModelCode: "qwen3-coder-plus"},
			},
		}, srv.Client())

		res, err := gen.GenerateScript(context.Background(), dramaapp.GenerateScriptRequest{
			SeriesTitle: "海岛冒险记",
			SceneIdea:   "灯塔重启",
			TargetShots: 8,
		})
		if err != nil {
			t.Fatalf("GenerateScript anthropic failed: %v", err)
		}
		if gotPath != "/apps/anthropic/v1/messages" || gotKey != "sk-sp-ant-key" || gotVer != "2023-06-01" {
			t.Fatalf("unexpected anthropic request path=%q key=%q ver=%q", gotPath, gotKey, gotVer)
		}
		if res.EngineSource != "qwen3-coder-plus" || res.ScriptText != "林岚：收到信号。" {
			t.Fatalf("unexpected anthropic result: %+v", res)
		}
	})
}

func TestRoutedChatModelAnthropicToolUse(t *testing.T) {
	var seenSystem string
	var seenPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		var body struct {
			System string `json:"system"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		seenSystem = body.System
		_ = json.NewEncoder(w).Encode(map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": "正在读取设定"},
				{
					"type":  "tool_use",
					"id":    "toolu_01",
					"name":  "read_story_bible",
					"input": map[string]any{"query": "林岚"},
				},
			},
		})
	}))
	defer srv.Close()

	baseModel := newRoutedChatModel(stubSlotResolver{
		slot: &catalogapp.ResolvedSlotExecution{
			SlotCode: "copilot.planner",
			Provider: catalog.Provider{
				ProviderCode: "bailian-anthropic",
				Protocol:     catalog.ProtocolAnthropicMessages,
				BaseURL:      srv.URL + "/apps/anthropic",
			},
			APIKey: "sk-sp-ant",
			Model:  catalog.Model{ModelCode: "qwen3.5-plus"},
		},
	}, srv.Client(), agentapp.RunExecutionSpec{
		Run: agentic.CopilotRun{ID: "run_1", StudioDomain: "drama", Prompt: "检查设定"},
	}, false)

	bound, err := baseModel.WithTools([]*schema.ToolInfo{
		{Name: "read_story_bible", Desc: "读取设定"},
	})
	if err != nil {
		t.Fatalf("WithTools failed: %v", err)
	}

	msg, err := bound.Generate(context.Background(), []*schema.Message{
		schema.SystemMessage("你是导演助手"),
		schema.UserMessage("检查林岚设定"),
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if seenPath != "/apps/anthropic/v1/messages" || seenSystem != "你是导演助手" {
		t.Fatalf("unexpected anthropic request path=%q system=%q", seenPath, seenSystem)
	}
	if msg.Content != "正在读取设定" || len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "toolu_01" || msg.ToolCalls[0].Function.Name != "read_story_bible" {
		t.Fatalf("unexpected parsed message: %+v", msg)
	}
}

func TestEnhanceImagePrompt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"role":    "assistant",
						"content": "```\n极简钛金属旗舰音响特写，三点柔光棚拍，85mm微距构图，高解析细节\n```",
					},
				},
			},
		})
	}))
	defer srv.Close()

	slot := &catalogapp.ResolvedSlotExecution{
		SlotCode: "image.prompt_enhance",
		Provider: catalog.Provider{
			Protocol: catalog.ProtocolOpenAIChat,
			BaseURL:  srv.URL + "/v1",
		},
		APIKey: "sk-test",
		Model:  catalog.Model{ModelCode: "qwen-plus"},
	}
	got, err := EnhanceImagePrompt(context.Background(), srv.Client(), slot, "极简金属音响")
	if err != nil {
		t.Fatalf("EnhanceImagePrompt failed: %v", err)
	}
	want := "极简钛金属旗舰音响特写，三点柔光棚拍，85mm微距构图，高解析细节"
	if got != want {
		t.Fatalf("EnhanceImagePrompt = %q, want %q", got, want)
	}
}

func TestMultimodalRequestBodies(t *testing.T) {
	b64 := "iVBORw0KGgo="
	msg := &schema.Message{
		Role:    schema.User,
		Content: "分析这张参考图",
		UserInputMultiContent: []schema.MessageInputPart{
			{Type: schema.ChatMessagePartTypeText, Text: "分析这张参考图"},
			{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{
						Base64Data: &b64,
						MIMEType:   "image/png",
					},
				},
			},
		},
	}

	openAIRaw, err := buildOpenAIRequestBodyWithOptions("qwen3.8-max", []*schema.Message{msg}, nil, 1024, true)
	if err != nil {
		t.Fatalf("buildOpenAIRequestBodyWithOptions failed: %v", err)
	}
	var openAIReq struct {
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(openAIRaw, &openAIReq); err != nil {
		t.Fatalf("unmarshal openai request failed: %v", err)
	}
	if len(openAIReq.Messages) != 1 || len(openAIReq.Messages[0].Content) != 2 {
		t.Fatalf("unexpected openai multimodal content: %+v", openAIReq.Messages)
	}
	if openAIReq.Messages[0].Content[1].Type != "image_url" ||
		openAIReq.Messages[0].Content[1].ImageURL.URL != "data:image/png;base64,iVBORw0KGgo=" {
		t.Fatalf("unexpected openai image_url part: %+v", openAIReq.Messages[0].Content[1])
	}

	anthropicRaw, err := buildAnthropicRequestBody("claude-sonnet", []*schema.Message{msg}, nil, 1024)
	if err != nil {
		t.Fatalf("buildAnthropicRequestBody failed: %v", err)
	}
	var anthropicReq struct {
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type   string `json:"type"`
				Text   string `json:"text"`
				Source struct {
					Type      string `json:"type"`
					MediaType string `json:"media_type"`
					Data      string `json:"data"`
				} `json:"source"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(anthropicRaw, &anthropicReq); err != nil {
		t.Fatalf("unmarshal anthropic request failed: %v", err)
	}
	if len(anthropicReq.Messages) != 1 || len(anthropicReq.Messages[0].Content) != 2 {
		t.Fatalf("unexpected anthropic multimodal content: %+v", anthropicReq.Messages)
	}
	imgPart := anthropicReq.Messages[0].Content[1]
	if imgPart.Type != "image" || imgPart.Source.Type != "base64" || imgPart.Source.MediaType != "image/png" || imgPart.Source.Data != "iVBORw0KGgo=" {
		t.Fatalf("unexpected anthropic image part: %+v", imgPart)
	}
}

func TestParseResponseTokenUsage(t *testing.T) {
	openAIResp := []byte(`{
		"choices":[{"message":{"content":"已完成"}}],
		"usage":{"prompt_tokens":88,"completion_tokens":32,"total_tokens":120}
	}`)
	msgOpenAI, err := parseOpenAIResponse(openAIResp)
	if err != nil {
		t.Fatalf("parseOpenAIResponse failed: %v", err)
	}
	if msgOpenAI.ResponseMeta == nil || msgOpenAI.ResponseMeta.Usage == nil ||
		msgOpenAI.ResponseMeta.Usage.PromptTokens != 88 ||
		msgOpenAI.ResponseMeta.Usage.CompletionTokens != 32 ||
		msgOpenAI.ResponseMeta.Usage.TotalTokens != 120 {
		t.Fatalf("unexpected OpenAI ResponseMeta.Usage: %+v", msgOpenAI.ResponseMeta)
	}

	anthropicResp := []byte(`{
		"content":[{"type":"text","text":"已完成"}],
		"usage":{"input_tokens":60,"output_tokens":40}
	}`)
	msgAnthropic, err := parseAnthropicResponse(anthropicResp)
	if err != nil {
		t.Fatalf("parseAnthropicResponse failed: %v", err)
	}
	if msgAnthropic.ResponseMeta == nil || msgAnthropic.ResponseMeta.Usage == nil ||
		msgAnthropic.ResponseMeta.Usage.PromptTokens != 60 ||
		msgAnthropic.ResponseMeta.Usage.CompletionTokens != 40 ||
		msgAnthropic.ResponseMeta.Usage.TotalTokens != 100 {
		t.Fatalf("unexpected Anthropic ResponseMeta.Usage: %+v", msgAnthropic.ResponseMeta)
	}
}
