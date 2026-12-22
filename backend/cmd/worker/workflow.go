package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/einort"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
)

type workflowRunStore interface {
	GetWorkflowRun(ctx context.Context, id string) (*agentic.WorkflowRun, error)
	UpdateWorkflowRun(ctx context.Context, run agentic.WorkflowRun) error
}

type workflowEditorCreator interface {
	CreateProject(ctx context.Context, p editor.Project) (*editor.Project, error)
}

func workflowStepIndex(run *agentic.WorkflowRun, key string) int {
	for i := range run.Steps {
		if run.Steps[i].Key == key {
			return i
		}
	}
	return -1
}

func executeWorkflowRun(
	ctx context.Context,
	resolver slotExecutionResolver,
	httpClient *http.Client,
	blobStore blob.Store,
	wfStore workflowRunStore,
	edStore editorProjectStore,
	task *catalog.Task,
	extra map[string]any,
) (map[string]any, int, error) {
	started := time.Now()
	if wfStore == nil {
		return nil, 1, errors.New("workflow store 未配置，无法执行持久化工作流")
	}
	runID, _ := extra["workflow_run_id"].(string)
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, 1, errors.New("缺少 workflow_run_id")
	}
	run, err := wfStore.GetWorkflowRun(ctx, runID)
	if err != nil {
		return nil, 1, err
	}
	persist := func() {
		run.UpdatedAt = time.Now().UTC()
		_ = wfStore.UpdateWorkflowRun(context.WithoutCancel(ctx), *run)
	}
	if run.Result == nil {
		run.Result = map[string]any{}
	}
	run.Status = "running"
	run.ErrorMessage = ""
	persist()

	failStep := func(idx int, stepErr error) (map[string]any, int, error) {
		if idx >= 0 {
			run.Steps[idx].Status = "failed"
			run.Steps[idx].ErrorMessage = stepErr.Error()
		}
		now := time.Now().UTC()
		run.Status = "failed"
		run.ErrorMessage = stepErr.Error()
		run.CompletedAt = &now
		persist()
		return nil, int(time.Since(started).Milliseconds()), stepErr
	}

	copyText := strings.TrimSpace(run.Brief)
	imageURL := ""
	audioURL := ""
	audioDurMS := 5000

	// 1. Copywriting step
	if idx := workflowStepIndex(run, "copy"); idx >= 0 && run.Steps[idx].Enabled {
		run.Steps[idx].Status = "running"
		persist()
		prompt := fmt.Sprintf("请根据以下创意简报生成一段约 80-150 字、可直接用于短视频口播配音的中文文案（只输出正文，不要标题和解释）：\n%s", run.Brief)
		if execSlot, rErr := resolver.ResolveTaskExecution(ctx, "copilot.planner", nil); rErr == nil && execSlot != nil && strings.TrimSpace(execSlot.Provider.BaseURL) != "" {
			if enhanced, _, enhErr := einort.EnhanceImagePromptWithUsage(ctx, httpClient, execSlot, prompt); enhErr == nil && strings.TrimSpace(enhanced) != "" {
				copyText = strings.TrimSpace(enhanced)
			}
		}
		run.Steps[idx].Status = "succeeded"
		run.Steps[idx].Output = copyText
		run.Result["copy_text"] = copyText
		persist()
	}

	// 2. Main visual image step
	if idx := workflowStepIndex(run, "image"); idx >= 0 && run.Steps[idx].Enabled {
		run.Steps[idx].Status = "running"
		persist()
		if blobStore == nil {
			return failStep(idx, errors.New("对象存储未就绪，无法保存工作流生成图片"))
		}
		execSlot, rErr := resolver.ResolveTaskExecution(ctx, "canvas.image_generate", nil)
		if rErr != nil || execSlot == nil {
			return failStep(idx, errors.New("未绑定可用的文生图槽位 (canvas.image_generate)"))
		}
		imgReq := providers.ImageGenRequest{
			Prompt:      run.Brief,
			AspectRatio: run.AspectRatio,
		}
		imgRes, imgErr := providers.GenerateImage(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, imgReq)
		if imgErr != nil {
			return failStep(idx, fmt.Errorf("工作流图像生成失败: %w", imgErr))
		}
		persisted, persistErr := persistGeneratedImage(ctx, httpClient, blobStore, run.WorkspaceID, "wf_"+run.ID, imgRes.MediaURL)
		if persistErr != nil {
			return failStep(idx, persistErr)
		}
		imageURL = "/api/v1/media/" + persisted.Key
		run.Steps[idx].Status = "succeeded"
		run.Steps[idx].MediaURL = imageURL
		run.Result["image_url"] = imageURL
		persist()
	}

	// 3. Voice narration step
	if idx := workflowStepIndex(run, "audio"); idx >= 0 && run.Steps[idx].Enabled {
		run.Steps[idx].Status = "running"
		persist()
		if blobStore == nil {
			return failStep(idx, errors.New("对象存储未就绪，无法保存工作流生成音频"))
		}
		execSlot, rErr := resolver.ResolveTaskExecution(ctx, "audio.tts_clone", nil)
		if rErr != nil || execSlot == nil {
			return failStep(idx, errors.New("未绑定可用的配音槽位 (audio.tts_clone)"))
		}
		var ttsRes *providers.MediaGenResult
		var synthErr error
		if strings.HasPrefix(strings.ToLower(execSlot.Model.ModelCode), "qwen") && strings.Contains(strings.ToLower(execSlot.Model.ModelCode), "tts") {
			ttsRes, synthErr = providers.GenerateShotVoiceWithOptions(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, copyText, "", 1.0)
		} else {
			ttsRes, synthErr = providers.GenerateOpenAISpeech(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, copyText, "", 1.0)
		}
		if synthErr != nil || ttsRes == nil {
			if synthErr == nil {
				synthErr = errors.New("配音服务未返回音频")
			}
			return failStep(idx, fmt.Errorf("工作流配音合成失败: %w", synthErr))
		}
		persisted, persistErr := persistGeneratedMedia(ctx, httpClient, blobStore, run.WorkspaceID, "wf_"+run.ID, ttsRes.MediaURL, "audio")
		if persistErr != nil {
			return failStep(idx, persistErr)
		}
		audioURL = "/api/v1/media/" + persisted.Key
		if rc, gErr := blobStore.GetStream(ctx, persisted.Key); gErr == nil {
			rawAudio, _ := io.ReadAll(io.LimitReader(rc, 32<<20))
			_ = rc.Close()
			if dur := probeAudioDurationMS(ctx, rawAudio, filepath.Ext(persisted.Key)); dur > 500 {
				audioDurMS = dur
			}
		}
		run.Steps[idx].Status = "succeeded"
		run.Steps[idx].MediaURL = audioURL
		run.Result["audio_url"] = audioURL
		persist()
	}

	// 4. Create populated editor project
	if idx := workflowStepIndex(run, "editor"); idx >= 0 && run.Steps[idx].Enabled {
		run.Steps[idx].Status = "running"
		persist()
		creator, ok := edStore.(workflowEditorCreator)
		if !ok || creator == nil {
			return failStep(idx, errors.New("剪辑工程存储未就绪，无法创建成片工程"))
		}
		width, height := 1080, 1920
		if run.AspectRatio == "16:9" {
			width, height = 1920, 1080
		} else if run.AspectRatio == "1:1" {
			width, height = 1080, 1080
		}
		tracks := []editor.TimelineTrack{}
		if imageURL != "" {
			tracks = append(tracks, editor.TimelineTrack{
				ID:   "tr_video",
				Kind: editor.TrackVideo,
				Name: "主画面轨",
				Clips: []editor.TimelineClip{{
					ID:         "clip_img_1",
					Label:      run.Title,
					MediaURL:   imageURL,
					StartMS:    0,
					DurationMS: audioDurMS,
					TrimInMS:   0,
					TrimOutMS:  audioDurMS,
					Volume:     1,
				}},
			})
		}
		if audioURL != "" {
			tracks = append(tracks, editor.TimelineTrack{
				ID:   "tr_voice",
				Kind: editor.TrackVoice,
				Name: "旁白配音轨",
				Clips: []editor.TimelineClip{{
					ID:         "clip_vo_1",
					Label:      "工作流旁白",
					MediaURL:   audioURL,
					StartMS:    0,
					DurationMS: audioDurMS,
					TrimInMS:   0,
					TrimOutMS:  audioDurMS,
					Volume:     1,
				}},
			})
		}
		tracks = append(tracks, editor.TimelineTrack{
			ID:   "tr_sub",
			Kind: editor.TrackSubtitle,
			Name: "字幕轨",
			Clips: []editor.TimelineClip{{
				ID:         "clip_sub_1",
				Label:      "口播字幕",
				StartMS:    0,
				DurationMS: audioDurMS,
				TrimInMS:   0,
				TrimOutMS:  audioDurMS,
				Text:       copyText,
			}},
		})
		now := time.Now().UTC()
		projID := "ed_wf_" + strings.TrimPrefix(run.ID, "wfr_")
		if _, err := creator.CreateProject(ctx, editor.Project{
			ID:          projID,
			WorkspaceID: run.WorkspaceID,
			OwnerUserID: run.OwnerUserID,
			DeptID:      "dept_pending",
			Title:       "工作流 · " + run.Title,
			FPS:         25,
			Width:       width,
			Height:      height,
			Tracks:      tracks,
			Ducking:     editor.DefaultDucking(),
			CreatedAt:   now,
			UpdatedAt:   now,
		}); err != nil {
			return failStep(idx, fmt.Errorf("创建剪辑工程失败: %w", err))
		}
		run.Steps[idx].Status = "succeeded"
		run.Steps[idx].Output = projID
		run.Result["editor_project_id"] = projID
		persist()
	}

	now := time.Now().UTC()
	run.Status = "succeeded"
	run.CompletedAt = &now
	persist()
	return map[string]any{
		"workflow_run_id":   run.ID,
		"editor_project_id": run.Result["editor_project_id"],
		"image_url":         imageURL,
		"audio_url":         audioURL,
		"mode":              "workflow_execute_live",
	}, int(time.Since(started).Milliseconds()), nil
}
