package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/connectorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/douyinapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
)

func directorImageGenerator(service *catalogapp.Service) func(context.Context, agentapp.RunExecutionSpec, string) (string, error) {
	return func(ctx context.Context, spec agentapp.RunExecutionSpec, args string) (string, error) {
		var req struct {
			Prompt      string `json:"prompt"`
			AspectRatio string `json:"aspect_ratio"`
			Count       int    `json:"count"`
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
		task := catalogapp.SubmitTaskInput{
			WorkspaceID: spec.Run.WorkspaceID, SlotCode: slotCode,
			Params: catalog.TaskRequestParams{Prompt: req.Prompt, AspectRatio: ratio},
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
