package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

type speechResult struct {
	Mode        string                    `json:"mode"`
	Segments    []audio.TranscriptSegment `json:"segments"`
	Mime        string                    `json:"mime_type"`
	AudioBase64 string                    `json:"audio_base64"`
}

func speechSource(ctx context.Context, client *http.Client, store blob.Store, source string) (string, error) {
	key, local := strings.CutPrefix(source, "/api/v1/media/")
	var stream io.ReadCloser
	if local {
		if store == nil || (!strings.HasPrefix(key, "assets/") && !strings.HasPrefix(key, "outputs/")) || strings.Contains(key, "..") {
			return "", errors.New("无法读取音视频素材")
		}
		body, err := store.GetStream(ctx, key)
		if err != nil {
			return "", err
		}
		stream = body
	} else {
		if err := netguard.ValidateOutboundEndpoint(source); err != nil {
			return "", errors.New("无效的音视频来源")
		}
		req, err := http.NewRequestWithContext(ctx, "GET", source, nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return "", fmt.Errorf("无法获取音视频素材 HTTP %d", resp.StatusCode)
		}
		stream = resp.Body
	}
	defer stream.Close()
	const maxSize = 64 << 20
	data, err := io.ReadAll(io.LimitReader(stream, maxSize+1))
	if err != nil {
		return "", err
	}
	if len(data) == 0 || len(data) > maxSize {
		return "", errors.New("音视频素材为空或超过 64 MiB")
	}
	return "data:" + http.DetectContentType(data) + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// Use the assigned node when present. Provider credentials never travel to a different node.
func inferSpeech(ctx context.Context, resolver slotExecutionResolver, client *http.Client, task *catalog.Task, engine string, payload map[string]any) (*speechResult, error) {
	var base, key string
	if task.NodeID != nil {
		nodes, ok := resolver.(interface {
			InferenceEndpoint(context.Context, string) (string, error)
		})
		if !ok {
			return nil, errors.New("无法解析语音节点")
		}
		u, err := nodes.InferenceEndpoint(ctx, *task.NodeID)
		if err != nil {
			return nil, err
		}
		base = u
	} else {
		slot, err := resolver.ResolveTaskExecution(ctx, task.SlotCode, task.CapabilityID)
		if err != nil {
			return nil, err
		}
		if slot == nil {
			return nil, errors.New("语音推理服务未配置")
		}
		base, key = slot.Provider.BaseURL, slot.APIKey
	}
	target := strings.TrimSuffix(strings.TrimRight(base, "/"), "/v1") + "/v1/tasks/dispatch"
	if err := netguard.ValidateOutboundEndpoint(target); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(map[string]any{"engine": engine, "payload": payload})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", target, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("语音推理失败 HTTP %d，检查语音服务与模型配置", resp.StatusCode)
	}
	var out speechResult
	if err = json.NewDecoder(io.LimitReader(resp.Body, 96<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if out.Mode != "live" && out.Mode != engine+"_live" && !(engine == "cosyvoice_2" && out.Mode == "cosyvoice_live") {
		return nil, errors.New("语音节点未返回真实推理结果")
	}
	return &out, nil
}

func readSpeechRawBytes(ctx context.Context, client *http.Client, store blob.Store, source string) ([]byte, string, error) {
	key, local := strings.CutPrefix(source, "/api/v1/media/")
	var stream io.ReadCloser
	filename := "audio.mp3"
	if local {
		if store == nil || (!strings.HasPrefix(key, "assets/") && !strings.HasPrefix(key, "outputs/")) || strings.Contains(key, "..") {
			return nil, "", errors.New("无法读取音视频素材")
		}
		if ext := path.Ext(key); ext != "" {
			filename = "audio" + ext
		}
		body, err := store.GetStream(ctx, key)
		if err != nil {
			return nil, "", err
		}
		stream = body
	} else {
		if err := netguard.ValidateOutboundEndpoint(source); err != nil {
			return nil, "", errors.New("无效的音视频来源")
		}
		if client == nil {
			client = http.DefaultClient
		}
		req, err := http.NewRequestWithContext(ctx, "GET", source, nil)
		if err != nil {
			return nil, "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, "", fmt.Errorf("无法获取音视频素材 HTTP %d", resp.StatusCode)
		}
		stream = resp.Body
	}
	defer stream.Close()
	const maxSize = 64 << 20
	data, err := io.ReadAll(io.LimitReader(stream, maxSize+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 || len(data) > maxSize {
		return nil, "", errors.New("音视频素材为空或超过 64 MiB")
	}
	return data, filename, nil
}

func resolveFallbackSlot(ctx context.Context, resolver slotExecutionResolver, slotCode, failedCapID string) *catalogapp.ResolvedSlotExecution {
	fb, ok := resolver.(interface {
		ResolveSlotFallback(context.Context, string) (*catalogapp.ResolvedSlotExecution, error)
	})
	if !ok {
		return nil
	}
	slot, err := fb.ResolveSlotFallback(ctx, slotCode)
	if err != nil || slot == nil || slot.Capability.ID == failedCapID {
		return nil
	}
	if slot.Provider.HasCredential && strings.TrimSpace(slot.APIKey) == "" {
		return nil
	}
	if strings.TrimSpace(slot.Provider.BaseURL) == "" {
		return nil
	}
	return slot
}

func executeComfyUIWorkflowTask(
	ctx context.Context,
	resolver slotExecutionResolver,
	httpClient *http.Client,
	blobStore blob.Store,
	blobBackend string,
	task *catalog.Task,
	extra map[string]any,
) (map[string]any, int, error) {
	started := time.Now()
	if resolver == nil {
		return nil, 1, errors.New("ComfyUI 执行器未配置模型解析服务")
	}
	execSlot, err := resolver.ResolveTaskExecution(ctx, task.SlotCode, task.CapabilityID)
	if err != nil || execSlot == nil {
		// Try fallback to canvas.image_gen when canvas.comfy_workflow slot is unbound.
		execSlot, err = resolver.ResolveTaskExecution(ctx, "canvas.image_gen", nil)
	}
	if err != nil || execSlot == nil {
		return nil, 1, errors.New("请在管理后台绑定 canvas.comfy_workflow 或 ComfyUI 供应商节点")
	}
	wf, _ := extra["workflow_json"].(map[string]any)
	req := extractImageRequestFromPayload(task.Payload)
	var res *providers.ImageGenResult
	if execSlot.Provider.Protocol == catalog.ProtocolComfyUIHTTP && len(wf) > 0 {
		res, err = providers.ExecuteComfyUIWorkflow(ctx, httpClient, execSlot.Provider, execSlot.APIKey, wf, providers.ComfyUIParams{
			Prompt:         req.Prompt,
			NegativePrompt: req.NegativePrompt,
			Seed:           req.Seed,
			ReferenceURLs:  req.ReferenceURLs,
			Extra:          extra,
		})
	} else {
		return nil, 1, errors.New("ComfyUI 工作流任务需要绑定 comfyui_http 协议供应商并提供有效 workflow_json")
	}
	latencyMS := int(time.Since(started).Milliseconds())
	if latencyMS <= 0 {
		latencyMS = 1
	}
	if err != nil {
		return nil, latencyMS, err
	}
	out := map[string]any{
		"media_url":  res.MediaURL,
		"output_url": res.MediaURL,
		"slot_code":  task.SlotCode,
		"model_code": execSlot.Model.ModelCode,
		"mode":       res.Mode,
		"latency_ms": latencyMS,
	}
	if blobStore != nil {
		persisted, pErr := persistGeneratedImage(ctx, httpClient, blobStore, task.WorkspaceID, task.ID, res.MediaURL)
		if pErr != nil {
			return nil, latencyMS, pErr
		}
		storedURL := "/api/v1/media/" + persisted.Key
		out["media_url"] = storedURL
		out["output_url"] = storedURL
		out["storage_backend"] = blobBackend
		out["storage_key"] = persisted.Key
		out["content_type"] = persisted.ContentType
		out["size_bytes"] = persisted.SizeBytes
	}
	return out, latencyMS, nil
}
