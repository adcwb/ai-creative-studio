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
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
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
