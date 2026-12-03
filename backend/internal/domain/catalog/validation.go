package catalog

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const DefaultHeartbeatTimeout = 45 * time.Second

func IsValidProtocol(p Protocol) bool {
	switch p {
	case ProtocolOpenAIChat, ProtocolAnthropicMessages, ProtocolGeminiNative,
		ProtocolArkVisual, ProtocolMinimaxVideo, ProtocolKlingVideo, ProtocolComfyUIHTTP:
		return true
	default:
		return false
	}
}

func IsValidModality(m Modality) bool {
	switch m {
	case ModalityTextChat, ModalityImageGeneration, ModalityImageInpaint, ModalityImageCutout, ModalityVideoGeneration,
		ModalityAudioTTS, ModalityAudioASR, ModalityAvatarLipsync, ModalityAvatarRTC:
		return true
	default:
		return false
	}
}

func IsValidNodeType(nt NodeType) bool {
	switch nt {
	case NodeTypeComfyUI, NodeTypeVoiceWorker, NodeTypeAvatarWorker:
		return true
	default:
		return false
	}
}

func ValidateCodeSlug(field, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if len(v) < 2 || len(v) > 64 {
		return "", ErrInvalidInput(field, "编码长度需在 2 至 64 个字符之间")
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return "", ErrInvalidInput(field, "编码仅允许小写字母、数字、连字符、下划线和点号")
	}
	return v, nil
}

func ValidateHTTPURL(field, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", ErrInvalidInput(field, "地址不能为空")
	}
	var rest string
	switch {
	case strings.HasPrefix(v, "https://"):
		rest = strings.TrimPrefix(v, "https://")
	case strings.HasPrefix(v, "http://"):
		rest = strings.TrimPrefix(v, "http://")
	default:
		return "", ErrInvalidInput(field, "必须提供有效的 http 或 https 地址")
	}
	host := rest
	if idx := strings.IndexAny(host, "/?#"); idx >= 0 {
		host = host[:idx]
	}
	if strings.TrimSpace(host) == "" || strings.ContainsAny(v, " \t\n\r") {
		return "", ErrInvalidInput(field, "必须提供有效的 http 或 https 地址")
	}
	return strings.TrimRight(v, "/"), nil
}

func ValidateProviderInput(code, displayName string, protocol Protocol, baseURL string, maxConc, timeoutMS int) error {
	if _, err := ValidateCodeSlug("provider_code", code); err != nil {
		return err
	}
	if strings.TrimSpace(displayName) == "" {
		return ErrInvalidInput("display_name", "供应商名称不能为空")
	}
	if !IsValidProtocol(protocol) {
		return ErrInvalidInput("protocol", "不支持的供应商协议类型")
	}
	if _, err := ValidateHTTPURL("base_url", baseURL); err != nil {
		return err
	}
	if maxConc < 1 || maxConc > 500 {
		return ErrInvalidInput("max_concurrency", "最大并发数需在 1 至 500 之间")
	}
	if timeoutMS < 1000 || timeoutMS > 600000 {
		return ErrInvalidInput("timeout_ms", "超时时间需在 1000 至 600000 毫秒之间")
	}
	return nil
}

func ValidateComputeNodeInput(code, displayName string, nodeType NodeType, endpointURL, webRTCURL string, maxSlots int) error {
	if _, err := ValidateCodeSlug("node_code", code); err != nil {
		return err
	}
	if strings.TrimSpace(displayName) == "" {
		return ErrInvalidInput("display_name", "算力节点名称不能为空")
	}
	if !IsValidNodeType(nodeType) {
		return ErrInvalidInput("node_type", "不支持的算力节点类型")
	}
	if _, err := ValidateHTTPURL("endpoint_url", endpointURL); err != nil {
		return err
	}
	if strings.TrimSpace(webRTCURL) != "" {
		if _, err := ValidateHTTPURL("webrtc_url", webRTCURL); err != nil {
			return err
		}
	}
	if maxSlots < 1 || maxSlots > 128 {
		return ErrInvalidInput("max_slots", "节点并发槽位数需在 1 至 128 之间")
	}
	return nil
}

func ValidateCapabilitySpec(modality Modality, spec CapabilitySpec) (CapabilitySpec, error) {
	if !IsValidModality(modality) {
		return CapabilitySpec{}, ErrInvalidInput("modality", "不支持的模型模态类型")
	}
	if spec.Modality != "" && spec.Modality != modality {
		return CapabilitySpec{}, ErrInvalidInput("capability_spec.modality", "capability_spec.modality 与能力模态不一致")
	}
	spec.Modality = modality
	if spec.MaxReferenceImages < 0 || spec.MaxReferenceImages > 32 {
		return CapabilitySpec{}, ErrInvalidInput("capability_spec.maxReferenceImages", "最大参考图数量需在 0 至 32 之间")
	}
	if spec.MaxPromptChars < 0 || spec.MaxPromptChars > 200000 {
		return CapabilitySpec{}, ErrInvalidInput("capability_spec.maxPromptChars", "提示词字符上限配置无效")
	}
	for _, d := range spec.Durations {
		if d <= 0 || d > 600 {
			return CapabilitySpec{}, ErrInvalidInput("capability_spec.durations", "视频或音频时长枚举项必须大于 0 且不超过 600 秒")
		}
	}
	return spec, nil
}

// CanonicalizeResolution matches raw resolution case-insensitively against spec.Resolutions,
// returning the canonical configured value (e.g. "1k" -> "1K") when supported.
func CanonicalizeResolution(spec CapabilitySpec, raw string) (string, bool) {
	res := strings.TrimSpace(raw)
	if res == "" || len(spec.Resolutions) == 0 {
		return res, true
	}
	for _, candidate := range spec.Resolutions {
		if strings.EqualFold(strings.TrimSpace(candidate), res) {
			return candidate, true
		}
	}
	return res, false
}

// ValidateRequestAgainstSpec enforces strict pre-flight capability checks without silent truncation or coercion.
func ValidateRequestAgainstSpec(spec CapabilitySpec, req TaskRequestParams) error {
	if spec.MaxPromptChars > 0 && utf8.RuneCountInString(req.Prompt) > spec.MaxPromptChars {
		return ErrCapabilityViolation(
			"prompt",
			fmt.Sprintf("提示词长度（%d 字）超出模型上限（%d 字），已拦截以防静默截断", utf8.RuneCountInString(req.Prompt), spec.MaxPromptChars),
		)
	}
	if ar := strings.TrimSpace(req.AspectRatio); ar != "" && len(spec.AspectRatios) > 0 && !slices.Contains(spec.AspectRatios, ar) {
		return ErrCapabilityViolation(
			"aspect_ratio",
			fmt.Sprintf("画幅比例 %s 不在当前模型支持范围 %v 内", ar, spec.AspectRatios),
		)
	}
	if res := strings.TrimSpace(req.Resolution); res != "" && len(spec.Resolutions) > 0 {
		if _, ok := CanonicalizeResolution(spec, res); !ok {
			return ErrCapabilityViolation(
				"resolution",
				fmt.Sprintf("分辨率档位 %s 不在当前模型支持范围 %v 内", res, spec.Resolutions),
			)
		}
	}
	if req.DurationSeconds > 0 && len(spec.Durations) > 0 && !slices.Contains(spec.Durations, req.DurationSeconds) {
		return ErrCapabilityViolation(
			"duration_seconds",
			fmt.Sprintf("时长 %ds 不在当前模型支持范围 %v 内", req.DurationSeconds, spec.Durations),
		)
	}
	if req.ReferenceImageCount < 0 {
		return ErrCapabilityViolation("reference_image_count", "参考图数量不能为负数")
	}
	if spec.MaxReferenceImages > 0 && req.ReferenceImageCount > spec.MaxReferenceImages {
		return ErrCapabilityViolation(
			"reference_image_count",
			fmt.Sprintf("参考图数量 %d 超出当前模型上限 %d 张", req.ReferenceImageCount, spec.MaxReferenceImages),
		)
	}
	if req.ReferenceImageCount > 0 && spec.MaxReferenceImages == 0 &&
		(spec.Modality == ModalityImageGeneration || spec.Modality == ModalityImageInpaint || spec.Modality == ModalityVideoGeneration) {
		return ErrCapabilityViolation("reference_image_count", "当前模型能力不支持参考图输入")
	}
	if req.RequiresInpaintMask && !spec.SupportsInpaintMask {
		return ErrCapabilityViolation("requires_inpaint_mask", "当前模型不支持局部重绘蒙版（supportsInpaintMask=false）")
	}
	if req.RequiresFirstLastFrame && !spec.SupportsFirstLastFrame {
		return ErrCapabilityViolation("requires_first_last_frame", "当前模型不支持首尾帧（supportsFirstLastFrame=false）")
	}
	return nil
}

func SupportsDramaVideoModel(model string) bool {
	return strings.HasPrefix(model, "wan3.0-video")
}

func SupportsDramaVoiceModel(model string) bool {
	if strings.Contains(model, "realtime") {
		return false
	}
	return strings.HasPrefix(model, "qwen3-tts-") ||
		(strings.HasPrefix(model, "qwen-audio-") && strings.Contains(model, "-tts-"))
}

// EffectiveNodeStatus evaluates node liveliness taking stale heartbeats into account.
func EffectiveNodeStatus(node ComputeNode, now time.Time, staleAfter time.Duration) NodeStatus {
	if node.Status == NodeStatusOffline {
		return NodeStatusOffline
	}
	if staleAfter <= 0 {
		staleAfter = DefaultHeartbeatTimeout
	}
	if node.LastHeartbeatAt == nil || now.Sub(*node.LastHeartbeatAt) > staleAfter {
		return NodeStatusOffline
	}
	return node.Status
}

// SelectHealthyNode picks the least-loaded online compute node supporting requiredEngine.
func SelectHealthyNode(nodes []ComputeNode, requiredEngine string, now time.Time) (*ComputeNode, error) {
	var best *ComputeNode
	for i := range nodes {
		n := &nodes[i]
		if EffectiveNodeStatus(*n, now, DefaultHeartbeatTimeout) != NodeStatusOnline {
			continue
		}
		if n.ActiveLeases >= n.MaxSlots {
			continue
		}
		if requiredEngine != "" && !slices.Contains(n.SupportedEngines, requiredEngine) {
			continue
		}
		if best == nil || n.ActiveLeases < best.ActiveLeases {
			best = n
		}
	}
	if best == nil {
		return nil, ErrComputeNodeUnavailable("当前无可用且存在空闲槽位的在线 GPU 算力节点")
	}
	copyNode := *best
	return &copyNode, nil
}

// IsAvatarSlot reports whether the semantic slot controls restricted digital human capabilities.
func IsAvatarSlot(slotCode string) bool {
	s := strings.TrimSpace(slotCode)
	return strings.HasPrefix(s, "avatar.") || strings.HasPrefix(s, "avatar_")
}
