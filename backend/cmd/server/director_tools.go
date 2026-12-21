package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/canvasapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/dramaapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/editorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
)

func marshalToolJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func directorDomainTools(
	canvasSvc *canvasapp.Service,
	dramaSvc *dramaapp.Service,
	editorSvc *editorapp.Service,
	catalogSvc *catalogapp.Service,
) func(context.Context, agentapp.RunExecutionSpec, string, string) (string, error) {
	return func(ctx context.Context, spec agentapp.RunExecutionSpec, toolName, argsJSON string) (string, error) {
		wsID := strings.TrimSpace(spec.Run.WorkspaceID)
		if wsID == "" {
			wsID = "ws_default"
		}
		var args map[string]any
		if strings.TrimSpace(argsJSON) != "" {
			_ = json.Unmarshal([]byte(argsJSON), &args)
		}

		switch toolName {
		case "inspect_canvas_layers":
			if canvasSvc == nil {
				return "", fmt.Errorf("画布服务尚未就绪")
			}
			boards, err := canvasSvc.ListBoards(ctx, spec.Actor, wsID)
			if err != nil {
				return "", err
			}
			summaries := make([]map[string]any, 0, len(boards))
			for _, b := range boards {
				if len(summaries) >= 10 {
					break
				}
				entry := map[string]any{
					"id":    b.ID,
					"title": b.Title,
				}
				if snap, sErr := canvasSvc.GetBoardSnapshot(ctx, spec.Actor, b.ID); sErr == nil && snap != nil {
					nodeTypes := map[string]int{}
					missingURLs := 0
					for _, n := range snap.Nodes {
						nodeTypes[string(n.NodeType)]++
						if n.NodeType == "image_artboard" {
							u, _ := n.Data["media_url"].(string)
							if strings.TrimSpace(u) == "" {
								missingURLs++
							}
						}
					}
					entry["node_count"] = len(snap.Nodes)
					entry["edge_count"] = len(snap.Edges)
					entry["node_types"] = nodeTypes
					entry["missing_media_nodes"] = missingURLs
				}
				summaries = append(summaries, entry)
			}
			return marshalToolJSON(map[string]any{
				"workspace_id": wsID,
				"board_count":  len(boards),
				"boards":       summaries,
			})

		case "read_story_bible":
			if dramaSvc == nil {
				return "", fmt.Errorf("漫剧服务尚未就绪")
			}
			seriesList, err := dramaSvc.ListSeries(ctx, spec.Actor, wsID)
			if err != nil {
				return "", err
			}
			summaries := make([]map[string]any, 0, len(seriesList))
			for _, ser := range seriesList {
				if len(summaries) >= 10 {
					break
				}
				entry := map[string]any{
					"id":            ser.ID,
					"title":         ser.Title,
					"world_setting": ser.WorldSetting,
					"style_guide":   ser.StyleGuide,
				}
				if detail, dErr := dramaSvc.GetSeriesDetail(ctx, spec.Actor, ser.ID); dErr == nil && detail != nil {
					assetsSummary := make([]map[string]any, 0, len(detail.Assets))
					for _, a := range detail.Assets {
						if len(assetsSummary) >= 20 {
							break
						}
						assetsSummary = append(assetsSummary, map[string]any{
							"id":             a.ID,
							"kind":           a.Kind,
							"name":           a.Name,
							"locked_version": a.LockedVer,
							"voice_id":       a.VoiceID,
						})
					}
					entry["asset_count"] = len(detail.Assets)
					entry["assets"] = assetsSummary
					entry["episode_count"] = len(detail.Episodes)
					totalShots := 0
					for _, ep := range detail.Episodes {
						if shots, shErr := dramaSvc.ListShots(ctx, spec.Actor, ep.ID); shErr == nil {
							totalShots += len(shots)
						}
					}
					entry["total_shots"] = totalShots
				}
				summaries = append(summaries, entry)
			}
			return marshalToolJSON(map[string]any{
				"workspace_id": wsID,
				"series_count": len(seriesList),
				"series":       summaries,
			})

		case "query_compute_nodes":
			if catalogSvc == nil {
				return "", fmt.Errorf("模型与算力目录服务尚未就绪")
			}
			nodes, nErr := catalogSvc.ListComputeNodes(ctx, spec.Actor)
			nodeSummaries := make([]map[string]any, 0, len(nodes))
			if nErr == nil {
				for _, n := range nodes {
					nodeSummaries = append(nodeSummaries, map[string]any{
						"id":                n.ID,
						"node_code":         n.NodeCode,
						"display_name":      n.DisplayName,
						"node_type":         n.NodeType,
						"status":            n.Status,
						"supported_engines": n.SupportedEngines,
						"max_slots":         n.MaxSlots,
						"active_leases":     n.ActiveLeases,
					})
				}
			}
			slots, sErr := catalogSvc.ListSlotBindings(ctx, spec.Actor, false)
			slotSummaries := make([]map[string]any, 0, len(slots))
			if sErr == nil {
				for _, sl := range slots {
					slotSummaries = append(slotSummaries, map[string]any{
						"slot_code":       sl.Binding.SlotCode,
						"display_name":    sl.Binding.DisplayName,
						"modality":        sl.Binding.Modality,
						"async_supported": sl.AsyncSupported,
						"model_code":      sl.ModelCode,
					})
				}
			}
			return marshalToolJSON(map[string]any{
				"node_count": len(nodeSummaries),
				"nodes":      nodeSummaries,
				"node_error": errString(nErr),
				"slots":      slotSummaries,
			})

		case "list_failed_tasks":
			if catalogSvc == nil {
				return "", fmt.Errorf("任务服务尚未就绪")
			}
			failed, fErr := catalogSvc.ListTasks(ctx, spec.Actor, false, wsID, "failed", 20)
			if fErr != nil {
				return "", fErr
			}
			cancelled, _ := catalogSvc.ListTasks(ctx, spec.Actor, false, wsID, "cancelled", 10)
			items := make([]map[string]any, 0, len(failed)+len(cancelled))
			for _, t := range append(failed, cancelled...) {
				items = append(items, map[string]any{
					"id":            t.ID,
					"slot_code":     t.SlotCode,
					"status":        t.Status,
					"error_code":    t.ErrorCode,
					"error_message": t.ErrorMessage,
					"attempt":       t.Attempt,
					"max_attempts":  t.MaxAttempts,
				})
			}
			return marshalToolJSON(map[string]any{
				"workspace_id": wsID,
				"count":        len(items),
				"tasks":        items,
			})

		case "get_editor_project":
			if editorSvc == nil {
				return "", fmt.Errorf("剪辑服务尚未就绪")
			}
			projectID, _ := args["project_id"].(string)
			projectID = strings.TrimSpace(projectID)
			var projects []editor.Project
			if projectID != "" {
				p, err := editorSvc.GetProject(ctx, spec.Actor, projectID)
				if err != nil {
					return "", err
				}
				if p != nil {
					projects = append(projects, *p)
				}
			} else {
				list, err := editorSvc.ListProjects(ctx, spec.Actor, wsID)
				if err != nil {
					return "", err
				}
				projects = list
			}
			summaries := make([]map[string]any, 0, len(projects))
			for _, p := range projects {
				if len(summaries) >= 10 {
					break
				}
				trackCounts := map[string]int{}
				missingMedia := 0
				hasSubtitles := false
				for _, tr := range p.Tracks {
					trackCounts[string(tr.Kind)] += len(tr.Clips)
					for _, c := range tr.Clips {
						if tr.Kind == editor.TrackSubtitle {
							if strings.TrimSpace(c.Text) != "" {
								hasSubtitles = true
							}
						} else if strings.TrimSpace(c.MediaURL) == "" {
							missingMedia++
						}
					}
				}
				summaries = append(summaries, map[string]any{
					"id":                  p.ID,
					"title":               p.Title,
					"width":               p.Width,
					"height":              p.Height,
					"fps":                 p.FPS,
					"duration_ms":         editor.ComputeTotalDurationMS(p),
					"track_count":         len(p.Tracks),
					"clip_counts_by_kind": trackCounts,
					"missing_media_clips": missingMedia,
					"has_subtitles":       hasSubtitles,
					"last_render_task_id": p.LastRenderTaskID,
					"last_render_url":     p.LastRenderURL,
				})
			}
			return marshalToolJSON(map[string]any{
				"workspace_id":  wsID,
				"project_count": len(projects),
				"projects":      summaries,
			})

		case "retry_failed_task":
			if catalogSvc == nil {
				return "", fmt.Errorf("任务服务尚未就绪")
			}
			taskID, _ := args["task_id"].(string)
			taskID = strings.TrimSpace(taskID)
			if taskID == "" {
				return "", fmt.Errorf("请提供需要重试的 task_id")
			}
			requeued, err := catalogSvc.RetryTask(ctx, spec.Actor, taskID)
			if err != nil {
				return "", err
			}
			return marshalToolJSON(map[string]any{
				"status":    "requeued",
				"task_id":   requeued.ID,
				"slot_code": requeued.SlotCode,
				"attempt":   requeued.Attempt,
			})

		case "batch_update_storyboard":
			if dramaSvc == nil {
				return "", fmt.Errorf("漫剧服务尚未就绪")
			}
			var in struct {
				EpisodeID  string `json:"episode_id"`
				ShotID     string `json:"shot_id"`
				SequenceNo int    `json:"sequence_no"`
				Title      string `json:"title"`
			}
			if err := json.Unmarshal([]byte(argsJSON), &in); err != nil || strings.TrimSpace(in.EpisodeID) == "" || strings.TrimSpace(in.Title) == "" {
				return "", fmt.Errorf("请提供有效的 episode_id 与 title")
			}
			if in.SequenceNo <= 0 {
				in.SequenceNo = 1
			}
			updated, err := dramaSvc.UpsertShot(ctx, spec.Actor, strings.TrimSpace(in.EpisodeID), dramaapp.UpsertShotInput{
				ID:         strings.TrimSpace(in.ShotID),
				SequenceNo: in.SequenceNo,
				Title:      strings.TrimSpace(in.Title),
			})
			if err != nil {
				return "", err
			}
			return marshalToolJSON(map[string]any{
				"status":      "updated",
				"shot_id":     updated.ID,
				"sequence_no": updated.SequenceNo,
				"title":       updated.Title,
			})

		case "trigger_editor_render":
			if editorSvc == nil {
				return "", fmt.Errorf("剪辑服务尚未就绪")
			}
			projectID, _ := args["project_id"].(string)
			projectID = strings.TrimSpace(projectID)
			if projectID == "" {
				return "", fmt.Errorf("请提供需要渲染的 project_id")
			}
			subtitles, _ := args["subtitles"].(string)
			taskID, _, err := editorSvc.TriggerRenderMP4(ctx, spec.Actor, projectID, strings.TrimSpace(subtitles))
			if err != nil {
				return "", err
			}
			return marshalToolJSON(map[string]any{
				"status":     "queued",
				"task_id":    taskID,
				"project_id": projectID,
			})

		default:
			return "", fmt.Errorf("不支持的业务工具: %s", toolName)
		}
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
