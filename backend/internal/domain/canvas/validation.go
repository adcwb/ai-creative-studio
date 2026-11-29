package canvas

import "strings"

func IsValidNodeType(nt NodeType) bool {
	switch nt {
	case NodePromptGenerator, NodeImageArtboard, NodePosterComposer, NodeComfyApp, NodeStickyNote:
		return true
	default:
		return false
	}
}

func IsValidEdgeKind(k EdgeKind) bool {
	switch k {
	case EdgeCharacterRef, EdgeStyleRef, EdgeCompositionRef, EdgeGeneratedFrom, EdgeComfyInput, EdgeReference:
		return true
	default:
		return false
	}
}

func ValidateBoardTitle(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" || len([]rune(v)) > 120 {
		return "", ErrInvalidInput("title", "画板名称不能为空且不超过 120 字")
	}
	return v, nil
}

func ValidateMultiModelRequest(req MultiModelGenerateRequest) error {
	if strings.TrimSpace(req.Prompt) == "" {
		return ErrInvalidInput("prompt", "生图提示词不能为空")
	}
	if len(req.Targets) < 1 || len(req.Targets) > 4 {
		return ErrInvalidInput("targets", "单次并发对比生图仅支持选择 1 至 4 个模型目标")
	}
	for _, tgt := range req.Targets {
		if strings.TrimSpace(tgt.SlotCode) == "" {
			return ErrInvalidInput("targets.slot_code", "每个并发模型目标都必须指定业务槽位编码")
		}
	}
	return nil
}

func ValidatePosterLayers(layers []PosterLayer) ([]PosterLayer, error) {
	if len(layers) > 64 {
		return nil, ErrInvalidInput("layers", "单张海报最多叠加 64 个无损图层")
	}
	out := make([]PosterLayer, 0, len(layers))
	for _, l := range layers {
		if strings.TrimSpace(l.ID) == "" {
			return nil, ErrInvalidInput("layers.id", "图层 ID 不能为空")
		}
		if l.Kind != "text" && l.Kind != "logo" && l.Kind != "shape" {
			return nil, ErrInvalidInput("layers.kind", "图层类型仅支持 text、logo 或 shape")
		}
		if l.Width <= 0 || l.Height <= 0 {
			return nil, ErrInvalidInput("layers.size", "图层宽高必须大于 0")
		}
		out = append(out, l)
	}
	return out, nil
}

// MergePosterLayersNonDestructive ensures original_asset_url is never erased or overwritten
// when updating editable text/Logo layers.
func MergePosterLayersNonDestructive(existingData map[string]any, layers []PosterLayer) map[string]any {
	next := map[string]any{}
	for k, v := range existingData {
		next[k] = v
	}
	next["layers"] = layers
	return next
}
