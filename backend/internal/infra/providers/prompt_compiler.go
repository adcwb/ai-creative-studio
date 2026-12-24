package providers

import (
	"fmt"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

// ReferenceBinding attaches semantic identity to a reference image/audio URL so
// every upstream provider can receive optimal index-grounded instructions at zero extra token cost.
type ReferenceBinding struct {
	Role string `json:"role,omitempty"` // character | scene | prop | anchor | first_frame | last_frame | driving_audio
	Name string `json:"name,omitempty"`
	URL  string `json:"url"`
}

const (
	// DefaultAntiArtifactNegativePrompt suppresses common image/video defects across providers
	// that accept a dedicated negative_prompt channel (Bailian, Ark, ComfyUI).
	DefaultAntiArtifactNegativePrompt = "文字水印, 字幕, 签名, 三视图拼图, 漫画分格边框, 多余手指, 肢体扭曲, 面部崩坏, 双头分身, 动态模糊, 低分辨率, 过曝失真"
	// DefaultSingleFramePurityClause folds anti-artifact guidance cleanly for APIs without negative_prompt.
	DefaultSingleFramePurityClause = "Single clean uninterrupted frame, anatomically accurate hands and face, no text, no watermarks, no split panels, no character sheet grid."
)

// IsDashScopeHost reports whether baseURL targets Alibaba Bailian / DashScope endpoints.
func IsDashScopeHost(baseURL string) bool {
	lower := strings.ToLower(strings.TrimSpace(baseURL))
	return strings.Contains(lower, "aliyuncs.com") || strings.Contains(lower, "dashscope")
}

// IsDashScopeNativeImageModel reports whether modelCode belongs to DashScope multimodal image families.
func IsDashScopeNativeImageModel(modelCode string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelCode))
	return strings.HasPrefix(lower, "qwen-image") ||
		strings.HasPrefix(lower, "wan2.5-i2i") ||
		strings.HasPrefix(lower, "wan2.6-image") ||
		strings.HasPrefix(lower, "wan2.7-image") ||
		strings.HasPrefix(lower, "wanx2.")
}

// IsSupportedDashScopeVideoModel reports whether modelCode belongs to a supported Alibaba Bailian video family.
func IsSupportedDashScopeVideoModel(modelCode string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelCode))
	for _, prefix := range []string{
		"wan2.2", "wan2.5", "wan2.6", "wan2.7", "wan3.0",
		"wanx2.1", "happywan", "happyhorse",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// IsSupportedVideoExecution is the unified routing check shared by workers and providers.
func IsSupportedVideoExecution(provider catalog.Provider, modelCode string) bool {
	switch provider.Protocol {
	case catalog.ProtocolKlingVideo, catalog.ProtocolMinimaxVideo, catalog.ProtocolArkVisual, catalog.ProtocolComfyUIHTTP, catalog.ProtocolAutoDLComfyUI:
		return true
	default:
		return IsSupportedDashScopeVideoModel(modelCode)
	}
}

func roleLabelZH(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "character":
		return "角色"
	case "scene":
		return "场景"
	case "prop":
		return "道具"
	case "anchor":
		return "上一镜头视觉基准"
	case "first_frame":
		return "首帧画面"
	case "last_frame":
		return "尾帧画面"
	default:
		return "参考"
	}
}

func roleLabelEN(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "character":
		return "exact character identity and outfit reference"
	case "scene":
		return "scene layout and lighting reference"
	case "prop":
		return "prop appearance reference"
	case "anchor":
		return "previous shot visual continuity anchor"
	case "first_frame":
		return "starting keyframe"
	case "last_frame":
		return "ending keyframe"
	default:
		return "visual reference"
	}
}

func formatReferencePrefixZH(bindings []ReferenceBinding) string {
	parts := make([]string, 0, len(bindings))
	for i, b := range bindings {
		if strings.TrimSpace(b.URL) == "" {
			continue
		}
		label := roleLabelZH(b.Role)
		name := strings.TrimSpace(b.Name)
		if name != "" {
			parts = append(parts, fmt.Sprintf("图%d为%s「%s」外观与特征基准", i+1, label, name))
		} else {
			parts = append(parts, fmt.Sprintf("图%d为%s", i+1, label))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "【参考基准】" + strings.Join(parts, "，") + "；请严格保持各主体与对应参考图一致："
}

func formatReferencePrefixEN(bindings []ReferenceBinding) string {
	parts := make([]string, 0, len(bindings))
	for i, b := range bindings {
		if strings.TrimSpace(b.URL) == "" {
			continue
		}
		label := roleLabelEN(b.Role)
		name := strings.TrimSpace(b.Name)
		if name != "" {
			parts = append(parts, fmt.Sprintf("image %d as the %s for %q", i+1, label, name))
		} else {
			parts = append(parts, fmt.Sprintf("image %d as the %s", i+1, label))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "Use attached " + strings.Join(parts, ", ") + ". Preserve strict visual consistency with each reference. "
}

func containsPromptMarker(prompt, marker string) bool {
	return strings.Contains(strings.ToLower(prompt), strings.ToLower(marker))
}

func syncReferenceURLsFromBindings(req *ImageGenRequest) {
	if len(req.ReferenceURLs) > 0 || len(req.ReferenceBindings) == 0 {
		return
	}
	for _, b := range req.ReferenceBindings {
		if trimmed := strings.TrimSpace(b.URL); trimmed != "" {
			req.ReferenceURLs = append(req.ReferenceURLs, trimmed)
		}
	}
}

// CompileImagePromptDialect adapts a vendor-agnostic ImageGenRequest into the optimal
// prompt/reference/negative format for the target provider protocol without any extra LLM call.
func CompileImagePromptDialect(protocol catalog.Protocol, modelCode string, req ImageGenRequest) ImageGenRequest {
	out := req
	out.Prompt = strings.TrimSpace(req.Prompt)
	syncReferenceURLsFromBindings(&out)

	if len(out.ReferenceBindings) > 0 && out.Prompt != "" {
		switch protocol {
		case catalog.ProtocolGeminiNative:
			if !containsPromptMarker(out.Prompt, "use attached image") {
				if prefix := formatReferencePrefixEN(out.ReferenceBindings); prefix != "" {
					out.Prompt = prefix + out.Prompt
				}
			}
		case catalog.ProtocolOpenAIChat:
			if IsDashScopeNativeImageModel(modelCode) || containsCJK(out.Prompt) {
				if !containsPromptMarker(out.Prompt, "【参考基准】") {
					if prefix := formatReferencePrefixZH(out.ReferenceBindings); prefix != "" {
						out.Prompt = prefix + out.Prompt
					}
				}
			} else if !containsPromptMarker(out.Prompt, "use attached image") {
				if prefix := formatReferencePrefixEN(out.ReferenceBindings); prefix != "" {
					out.Prompt = prefix + out.Prompt
				}
			}
		default:
			if !containsPromptMarker(out.Prompt, "【参考基准】") {
				if prefix := formatReferencePrefixZH(out.ReferenceBindings); prefix != "" {
					out.Prompt = prefix + out.Prompt
				}
			}
		}
	}

	switch protocol {
	case catalog.ProtocolGeminiNative:
		if strings.TrimSpace(out.NegativePrompt) != "" {
			if !containsPromptMarker(out.Prompt, "avoid:") && !containsPromptMarker(out.Prompt, "no text") {
				out.Prompt = out.Prompt + " Avoid: " + strings.TrimSpace(out.NegativePrompt) + "."
			}
			out.NegativePrompt = ""
		} else if len(out.ReferenceBindings) > 0 && !containsPromptMarker(out.Prompt, "single clean") {
			out.Prompt = out.Prompt + " " + DefaultSingleFramePurityClause
		}
	case catalog.ProtocolArkVisual, catalog.ProtocolComfyUIHTTP, catalog.ProtocolAutoDLComfyUI:
		if strings.TrimSpace(out.NegativePrompt) == "" && len(out.ReferenceBindings) > 0 {
			out.NegativePrompt = DefaultAntiArtifactNegativePrompt
		}
	case catalog.ProtocolOpenAIChat:
		if IsDashScopeNativeImageModel(modelCode) {
			if strings.TrimSpace(out.NegativePrompt) == "" && len(out.ReferenceBindings) > 0 {
				out.NegativePrompt = DefaultAntiArtifactNegativePrompt
			}
		} else if strings.TrimSpace(out.NegativePrompt) != "" && !containsPromptMarker(out.Prompt, "avoid:") {
			out.Prompt = out.Prompt + " Avoid: " + strings.TrimSpace(out.NegativePrompt) + "."
		}
	}

	return out
}

// CompileVideoPromptDialect adapts a vendor-agnostic video generation request for I2V, KF2V, or R2V modes.
func CompileVideoPromptDialect(protocol catalog.Protocol, modelCode string, req ImageGenRequest, opts VideoGenOptions) ImageGenRequest {
	out := req
	out.Prompt = strings.TrimSpace(req.Prompt)
	syncReferenceURLsFromBindings(&out)

	// In R2V multi-subject mode (no locked first frame), bind subject reference indices explicitly.
	if !opts.FirstFrame && len(opts.ReferenceBindings) > 0 && out.Prompt != "" {
		if len(out.ReferenceURLs) == 0 {
			for _, b := range opts.ReferenceBindings {
				if trimmed := strings.TrimSpace(b.URL); trimmed != "" {
					out.ReferenceURLs = append(out.ReferenceURLs, trimmed)
				}
			}
		}
		if !containsPromptMarker(out.Prompt, "【参考基准】") && !containsPromptMarker(out.Prompt, "use attached image") {
			if protocol == catalog.ProtocolGeminiNative {
				if prefix := formatReferencePrefixEN(opts.ReferenceBindings); prefix != "" {
					out.Prompt = prefix + out.Prompt
				}
			} else if prefix := formatReferencePrefixZH(opts.ReferenceBindings); prefix != "" {
				out.Prompt = prefix + out.Prompt
			}
		}
	}

	if strings.TrimSpace(out.NegativePrompt) == "" && (protocol == catalog.ProtocolArkVisual || protocol == catalog.ProtocolComfyUIHTTP || protocol == catalog.ProtocolAutoDLComfyUI || IsSupportedDashScopeVideoModel(modelCode)) {
		if len(opts.ReferenceBindings) > 0 || opts.FirstFrame {
			out.NegativePrompt = DefaultAntiArtifactNegativePrompt
		}
	}

	if protocol == catalog.ProtocolMinimaxVideo && opts.FirstFrame {
		out.Prompt = strings.ReplaceAll(out.Prompt, "推进镜头", "[Push in]")
		out.Prompt = strings.ReplaceAll(out.Prompt, "拉远镜头", "[Pull out]")
	}

	return out
}

func containsCJK(s string) bool {
	for _, r := range s {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}
