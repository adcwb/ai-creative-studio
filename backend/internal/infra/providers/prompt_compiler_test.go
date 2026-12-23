package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

func TestCompileImagePromptDialect(t *testing.T) {
	bindings := []ReferenceBinding{
		{Role: "character", Name: "林岚", URL: "https://cdn.example.com/linlan.png"},
		{Role: "scene", Name: "雨夜天台", URL: "https://cdn.example.com/rooftop.png"},
	}

	ds := CompileImagePromptDialect(catalog.ProtocolOpenAIChat, "qwen-image-plus", ImageGenRequest{
		Prompt:            "中近景，林岚站在天台左侧看向远方",
		ReferenceBindings: bindings,
	})
	if !strings.Contains(ds.Prompt, "【参考基准】图1为角色「林岚」") || !strings.Contains(ds.Prompt, "图2为场景「雨夜天台」") {
		t.Fatalf("expected Bailian indexed Chinese reference prefix, got %q", ds.Prompt)
	}
	if ds.NegativePrompt == "" {
		t.Fatalf("expected default anti-artifact negative prompt for Bailian")
	}
	if len(ds.ReferenceURLs) != 2 {
		t.Fatalf("expected ReferenceURLs synced from bindings, got %+v", ds.ReferenceURLs)
	}

	gem := CompileImagePromptDialect(catalog.ProtocolGeminiNative, "gemini-2.5-flash-image-preview", ImageGenRequest{
		Prompt:            "medium close-up portrait on a rainy rooftop",
		NegativePrompt:    "watermarks, split panel",
		ReferenceBindings: bindings,
	})
	if !strings.Contains(gem.Prompt, `image 1 as the exact character identity and outfit reference for "林岚"`) {
		t.Fatalf("expected Gemini natural language reference prefix, got %q", gem.Prompt)
	}
	if gem.NegativePrompt != "" || !strings.Contains(gem.Prompt, "Avoid: watermarks, split panel.") {
		t.Fatalf("expected Gemini negative prompt folded into prompt text, got neg=%q prompt=%q", gem.NegativePrompt, gem.Prompt)
	}
}

func TestCompileVideoPromptDialectAndRouting(t *testing.T) {
	if !IsSupportedVideoExecution(catalog.Provider{Protocol: catalog.ProtocolOpenAIChat}, "wan2.6-i2v-flash") {
		t.Fatal("expected wan2.6-i2v-flash supported")
	}
	if !IsSupportedVideoExecution(catalog.Provider{Protocol: catalog.ProtocolOpenAIChat}, "wan2.7-r2v") {
		t.Fatal("expected wan2.7-r2v supported")
	}
	if !IsSupportedVideoExecution(catalog.Provider{Protocol: catalog.ProtocolComfyUIHTTP}, "wan2.2-ti2v") {
		t.Fatal("expected comfyui_http supported")
	}

	bindings := []ReferenceBinding{
		{Role: "character", Name: "林岚", URL: "https://cdn.example.com/a.png"},
		{Role: "character", Name: "沈默", URL: "https://cdn.example.com/b.png"},
	}
	out := CompileVideoPromptDialect(catalog.ProtocolOpenAIChat, "wan2.6-r2v", ImageGenRequest{
		Prompt: "两人对视后同时抬头",
	}, VideoGenOptions{
		FirstFrame:        false,
		ReferenceBindings: bindings,
	})
	if !strings.Contains(out.Prompt, "图1为角色「林岚」") || len(out.ReferenceURLs) != 2 {
		t.Fatalf("expected R2V multi-subject grounding, got prompt=%q refs=%+v", out.Prompt, out.ReferenceURLs)
	}
}

func TestDashScopeBailianExtendedVideoParams(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(`{"output":{"task_id":"wan26_1","task_status":"SUCCEEDED","video_url":"https://cdn.example.com/v.mp4"}}`))
	}))
	defer srv.Close()

	pe := false
	seed := int64(42)
	res, err := GenerateProviderVideo(context.Background(), srv.Client(), catalog.Provider{
		BaseURL:   srv.URL,
		Protocol:  catalog.ProtocolOpenAIChat,
		TimeoutMS: 500,
	}, "k", "wan2.6-i2v-flash", ImageGenRequest{
		Prompt:         "推进镜头，角色开口说话",
		AspectRatio:    "9:16",
		Seed:           &seed,
		ReferenceURLs:  []string{"https://cdn.example.com/first.png"},
		NegativePrompt: "低分辨率",
	}, VideoGenOptions{
		DurationSeconds: 5,
		FirstFrame:      true,
		DrivingAudioURL: "https://cdn.example.com/voice.mp3",
		Resolution:      "1080p",
		ShotType:        "single",
		PromptExtend:    &pe,
	})
	if err != nil || res.MediaURL != "https://cdn.example.com/v.mp4" {
		t.Fatalf("unexpected res=%+v err=%v", res, err)
	}
	input, _ := gotBody["input"].(map[string]any)
	params, _ := gotBody["parameters"].(map[string]any)
	if input["audio_url"] != "https://cdn.example.com/voice.mp3" || input["negative_prompt"] != "低分辨率" {
		t.Fatalf("unexpected input: %+v", input)
	}
	if params["resolution"] != "1080P" || params["shot_type"] != "single" || params["watermark"] != false || params["prompt_extend"] != false {
		t.Fatalf("unexpected params: %+v", params)
	}
}

func TestGeminiImageConfigAndOpenAIMultiRefEdit(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 1}
	imgDataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)

	var gotImageConfig map[string]any
	var gotMultiFieldCount int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1beta/models/gemini-2.5-flash-image:generateContent":
			var p map[string]any
			_ = json.NewDecoder(r.Body).Decode(&p)
			gc, _ := p["generationConfig"].(map[string]any)
			gotImageConfig, _ = gc["imageConfig"].(map[string]any)
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"image/png","data":"` + base64.StdEncoding.EncodeToString(pngBytes) + `"}}]}}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"totalTokenCount":15}}`))
		case "/v1/images/edits":
			if err := r.ParseMultipartForm(4 << 20); err == nil {
				gotMultiFieldCount = len(r.MultipartForm.File["image[]"])
			}
			_, _ = w.Write([]byte(`{"data":[{"url":"https://cdn.example.com/multi.png"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	_, err := GenerateImage(ctx, srv.Client(), catalog.Provider{
		BaseURL:  srv.URL + "/v1beta",
		Protocol: catalog.ProtocolGeminiNative,
	}, "gkey", "gemini-2.5-flash-image", ImageGenRequest{
		Prompt:      "cinematic portrait",
		AspectRatio: "16:9",
		Resolution:  "2k",
	})
	if err != nil {
		t.Fatalf("gemini failed: %v", err)
	}
	if gotImageConfig["aspectRatio"] != "16:9" || gotImageConfig["imageSize"] != "2K" {
		t.Fatalf("expected gemini imageConfig 16:9 / 2K, got %+v", gotImageConfig)
	}

	_, err = GenerateImage(ctx, srv.Client(), catalog.Provider{
		BaseURL:  srv.URL + "/v1",
		Protocol: catalog.ProtocolOpenAIChat,
	}, "okey", "gpt-image-1", ImageGenRequest{
		Prompt:        "combine characters",
		AspectRatio:   "1:1",
		ReferenceURLs: []string{imgDataURI, imgDataURI},
	})
	if err != nil {
		t.Fatalf("openai multi edit failed: %v", err)
	}
	if gotMultiFieldCount != 2 {
		t.Fatalf("expected 2 image[] multipart files, got %d", gotMultiFieldCount)
	}
}

func TestComfyUIVideoWorkflowPlaceholdersAndOutput(t *testing.T) {
	var sent map[string]map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prompt":
			var body struct {
				Prompt map[string]map[string]any `json:"prompt"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			sent = body.Prompt
			_, _ = w.Write([]byte(`{"prompt_id":"vid_9"}`))
		case "/history/vid_9":
			_, _ = w.Write([]byte(`{"vid_9":{"status":{"status_str":"success","completed":true},"outputs":{"12":{"gifs":[{"filename":"wan_out.mp4","subfolder":"vid","type":"output"}]}}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	seed := int64(108)
	wf := map[string]any{
		"1": map[string]any{"class_type": "PromptNode", "inputs": map[string]any{"text": "$PROMPT", "neg": "$NEGATIVE_PROMPT"}},
		"2": map[string]any{"class_type": "LoadNode", "inputs": map[string]any{"first": "$FIRST_FRAME", "last": "$LAST_FRAME", "audio": "$AUDIO_URL", "seed": "$SEED"}},
	}
	res, err := ExecuteComfyUIMediaWorkflow(context.Background(), srv.Client(), catalog.Provider{
		BaseURL:   srv.URL,
		Protocol:  catalog.ProtocolComfyUIHTTP,
		TimeoutMS: 500,
	}, "", wf, ComfyUIParams{
		Prompt:         "camera dolly in",
		NegativePrompt: "blur",
		Seed:           &seed,
		FirstFrameURL:  "https://cdn.example.com/first.png",
		LastFrameURL:   "https://cdn.example.com/last.png",
		AudioURL:       "https://cdn.example.com/vo.mp3",
	}, true)
	if err != nil {
		t.Fatalf("comfyui video failed: %v", err)
	}
	if res.MediaKind != "video" || !strings.Contains(res.MediaURL, "filename=wan_out.mp4") {
		t.Fatalf("unexpected comfyui video result: %+v", res)
	}
	if sent["1"]["inputs"].(map[string]any)["text"] != "camera dolly in" ||
		sent["2"]["inputs"].(map[string]any)["first"] != "https://cdn.example.com/first.png" ||
		sent["2"]["inputs"].(map[string]any)["audio"] != "https://cdn.example.com/vo.mp3" {
		t.Fatalf("placeholder substitution failed: %+v", sent)
	}
}
