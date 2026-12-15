package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/assetapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/connectorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/douyinapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/einort"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

func directorImageGenerator(service *catalogapp.Service) func(context.Context, agentapp.RunExecutionSpec, string) (string, error) {
	return func(ctx context.Context, spec agentapp.RunExecutionSpec, args string) (string, error) {
		var req struct {
			Prompt        string   `json:"prompt"`
			AspectRatio   string   `json:"aspect_ratio"`
			Count         int      `json:"count"`
			ReferenceURLs []string `json:"reference_urls"`
		}
		if err := json.Unmarshal([]byte(args), &req); err != nil {
			return "", err
		}
		if req.Count == 0 {
			req.Count = 1
		}
		if req.Count < 1 || req.Count > 4 || strings.TrimSpace(req.Prompt) == "" {
			return "", catalog.ErrInvalidInput("prompt", "生图请求需要提示词，数量须为 1 至 4")
		}
		slotCode := "canvas.image_fast"
		var supportedRatios []string
		for _, candidate := range []string{"image.hero_render", "canvas.image_fast", "canvas.image_hq"} {
			if resolved, resErr := service.ResolveSlotExecution(ctx, candidate); resErr == nil && resolved != nil {
				slotCode = candidate
				supportedRatios = resolved.Capability.Spec.AspectRatios
				break
			}
		}
		ratio := strings.TrimSpace(req.AspectRatio)
		if len(supportedRatios) > 0 && (ratio == "" || !slices.Contains(supportedRatios, ratio)) {
			switch ratio {
			case "3:4":
				if slices.Contains(supportedRatios, "2:3") {
					ratio = "2:3"
				} else if slices.Contains(supportedRatios, "9:16") {
					ratio = "9:16"
				} else {
					ratio = supportedRatios[0]
				}
			case "4:3":
				if slices.Contains(supportedRatios, "3:2") {
					ratio = "3:2"
				} else if slices.Contains(supportedRatios, "16:9") {
					ratio = "16:9"
				} else {
					ratio = supportedRatios[0]
				}
			default:
				ratio = supportedRatios[0]
			}
		}
		refs := make([]string, 0, len(req.ReferenceURLs))
		for _, r := range req.ReferenceURLs {
			if trimmed := strings.TrimSpace(r); trimmed != "" {
				refs = append(refs, trimmed)
			}
		}
		task := catalogapp.SubmitTaskInput{
			WorkspaceID: spec.Run.WorkspaceID, SlotCode: slotCode,
			Params: catalog.TaskRequestParams{
				Prompt:              req.Prompt,
				AspectRatio:         ratio,
				ReferenceImageCount: len(refs),
			},
		}
		if len(refs) > 0 {
			task.Params.Extra = map[string]any{"reference_urls": refs}
		}
		ids := make([]string, 0, req.Count)
		for i := 0; i < req.Count; i++ {
			task.IdempotencyKey = fmt.Sprintf("director-image-%s-%d", spec.Run.ID, i)
			queued, _, err := service.SubmitTask(ctx, spec.Actor, task)
			if err != nil {
				if len(ids) == 0 {
					return "", err
				}
				result, _ := json.Marshal(map[string]any{"task_ids": ids, "error": err.Error()})
				return string(result), nil
			}
			ids = append(ids, queued.ID)
		}
		result, _ := json.Marshal(map[string]any{"task_ids": ids})
		return string(result), nil
	}
}

func directorDouyinTools(service *douyinapp.Service) func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error) {
	return func(ctx context.Context, spec agentapp.RunExecutionSpec, toolName, argsJSON string) (string, error) {
		if service == nil {
			return `{"error":"抖音 CLI 服务未启用"}`, nil
		}
		var args struct {
			Count  int    `json:"count"`
			ItemID string `json:"item_id"`
		}
		if strings.TrimSpace(argsJSON) != "" {
			_ = json.Unmarshal([]byte(argsJSON), &args)
		}
		var out any
		var err error
		switch toolName {
		case "douyin_auth_status":
			out, err = service.GetUserStatus(ctx, spec.Actor)
		case "douyin_list_videos":
			out, err = service.ListVideos(ctx, spec.Actor, args.Count, 0)
		case "douyin_list_favorites":
			out, err = service.ListFavorites(ctx, spec.Actor, args.Count, 0)
		case "douyin_extract_video_text":
			out, err = service.ExtractVideoText(ctx, spec.Actor, args.ItemID)
		default:
			return `{"error":"未知的抖音工具"}`, nil
		}
		if err != nil {
			raw, _ := json.Marshal(map[string]any{"error": err.Error()})
			return string(raw), nil
		}
		raw, _ := json.Marshal(out)
		return string(raw), nil
	}
}

func directorConnectorTools(service *connectorapp.Service) func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error) {
	return func(ctx context.Context, spec agentapp.RunExecutionSpec, toolName, argsJSON string) (string, error) {
		if service == nil {
			return `{"error":"连接器中心服务尚未启用"}`, nil
		}
		var args struct {
			Code  string `json:"code"`
			Kind  string `json:"kind"`
			Query string `json:"query"`
			Count int    `json:"count"`
			ID    string `json:"id"`
		}
		if strings.TrimSpace(argsJSON) != "" {
			_ = json.Unmarshal([]byte(argsJSON), &args)
		}
		var out any
		var err error
		switch toolName {
		case "connector_list_available":
			out, err = service.ListUserConnectors(ctx, spec.Actor)
		case "connector_search_resources":
			out, err = service.ListResources(ctx, spec.Actor, args.Code, connector.ResourceQuery{
				Kind:  args.Kind,
				Query: args.Query,
				Count: args.Count,
			})
		case "connector_read_resource":
			out, err = service.ReadResource(ctx, spec.Actor, args.Code, args.ID, args.Kind)
		default:
			return `{"error":"未知的连接器工具"}`, nil
		}
		if err != nil {
			raw, _ := json.Marshal(map[string]any{"error": err.Error()})
			return string(raw), nil
		}
		raw, _ := json.Marshal(out)
		return string(raw), nil
	}
}

func directorImageResolver(
	store blob.Store,
	assetSvc *assetapp.Service,
	catalogSvc *catalogapp.Service,
) einort.ImageResolver {
	return func(ctx context.Context, actor iam.SubjectContext, workspaceID, rawURL string) (string, string, error) {
		trimmed := strings.TrimSpace(rawURL)
		if trimmed == "" {
			return "", "", agentic.NewFieldError(400, "invalid_input", "图片地址不能为空", "images")
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "data:image/") {
			comma := strings.IndexByte(trimmed, ',')
			if comma < 0 {
				return "", "", agentic.NewFieldError(400, "invalid_input", "图片格式无效", "images")
			}
			meta := trimmed[len("data:"):comma]
			mt := strings.TrimSpace(strings.Split(meta, ";")[0])
			return trimmed, mt, nil
		}
		const mediaPrefix = "/api/v1/media/"
		if !strings.HasPrefix(trimmed, mediaPrefix) {
			if err := netguard.ValidateOutboundEndpoint(trimmed); err != nil {
				return "", "", agentic.NewFieldError(400, "invalid_input", "图片链接不受支持或存在安全风险", "images")
			}
			return trimmed, "", nil
		}
		if store == nil {
			return "", "", agentic.NewError(503, "storage_unavailable", "媒体存储尚未启用，无法读取上传图片")
		}
		key := strings.TrimPrefix(trimmed, mediaPrefix)
		if key != path.Clean(key) || strings.ContainsAny(key, "\\?#") {
			return "", "", agentic.NewFieldError(400, "invalid_input", "图片地址无效", "images")
		}
		parts := strings.Split(key, "/")
		switch {
		case len(parts) == 4 && parts[0] == "assets":
			if assetSvc == nil {
				return "", "", iam.NewError(403, "permission_denied", "无法校验该图片资产权限")
			}
			if err := assetSvc.AuthorizeMediaKey(ctx, actor, key); err != nil {
				return "", "", err
			}
		case len(parts) == 3 && parts[0] == "outputs":
			if !actor.Access.IsSuperAdmin && workspaceID != "" && parts[1] != workspaceID {
				return "", "", iam.NewError(403, "permission_denied", "无法读取跨工作区生成图片")
			}
			if catalogSvc == nil {
				return "", "", iam.NewError(403, "permission_denied", "无法校验该生成图片权限")
			}
			taskID := strings.TrimSuffix(parts[2], path.Ext(parts[2]))
			task, err := catalogSvc.GetTaskForWorkspace(ctx, actor, parts[1], taskID)
			if err != nil || task == nil || task.WorkspaceID != parts[1] || task.Status != catalog.TaskSucceeded ||
				(task.Result["storage_key"] != key && task.Result["media_url"] != trimmed) {
				return "", "", iam.NewError(403, "permission_denied", "无法使用该工作区生成图片")
			}
		default:
			return "", "", iam.NewError(403, "permission_denied", "无法读取该工作区图片")
		}

		reader, err := store.GetStream(ctx, key)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", "", agentic.NewFieldError(404, "not_found", "附带图片不存在或已被清理", "images")
			}
			return "", "", fmt.Errorf("read copilot image: %w", err)
		}
		defer reader.Close()
		const maxCopilotImageBytes = 16 << 20
		data, err := io.ReadAll(io.LimitReader(reader, maxCopilotImageBytes+1))
		if err != nil {
			return "", "", fmt.Errorf("read copilot image bytes: %w", err)
		}
		if len(data) == 0 {
			return "", "", agentic.NewFieldError(400, "invalid_input", "附带图片内容为空", "images")
		}
		if len(data) > maxCopilotImageBytes {
			return "", "", agentic.NewFieldError(400, "invalid_input", "单张对话图片不能超过 16 MiB", "images")
		}
		ct := http.DetectContentType(data)
		if !strings.HasPrefix(ct, "image/") {
			return "", "", agentic.NewFieldError(400, "invalid_input", "仅支持 PNG/JPEG/WebP/GIF 等图片格式", "images")
		}
		return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data), ct, nil
	}
}
