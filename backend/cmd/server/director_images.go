package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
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
		task := catalogapp.SubmitTaskInput{
			WorkspaceID: spec.Run.WorkspaceID, SlotCode: "canvas.image_fast",
			Params: catalog.TaskRequestParams{Prompt: req.Prompt, AspectRatio: req.AspectRatio},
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
