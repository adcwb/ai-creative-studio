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
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/drama"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func marshalToolJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func summarizeShotKindStatus(sh drama.Shot, kind string) string {
	hasRunning := false
	hasFailed := false
	for _, c := range sh.Candidates {
		if c.Kind != kind {
			continue
		}
		if c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
			return "ready"
		}
		if c.Status == "queued" || c.Status == "running" {
			hasRunning = true
		} else if c.Status == "failed" {
			hasFailed = true
		}
	}
	if hasRunning {
		return "running"
	}
	if hasFailed {
		return "failed"
	}
	return "missing"
}

func summarizeShot(sh drama.Shot) map[string]any {
	lastFrameURL := ""
	for i := len(sh.Candidates) - 1; i >= 0; i-- {
		c := sh.Candidates[i]
		if c.Kind == "video" && c.Status == "succeeded" && strings.TrimSpace(c.LastFrameURL) != "" {
			lastFrameURL = strings.TrimSpace(c.LastFrameURL)
			break
		}
	}
	out := map[string]any{
		"id":                    sh.ID,
		"sequence_no":           sh.SequenceNo,
		"title":                 sh.Title,
		"status":                sh.Status,
		"image_status":          summarizeShotKindStatus(sh, "image"),
		"audio_status":          summarizeShotKindStatus(sh, "audio"),
		"video_status":          summarizeShotKindStatus(sh, "video"),
		"selected_candidate_id": sh.SelectedCandidateID,
		"has_dialogue":          strings.TrimSpace(sh.TenElements.Dialogue) != "",
	}
	if lastFrameURL != "" {
		out["last_frame_url"] = lastFrameURL
	}
	return out
}

func clipText(s string, maxRunes int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	return string(runes[:maxRunes]) + "…"
}

func findMatchingSeries(seriesList []drama.Series, seriesID, seriesTitle string) *drama.Series {
	id := strings.TrimSpace(seriesID)
	if id != "" {
		for i := range seriesList {
			if seriesList[i].ID == id {
				return &seriesList[i]
			}
		}
	}
	title := strings.ToLower(strings.TrimSpace(seriesTitle))
	if title == "" {
		return nil
	}
	for i := range seriesList {
		if strings.ToLower(strings.TrimSpace(seriesList[i].Title)) == title {
			return &seriesList[i]
		}
	}
	for i := range seriesList {
		cur := strings.ToLower(strings.TrimSpace(seriesList[i].Title))
		if cur != "" && (strings.Contains(cur, title) || strings.Contains(title, cur)) {
			return &seriesList[i]
		}
	}
	return nil
}

func resolveDramaTargetEpisode(
	ctx context.Context,
	dramaSvc *dramaapp.Service,
	actor iam.SubjectContext,
	wsID, seriesID, seriesTitle, episodeID string,
) (*drama.Series, *drama.Episode, error) {
	seriesList, err := dramaSvc.ListSeries(ctx, actor, wsID)
	if err != nil {
		return nil, nil, err
	}
	epID := strings.TrimSpace(episodeID)
	if epID != "" {
		for i := range seriesList {
			detail, dErr := dramaSvc.GetSeriesDetail(ctx, actor, seriesList[i].ID)
			if dErr != nil || detail == nil {
				continue
			}
			for j := range detail.Episodes {
				if detail.Episodes[j].ID == epID {
					ser := detail.Series
					ep := detail.Episodes[j]
					return &ser, &ep, nil
				}
			}
		}
		return nil, nil, fmt.Errorf("未找到分集 %s", epID)
	}
	ser := findMatchingSeries(seriesList, seriesID, seriesTitle)
	if ser == nil && len(seriesList) > 0 && strings.TrimSpace(seriesID) == "" && strings.TrimSpace(seriesTitle) == "" {
		ser = &seriesList[0]
	}
	if ser == nil {
		return nil, nil, fmt.Errorf("未找到匹配的漫剧系列（请先调用 read_story_bible 核对 series_id）")
	}
	detail, err := dramaSvc.GetSeriesDetail(ctx, actor, ser.ID)
	if err != nil {
		return nil, nil, err
	}
	if len(detail.Episodes) == 0 {
		return &detail.Series, nil, fmt.Errorf("剧集《%s》尚无分集", detail.Series.Title)
	}
	latest := detail.Episodes[0]
	for _, ep := range detail.Episodes[1:] {
		if ep.EpisodeNumber >= latest.EpisodeNumber {
			latest = ep
		}
	}
	return &detail.Series, &latest, nil
}

func normalizeMediaKinds(raw any, fallback []string) []string {
	if raw == nil {
		return fallback
	}
	arr, ok := raw.([]any)
	if !ok {
		return fallback
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(s))
		if (k == "image" || k == "audio" || k == "video") && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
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
						if len(assetsSummary) >= 24 {
							break
						}
						assetsSummary = append(assetsSummary, map[string]any{
							"id":             a.ID,
							"kind":           a.Kind,
							"name":           a.Name,
							"description":    clipText(a.Description, 140),
							"locked_version": a.LockedVer,
							"voice_id":       a.VoiceID,
							"ref_image_urls": a.RefImageURLs,
						})
					}
					episodesSummary := make([]map[string]any, 0, len(detail.Episodes))
					totalShots := 0
					for _, ep := range detail.Episodes {
						shots, _ := dramaSvc.ListShots(ctx, spec.Actor, ep.ID)
						totalShots += len(shots)
						shotItems := make([]map[string]any, 0, len(shots))
						for _, sh := range shots {
							shotItems = append(shotItems, summarizeShot(sh))
						}
						episodesSummary = append(episodesSummary, map[string]any{
							"id":             ep.ID,
							"episode_number": ep.EpisodeNumber,
							"title":          ep.Title,
							"script_excerpt": clipText(ep.ScriptText, 240),
							"shot_count":     len(shots),
							"shots":          shotItems,
						})
					}
					entry["asset_count"] = len(detail.Assets)
					entry["assets"] = assetsSummary
					entry["episode_count"] = len(detail.Episodes)
					entry["episodes"] = episodesSummary
					entry["total_shots"] = totalShots
				}
				summaries = append(summaries, entry)
			}
			return marshalToolJSON(map[string]any{
				"workspace_id": wsID,
				"series_count": len(seriesList),
				"series":       summaries,
			})

		case "studio_create_drama":
			if dramaSvc == nil {
				return "", fmt.Errorf("漫剧服务尚未就绪")
			}
			var in struct {
				SeriesID          string   `json:"series_id"`
				SeriesTitle       string   `json:"series_title"`
				EpisodeNumber     int      `json:"episode_number"`
				EpisodeTitle      string   `json:"episode_title"`
				SceneIdea         string   `json:"scene_idea"`
				Genre             string   `json:"genre"`
				TargetShots       int      `json:"target_shots"`
				AutoSubmit        *bool    `json:"auto_submit"`
				AutoGenerateKinds []string `json:"auto_generate_kinds"`
			}
			if strings.TrimSpace(argsJSON) != "" {
				_ = json.Unmarshal([]byte(argsJSON), &in)
			}
			idea := strings.TrimSpace(in.SceneIdea)
			if idea == "" {
				return "", fmt.Errorf("请提供 scene_idea（剧情大纲或本集创意）")
			}
			seriesList, err := dramaSvc.ListSeries(ctx, spec.Actor, wsID)
			if err != nil {
				return "", err
			}
			targetSeries := findMatchingSeries(seriesList, in.SeriesID, in.SeriesTitle)
			createdNewSeries := false
			if targetSeries == nil {
				title := strings.TrimSpace(in.SeriesTitle)
				if title == "" {
					title = clipText(idea, 16)
				}
				created, cErr := dramaSvc.CreateSeries(ctx, spec.Actor, dramaapp.CreateSeriesInput{
					WorkspaceID: wsID,
					Title:       title,
				})
				if cErr != nil {
					return "", cErr
				}
				targetSeries = created
				createdNewSeries = true
			}
			autoSubmit := true
			if in.AutoSubmit != nil {
				autoSubmit = *in.AutoSubmit
			}
			targetShots := in.TargetShots
			if targetShots <= 0 {
				targetShots = 4
			}
			if targetShots > 12 {
				targetShots = 12
			}
			genRes, err := dramaSvc.GenerateEpisodeFromScene(ctx, spec.Actor, targetSeries.ID, dramaapp.GenerateFromSceneInput{
				EpisodeNumber:  in.EpisodeNumber,
				EpisodeTitle:   strings.TrimSpace(in.EpisodeTitle),
				SceneIdea:      idea,
				Genre:          strings.TrimSpace(in.Genre),
				TargetShots:    targetShots,
				AutoStoryboard: true,
			})
			if err != nil {
				return "", err
			}
			var kinds []string
			if autoSubmit {
				if _, exists := args["auto_generate_kinds"]; exists {
					kinds = normalizeMediaKinds(args["auto_generate_kinds"], nil)
				} else {
					kinds = []string{"image", "audio"}
				}
			}
			batchResults := map[string]any{}
			if len(kinds) > 0 {
				_, _ = dramaSvc.RepairEpisodeContinuity(ctx, spec.Actor, genRes.Episode.ID, dramaapp.RepairContinuityInput{})
				for _, kind := range kinds {
					bRes, bErr := dramaSvc.BatchGenerateEpisode(ctx, spec.Actor, genRes.Episode.ID, dramaapp.BatchGenerateInput{Kind: kind})
					if bErr != nil {
						batchResults[kind] = map[string]any{"error": bErr.Error()}
					} else {
						batchResults[kind] = bRes
					}
				}
			}
			refreshedShots, _ := dramaSvc.ListShots(ctx, spec.Actor, genRes.Episode.ID)
			shotSummaries := make([]map[string]any, 0, len(refreshedShots))
			for _, sh := range refreshedShots {
				shotSummaries = append(shotSummaries, summarizeShot(sh))
			}
			route := fmt.Sprintf("/studio/drama?series=%s&episode=%s", targetSeries.ID, genRes.Episode.ID)
			label := "AI 导演已生成续集分镜"
			if len(kinds) > 0 {
				label = "AI 导演已生成续集分镜并提交素材任务"
			}
			return marshalToolJSON(map[string]any{
				"status":             "created",
				"created_new_series": createdNewSeries,
				"series_id":          targetSeries.ID,
				"series_title":       targetSeries.Title,
				"episode_id":         genRes.Episode.ID,
				"episode_number":     genRes.Episode.EpisodeNumber,
				"episode_title":      genRes.Episode.Title,
				"shot_count":         len(shotSummaries),
				"shots":              shotSummaries,
				"batch_results":      batchResults,
				"engine_source":      genRes.EngineSource,
				"ui_action": map[string]any{
					"kind":  "create_drama",
					"route": route,
					"label": label,
					"params": map[string]any{
						"series_id":        targetSeries.ID,
						"episode_id":       genRes.Episode.ID,
						"already_executed": true,
					},
				},
			})

		case "studio_drama_batch_generate":
			if dramaSvc == nil {
				return "", fmt.Errorf("漫剧服务尚未就绪")
			}
			var in struct {
				SeriesID    string `json:"series_id"`
				SeriesTitle string `json:"series_title"`
				EpisodeID   string `json:"episode_id"`
			}
			if strings.TrimSpace(argsJSON) != "" {
				_ = json.Unmarshal([]byte(argsJSON), &in)
			}
			ser, ep, err := resolveDramaTargetEpisode(ctx, dramaSvc, spec.Actor, wsID, in.SeriesID, in.SeriesTitle, in.EpisodeID)
			if err != nil {
				return "", err
			}
			kinds := normalizeMediaKinds(args["kinds"], []string{"image"})
			if len(kinds) == 0 {
				kinds = []string{"image"}
			}
			_, _ = dramaSvc.RepairEpisodeContinuity(ctx, spec.Actor, ep.ID, dramaapp.RepairContinuityInput{})
			resultsByKind := map[string]any{}
			for _, kind := range kinds {
				bRes, bErr := dramaSvc.BatchGenerateEpisode(ctx, spec.Actor, ep.ID, dramaapp.BatchGenerateInput{Kind: kind})
				if bErr != nil {
					resultsByKind[kind] = map[string]any{"error": bErr.Error()}
				} else {
					resultsByKind[kind] = bRes
				}
			}
			refreshedShots, _ := dramaSvc.ListShots(ctx, spec.Actor, ep.ID)
			shotSummaries := make([]map[string]any, 0, len(refreshedShots))
			for _, sh := range refreshedShots {
				shotSummaries = append(shotSummaries, summarizeShot(sh))
			}
			route := fmt.Sprintf("/studio/drama?series=%s&episode=%s", ser.ID, ep.ID)
			return marshalToolJSON(map[string]any{
				"status":          "queued",
				"series_id":       ser.ID,
				"series_title":    ser.Title,
				"episode_id":      ep.ID,
				"episode_title":   ep.Title,
				"results_by_kind": resultsByKind,
				"shots":           shotSummaries,
				"ui_action": map[string]any{
					"kind":  "create_drama",
					"route": route,
					"label": "AI 导演已批量提交分镜素材任务",
					"params": map[string]any{
						"series_id":        ser.ID,
						"episode_id":       ep.ID,
						"already_executed": true,
					},
				},
			})

		case "studio_drama_push_editor":
			if dramaSvc == nil {
				return "", fmt.Errorf("漫剧服务尚未就绪")
			}
			var in struct {
				SeriesID        string `json:"series_id"`
				SeriesTitle     string `json:"series_title"`
				EpisodeID       string `json:"episode_id"`
				EditorProjectID string `json:"editor_project_id"`
				AutoRender      bool   `json:"auto_render"`
				Subtitles       string `json:"subtitles"`
			}
			if strings.TrimSpace(argsJSON) != "" {
				_ = json.Unmarshal([]byte(argsJSON), &in)
			}
			ser, ep, err := resolveDramaTargetEpisode(ctx, dramaSvc, spec.Actor, wsID, in.SeriesID, in.SeriesTitle, in.EpisodeID)
			if err != nil {
				return "", err
			}
			shots, err := dramaSvc.ListShots(ctx, spec.Actor, ep.ID)
			if err != nil {
				return "", err
			}
			// Auto-select latest succeeded video (or image) candidate for any shot without a selection.
			for _, sh := range shots {
				if strings.TrimSpace(sh.SelectedCandidateID) != "" {
					continue
				}
				pickID := ""
				for i := len(sh.Candidates) - 1; i >= 0; i-- {
					c := sh.Candidates[i]
					if c.Kind == "video" && c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
						pickID = c.ID
						break
					}
				}
				if pickID == "" {
					for i := len(sh.Candidates) - 1; i >= 0; i-- {
						c := sh.Candidates[i]
						if c.Kind == "image" && c.Status == "succeeded" && strings.TrimSpace(c.MediaURL) != "" {
							pickID = c.ID
							break
						}
					}
				}
				if pickID != "" {
					_, _ = dramaSvc.SelectShotCandidate(ctx, spec.Actor, ep.ID, sh.ID, pickID)
				}
			}
			_, _ = dramaSvc.RepairEpisodeContinuity(ctx, spec.Actor, ep.ID, dramaapp.RepairContinuityInput{})
			projID, clipsCount, err := dramaSvc.PushEpisodeToEditorProject(ctx, spec.Actor, ep.ID, strings.TrimSpace(in.EditorProjectID))
			if err != nil {
				return "", err
			}
			renderTaskID := ""
			renderErrMsg := ""
			if in.AutoRender && editorSvc != nil {
				subs := strings.TrimSpace(in.Subtitles)
				if subs == "" {
					subs = "burn"
				}
				if tid, _, rErr := editorSvc.TriggerRenderMP4(ctx, spec.Actor, projID, subs); rErr != nil {
					renderErrMsg = rErr.Error()
				} else {
					renderTaskID = tid
				}
			}
			route := "/studio/editor?project=" + projID
			label := "AI 导演已装配剪辑工程并打开剪辑台"
			if renderTaskID != "" {
				label = "AI 导演已装配剪辑工程并提交 MP4 渲染"
			}
			readyVideoCount := 0
			readyImageCount := 0
			readyAudioCount := 0
			for _, sh := range shots {
				if summarizeShotKindStatus(sh, "video") == "ready" {
					readyVideoCount++
				}
				if summarizeShotKindStatus(sh, "image") == "ready" {
					readyImageCount++
				}
				if summarizeShotKindStatus(sh, "audio") == "ready" {
					readyAudioCount++
				}
			}
			totalShots := len(shots)
			return marshalToolJSON(map[string]any{
				"status":              "pushed",
				"series_id":           ser.ID,
				"series_title":        ser.Title,
				"episode_id":          ep.ID,
				"episode_title":       ep.Title,
				"editor_project_id":   projID,
				"clips_count":         clipsCount,
				"total_shots":         totalShots,
				"ready_video_count":   readyVideoCount,
				"ready_image_count":   readyImageCount,
				"ready_audio_count":   readyAudioCount,
				"missing_video_count": max(0, totalShots-readyVideoCount),
				"missing_audio_count": max(0, totalShots-readyAudioCount),
				"render_task_id":      renderTaskID,
				"render_error":        renderErrMsg,
				"ui_action": map[string]any{
					"kind":  "editor_action",
					"route": route,
					"label": label,
					"params": map[string]any{
						"action":     "open",
						"project_id": projID,
					},
				},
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
