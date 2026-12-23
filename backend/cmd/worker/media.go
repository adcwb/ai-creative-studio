package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/editor"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/mediaengine/ffmpeg"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

type dubbingProjectStore interface {
	GetVoice(context.Context, string) (*audio.VoiceProfile, error)
}

type editorProjectStore interface {
	GetProject(ctx context.Context, projectID string) (*editor.Project, error)
}

func modelImageInput(ctx context.Context, store blob.Store, ref string) (string, error) {
	const prefix = "/api/v1/media/"
	if !strings.HasPrefix(ref, prefix) {
		if strings.HasPrefix(ref, "data:image/") {
			return ref, nil
		}
		if err := netguard.ValidateOutboundEndpoint(ref); err != nil {
			return "", errors.New("参考图需要可访问的 HTTP(S) 地址或已授权的工作区图像")
		}
		return ref, nil
	}
	key := strings.TrimPrefix(ref, prefix)
	if store == nil || key != path.Clean(key) || strings.Contains(key, "\\") ||
		(!strings.HasPrefix(key, "assets/") && !strings.HasPrefix(key, "outputs/")) {
		return "", errors.New("无法读取工作区参考图")
	}
	body, err := store.GetStream(ctx, key)
	if err != nil {
		return "", fmt.Errorf("读取工作区参考图: %w", err)
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxDownloadImageBytes+1))
	if err != nil {
		return "", err
	}
	ct := http.DetectContentType(data)
	if len(data) > maxDownloadImageBytes || !strings.HasPrefix(ct, "image/") {
		return "", errors.New("参考图格式无效或超过 32 MiB")
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func persistGeneratedMedia(ctx context.Context, client *http.Client, store blob.Store, ws, id, rawURL, kind string) (blob.ObjectInfo, error) {
	if store == nil {
		return blob.ObjectInfo{}, errors.New("blob store is nil")
	}
	if strings.HasPrefix(rawURL, "data:") {
		return persistGeneratedMediaDataURI(ctx, store, ws, id, rawURL, kind)
	}
	if err := netguard.ValidateOutboundEndpoint(rawURL); err != nil {
		return blob.ObjectInfo{}, err
	}
	if client == nil {
		client = http.DefaultClient
	}
	var lastErr error
	backoffs := []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(backoffs[attempt-1])
			select {
			case <-ctx.Done():
				timer.Stop()
				return blob.ObjectInfo{}, ctx.Err()
			case <-timer.C:
			}
		}
		info, err := persistGeneratedMediaOnce(ctx, client, store, ws, id, rawURL, kind)
		if err == nil {
			return info, nil
		}
		lastErr = err
	}
	return blob.ObjectInfo{}, lastErr
}

func persistGeneratedMediaOnce(ctx context.Context, client *http.Client, store blob.Store, ws, id, rawURL, kind string) (blob.ObjectInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return blob.ObjectInfo{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return blob.ObjectInfo{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return blob.ObjectInfo{}, fmt.Errorf("下载%s产物失败 (HTTP %d)", kind, res.StatusCode)
	}
	const maxBytes = 128 << 20
	if res.ContentLength > maxBytes {
		return blob.ObjectInfo{}, errors.New("媒体产物超过 128 MiB")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return blob.ObjectInfo{}, err
	}
	if len(data) == 0 || len(data) > maxBytes {
		return blob.ObjectInfo{}, errors.New("媒体产物为空或超过 128 MiB")
	}
	extensions := map[string]string{"video/mp4": ".mp4", "audio/mpeg": ".mp3", "audio/mp3": ".mp3", "audio/wave": ".wav", "audio/wav": ".wav", "audio/ogg": ".ogg"}
	ct := http.DetectContentType(data)
	if kind == "audio" && ct == "application/octet-stream" {
		hdrCT := strings.ToLower(strings.TrimSpace(strings.Split(res.Header.Get("Content-Type"), ";")[0]))
		if _, ok := extensions[hdrCT]; ok && strings.HasPrefix(hdrCT, "audio/") {
			ct = hdrCT
		} else if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 {
			ct = "audio/mpeg"
		}
	}
	extension := extensions[ct]
	if actual := http.DetectContentType(data); !strings.HasPrefix(actual, kind+"/") && !(kind == "audio" && (actual == "application/ogg" || (actual == "application/octet-stream" && len(data) > 1 && data[0] == 0xff && data[1]&0xe0 == 0xe0))) {
		return blob.ObjectInfo{}, errors.New("媒体内容与预期格式不符")
	}
	if extension == "" || !strings.HasPrefix(ct, kind+"/") {
		return blob.ObjectInfo{}, fmt.Errorf("媒体产物格式与预期不符: %s", ct)
	}
	if ct == "audio/mp3" {
		ct = "audio/mpeg"
	}
	key := "outputs/" + safePathSegment(ws, "ws_default") + "/" + safePathSegment(id, "task") + extension
	return store.PutStream(ctx, key, bytes.NewReader(data), ct)
}

func persistGeneratedMediaDataURI(ctx context.Context, store blob.Store, ws, id, rawURI, kind string) (blob.ObjectInfo, error) {
	comma := strings.IndexByte(rawURI, ',')
	if comma <= 5 {
		return blob.ObjectInfo{}, errors.New("invalid media data URI")
	}
	meta := rawURI[5:comma]
	payload := rawURI[comma+1:]
	if !strings.Contains(strings.ToLower(meta), ";base64") {
		return blob.ObjectInfo{}, errors.New("unsupported non-base64 media data URI")
	}
	ct := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(meta, ";base64")))
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return blob.ObjectInfo{}, fmt.Errorf("decode media data URI: %w", err)
	}
	const maxBytes = 128 << 20
	if len(data) == 0 || len(data) > maxBytes {
		return blob.ObjectInfo{}, errors.New("媒体产物为空或超过 128 MiB")
	}
	extensions := map[string]string{"video/mp4": ".mp4", "audio/mpeg": ".mp3", "audio/mp3": ".mp3", "audio/wave": ".wav", "audio/wav": ".wav", "audio/ogg": ".ogg"}
	extension := extensions[ct]
	if actual := http.DetectContentType(data); !strings.HasPrefix(actual, kind+"/") && !(kind == "audio" && (actual == "application/ogg" || (actual == "application/octet-stream" && len(data) > 1 && data[0] == 0xff && data[1]&0xe0 == 0xe0))) {
		return blob.ObjectInfo{}, errors.New("媒体内容与预期格式不符")
	}
	if extension == "" || !strings.HasPrefix(ct, kind+"/") {
		return blob.ObjectInfo{}, fmt.Errorf("媒体产物格式与预期不符: %s", ct)
	}
	if ct == "audio/mp3" {
		ct = "audio/mpeg"
	}
	key := "outputs/" + safePathSegment(ws, "ws_default") + "/" + safePathSegment(id, "task") + extension
	return store.PutStream(ctx, key, bytes.NewReader(data), ct)
}

func readGeneratedImage(ctx context.Context, client *http.Client, rawURL string) ([]byte, error) {
	var reader io.Reader
	if strings.HasPrefix(rawURL, "data:") {
		_, data, ok := strings.Cut(rawURL, ",")
		if !ok {
			return nil, errors.New("图像格式无效")
		}
		reader = base64.NewDecoder(base64.StdEncoding, strings.NewReader(data))
	} else {
		if err := netguard.ValidateOutboundEndpoint(rawURL); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		if client == nil {
			client = http.DefaultClient
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("抠图产物下载失败 (HTTP %d)", res.StatusCode)
		}
		reader = res.Body
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxDownloadImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDownloadImageBytes {
		return nil, errors.New("抠图产物超过 32 MiB")
	}
	return data, nil
}

func generateQwenCutout(ctx context.Context, client *http.Client, provider catalog.Provider, key, model string, req providers.ImageGenRequest) (*providers.ImageGenResult, error) {
	if len(req.ReferenceURLs) != 1 {
		return nil, errors.New("主体抠图需要一张来源图像")
	}
	// Qwen returns image edits synchronously. Allow the provider deadline to control this
	// request instead of a shorter shared client deadline.
	provider.TimeoutMS = max(provider.TimeoutMS, int((5*time.Minute)/time.Millisecond))
	cutoutClient := http.Client{}
	if client != nil {
		cutoutClient = *client
		cutoutClient.Timeout = 0
	}
	req.Prompt = "Preserve the original foreground subject and framing. Replace only the background with flat pure chroma green (#00FF00), including the edges, without shadows or gradients."
	req.Resolution = "1K"
	result, err := providers.GenerateImage(ctx, &cutoutClient, provider, key, model, req)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("主体抠图等待百炼图像编辑响应超时，请重试原图: %w", context.DeadlineExceeded)
	}
	if err != nil {
		return nil, err
	}
	downloadCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	result.MediaURL, err = keyCutoutBackground(downloadCtx, &cutoutClient, result.MediaURL)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("主体抠图结果下载超时，请重试原图: %w", context.DeadlineExceeded)
	}
	if err != nil {
		return nil, err
	}
	result.Mode = "qwen_background_key"
	return result, nil
}

// Remove the solid green Qwen backdrop with flood fill, interior pure-green hole keying,
// soft edge alpha feathering, and green-spill suppression (despill).
// If the upstream model already returned a real transparent PNG (alpha matting model), pass through unchanged.
func keyCutoutBackground(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	data, err := readGeneratedImage(ctx, client, rawURL)
	if err != nil {
		return "", err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 4096 || cfg.Height > 4096 {
		return "", errors.New("抠图产物格式无效或尺寸过大")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	out := image.NewNRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	hasTransparent, hasForeground := false, false
	for i := 3; i < len(out.Pix); i += 4 {
		hasTransparent = hasTransparent || out.Pix[i] == 0
		hasForeground = hasForeground || out.Pix[i] >= 128
	}
	if !hasForeground {
		return "", errors.New("抠图结果中没有可用的主体")
	}
	if hasTransparent {
		return cutoutPNG(out)
	}
	queue := make([]int, 0)
	visited := make([]bool, cfg.Width*cfg.Height)
	clearPixel := func(x, y int) {
		idx := y*cfg.Width + x
		if visited[idx] {
			return
		}
		pixel := out.NRGBAAt(x, y)
		if pixel.A == 0 || pixel.G < 130 || int(pixel.G)-max(int(pixel.R), int(pixel.B)) < 60 {
			return
		}
		visited[idx] = true
		out.SetNRGBA(x, y, color.NRGBA{})
		queue = append(queue, idx)
	}
	for x := 0; x < cfg.Width; x++ {
		clearPixel(x, 0)
		clearPixel(x, cfg.Height-1)
	}
	for y := 0; y < cfg.Height; y++ {
		clearPixel(0, y)
		clearPixel(cfg.Width-1, y)
	}
	for i := 0; i < len(queue); i++ {
		x, y := queue[i]%cfg.Width, queue[i]/cfg.Width
		if x > 0 {
			clearPixel(x-1, y)
		}
		if x+1 < cfg.Width {
			clearPixel(x+1, y)
		}
		if y > 0 {
			clearPixel(x, y-1)
		}
		if y+1 < cfg.Height {
			clearPixel(x, y+1)
		}
	}
	// Key out enclosed pure chroma-green holes (e.g. between arm and torso or hair loops).
	for y := 1; y < cfg.Height-1; y++ {
		for x := 1; x < cfg.Width-1; x++ {
			idx := y*cfg.Width + x
			if visited[idx] {
				continue
			}
			pixel := out.NRGBAAt(x, y)
			if pixel.G >= 210 && pixel.R <= 55 && pixel.B <= 55 {
				visited[idx] = true
				out.SetNRGBA(x, y, color.NRGBA{})
				queue = append(queue, idx)
			}
		}
	}
	if len(queue) == 0 || len(queue) == cfg.Width*cfg.Height {
		return "", errors.New("模型未能分离主体和背景，请调整参考图或更换抠图模型")
	}
	// Edge feathering + green spill suppression on pixels touching transparent background.
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			if visited[y*cfg.Width+x] {
				continue
			}
			touchesBG := (x > 0 && visited[y*cfg.Width+x-1]) ||
				(x+1 < cfg.Width && visited[y*cfg.Width+x+1]) ||
				(y > 0 && visited[(y-1)*cfg.Width+x]) ||
				(y+1 < cfg.Height && visited[(y+1)*cfg.Width+x])
			if !touchesBG {
				continue
			}
			p := out.NRGBAAt(x, y)
			maxRB := max(int(p.R), int(p.B))
			excess := int(p.G) - maxRB
			if excess > 18 {
				// Clamp green spill down to max(R,B) and gently soften alpha on fringe pixels.
				newG := uint8(min(255, maxRB+10))
				alphaScale := max(0.25, 1.0-float64(excess)/180.0)
				out.SetNRGBA(x, y, color.NRGBA{
					R: p.R,
					G: newG,
					B: p.B,
					A: uint8(float64(p.A) * alphaScale),
				})
			}
		}
	}
	return cutoutPNG(out)
}

func cutoutPNG(out image.Image) (string, error) {
	var result bytes.Buffer
	if err := png.Encode(&result, out); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(result.Bytes()), nil
}

func materializeEditorMedia(ctx context.Context, client *http.Client, store blob.Store, dir, clipID, rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || strings.HasPrefix(strings.ToLower(trimmed), "s3://") {
		return "", errors.New("媒体片段缺少真实存储地址")
	}
	var reader io.ReadCloser
	ext := strings.ToLower(path.Ext(strings.Split(trimmed, "?")[0]))
	const prefix = "/api/v1/media/"
	if idx := strings.Index(trimmed, prefix); idx >= 0 {
		if store == nil {
			return "", errors.New("对象存储未挂载，无法读取剪辑媒体")
		}
		key := path.Clean(strings.TrimLeft(trimmed[idx+len(prefix):], "/"))
		if key == "." || key == ".." || strings.HasPrefix(key, "../") ||
			(!strings.HasPrefix(key, "assets/") && !strings.HasPrefix(key, "outputs/")) {
			return "", fmt.Errorf("非法的内部媒体路径: %q", trimmed)
		}
		rc, err := store.GetStream(ctx, key)
		if err != nil {
			return "", err
		}
		reader = rc
	} else {
		if err := netguard.ValidateOutboundEndpoint(trimmed); err != nil {
			return "", err
		}
		if client == nil {
			client = http.DefaultClient
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, trimmed, nil)
		if err != nil {
			return "", err
		}
		res, err := client.Do(req)
		if err != nil {
			return "", err
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return "", fmt.Errorf("下载剪辑媒体失败 (HTTP %d)", res.StatusCode)
		}
		reader = res.Body
	}
	defer reader.Close()
	if ext == "" || len(ext) > 8 {
		ext = ".bin"
	}
	localPath := filepath.Join(dir, safePathSegment(clipID, "clip")+ext)
	f, err := os.Create(localPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if n, err := io.Copy(f, io.LimitReader(reader, (256<<20)+1)); n > 256<<20 {
		return "", errors.New("单段媒体超过 256 MiB")
	} else if err != nil {
		return "", err
	}
	return localPath, nil
}

func executeEditorRenderMP4(
	ctx context.Context,
	httpClient *http.Client,
	blobStore blob.Store,
	blobBackend string,
	editorStore editorProjectStore,
	task *catalog.Task,
	extra map[string]any,
) (map[string]any, int, error) {
	started := time.Now()
	if editorStore == nil {
		return nil, 1, errors.New("剪辑项目存储未就绪，无法渲染 MP4")
	}
	if blobStore == nil {
		return nil, 1, errors.New("对象存储未就绪，无法持久化 MP4 成品")
	}
	projectID, _ := extra["project_id"].(string)
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, 1, errors.New("渲染任务缺少 project_id 参数")
	}
	proj, err := editorStore.GetProject(ctx, projectID)
	if err != nil {
		return nil, 1, err
	}
	if proj.WorkspaceID != task.WorkspaceID {
		return nil, 1, errors.New("渲染工程与任务不匹配")
	}
	if input, ok := extra["project"]; ok {
		raw, e := json.Marshal(input)
		var submitted editor.Project
		if e != nil || json.Unmarshal(raw, &submitted) != nil || submitted.ID != projectID || submitted.WorkspaceID != task.WorkspaceID {
			return nil, 1, errors.New("渲染参数无效")
		}
		proj = &submitted
	}
	workDir, err := os.MkdirTemp("", "studio-render-*")
	if err != nil {
		return nil, int(time.Since(started).Milliseconds()), err
	}
	defer os.RemoveAll(workDir)

	sourceAudio := map[string]bool{}
	localProj := *proj
	localProj.Tracks = make([]editor.TimelineTrack, len(proj.Tracks))
	for ti, tr := range proj.Tracks {
		localTrack := tr
		localTrack.Clips = make([]editor.TimelineClip, len(tr.Clips))
		copy(localTrack.Clips, tr.Clips)
		if tr.Kind != editor.TrackSubtitle && !tr.Muted {
			for ci := range localTrack.Clips {
				clip := &localTrack.Clips[ci]
				if strings.TrimSpace(clip.MediaURL) == "" {
					continue
				}
				localPath, dlErr := materializeEditorMedia(ctx, httpClient, blobStore, workDir, fmt.Sprintf("input_%d_%d", ti, ci), clip.MediaURL)
				if dlErr != nil {
					return nil, 1, fmt.Errorf("准备片段 %q 失败: %w", clip.Label, dlErr)
				}
				if tr.Kind == editor.TrackVideo {
					info, e := ffmpeg.Probe(ctx, localPath)
					if e != nil {
						return nil, 1, e
					}
					sourceAudio[localPath] = info.AudioCodec != ""
				}
				clip.MediaURL = localPath
			}
		}
		localProj.Tracks[ti] = localTrack
	}

	outputPath := filepath.Join(workDir, "render.mp4")
	subtitleMode, _ := extra["subtitles"].(string)
	plan, err := ffmpeg.BuildTimeline(localProj, outputPath, sourceAudio, subtitleMode)
	if err != nil {
		return nil, int(time.Since(started).Milliseconds()), err
	}
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, int(time.Since(started).Milliseconds()), errors.New("渲染节点未安装 ffmpeg，无法合成 MP4 成片")
	}
	if plan.Subtitles != "" {
		if err := os.WriteFile(filepath.Join(workDir, "timeline.ass"), []byte(plan.Subtitles), 0600); err != nil {
			return nil, 1, err
		}
	}
	// Keep a large filter graph out of the platform command-line size limit.
	if err = os.WriteFile(filepath.Join(workDir, "timeline.filters"), []byte(plan.FilterComplex), 0600); err != nil {
		return nil, 1, err
	}
	for i, arg := range plan.Args {
		if arg == "-filter_complex" {
			plan.Args[i], plan.Args[i+1] = "-filter_complex_script", "timeline.filters"
			break
		}
	}
	cmd := exec.CommandContext(ctx, ffmpegBin, plan.Args...)
	cmd.Dir = workDir
	outBytes, err := cmd.CombinedOutput()
	if err != nil {
		snippet := strings.TrimSpace(string(outBytes))
		if len(snippet) > 400 {
			snippet = snippet[len(snippet)-400:]
		}
		return nil, int(time.Since(started).Milliseconds()), fmt.Errorf("ffmpeg 渲染失败: %w (%s)", err, snippet)
	}

	probe, err := ffmpeg.Probe(ctx, outputPath)
	if err != nil {
		return nil, 1, err
	}
	// Intentional rests and black frames are valid edits. Surface them as diagnostics.
	probe.BlackIntervals = bytes.Count(outBytes, []byte("black_start:"))
	probe.SilenceIntervals = bytes.Count(outBytes, []byte("silence_start:"))
	if subtitleMode == "embedded" && plan.Subtitles != "" && probe.SubtitleCodec != "mov_text" {
		return nil, 1, errors.New("成片缺少独立字幕流")
	}
	if err = ffmpeg.ValidateProbeSummary(probe, localProj); err != nil {
		return nil, 1, fmt.Errorf("成片质检失败: %w", err)
	}
	f, err := os.Open(outputPath)
	if err != nil {
		return nil, int(time.Since(started).Milliseconds()), err
	}
	defer f.Close()
	key := "outputs/" + safePathSegment(task.WorkspaceID, "ws_default") + "/" + safePathSegment(task.ID, "render") + fmt.Sprintf("-%d.mp4", task.Attempt)
	info, err := blobStore.PutStream(ctx, key, f, "video/mp4")
	if err != nil {
		return nil, int(time.Since(started).Milliseconds()), err
	}
	storedURL := "/api/v1/media/" + info.Key
	latencyMS := int(time.Since(started).Milliseconds())
	if latencyMS <= 0 {
		latencyMS = 1
	}
	return map[string]any{
		"media_url":       storedURL,
		"output_url":      storedURL,
		"slot_code":       task.SlotCode,
		"mode":            "ffmpeg_mp4",
		"probe":           probe,
		"storage_backend": blobBackend,
		"storage_key":     info.Key,
		"size_bytes":      info.SizeBytes,
	}, latencyMS, nil
}

func synthesizeProceduralWAV(kind, style, prompt string, durationSec float64) []byte {
	const sampleRate = 24000
	const channels = 2
	if durationSec < 2 {
		durationSec = 2
	}
	if durationSec > 30 {
		durationSec = 30
	}
	numSamples := int(float64(sampleRate) * durationSec)
	dataSize := numSamples * channels * 2
	buf := make([]byte, 44+dataSize)

	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], channels)
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*channels*2)
	binary.LittleEndian.PutUint16(buf[32:34], channels*2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))

	var freqs []float64
	switch strings.ToLower(strings.TrimSpace(style)) {
	case "guofeng":
		// Pentatonic (C D E G A)
		freqs = []float64{261.63, 293.66, 329.63, 392.00, 440.00}
	case "cyber":
		freqs = []float64{110.0, 220.0, 277.18, 329.63, 440.0}
	case "suspense":
		freqs = []float64{98.0, 146.83, 155.56, 233.08}
	default:
		freqs = []float64{196.0, 246.94, 293.66, 392.0}
	}
	var seed uint32 = 2166136261
	for i := 0; i < len(prompt); i++ {
		seed ^= uint32(prompt[i])
		seed *= 16777619
	}

	fadeSamples := int(float64(sampleRate) * 0.25)
	for i := 0; i < numSamples; i++ {
		t := float64(i) / float64(sampleRate)
		env := 1.0
		if i < fadeSamples {
			env = float64(i) / float64(fadeSamples)
		} else if i > numSamples-fadeSamples {
			env = float64(numSamples-i) / float64(fadeSamples)
		}
		var left, right float64
		if kind == "sfx" {
			decay := math.Exp(-t * 1.4)
			f0 := freqs[int(seed%uint32(len(freqs)))]
			sweep := f0 * (1.0 + 0.6*math.Exp(-t*4.0))
			left = math.Sin(2*math.Pi*sweep*t) * decay * 0.45
			right = math.Sin(2*math.Pi*(sweep*1.015)*t+0.4) * decay * 0.45
		} else {
			step := int(t/0.75) % len(freqs)
			note := freqs[(step+int(seed%3))%len(freqs)]
			pad := math.Sin(2*math.Pi*(freqs[0]*0.5)*t) * 0.22
			melodyEnv := math.Exp(-math.Mod(t, 0.75) * 2.2)
			melody := math.Sin(2*math.Pi*note*t) * melodyEnv * 0.25
			harmonic := math.Sin(2*math.Pi*(note*1.5)*t+0.3) * melodyEnv * 0.10
			left = pad + melody + harmonic
			right = pad + melody*0.92 + harmonic*1.1
		}
		lSample := int16(max(-32767, min(32767, int(left*env*24000))))
		rSample := int16(max(-32767, min(32767, int(right*env*24000))))
		offset := 44 + i*4
		binary.LittleEndian.PutUint16(buf[offset:offset+2], uint16(lSample))
		binary.LittleEndian.PutUint16(buf[offset+2:offset+4], uint16(rSample))
	}
	return buf
}

func probeAudioDurationMS(ctx context.Context, data []byte, ext string) int {
	if len(data) >= 44 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		byteRate := binary.LittleEndian.Uint32(data[28:32])
		if byteRate > 0 {
			offset := 12
			for offset+8 <= len(data) {
				chunkID := string(data[offset : offset+4])
				chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
				if chunkID == "data" && chunkSize >= 0 {
					return int(math.Round(float64(chunkSize) * 1000.0 / float64(byteRate)))
				}
				step := chunkSize
				if step%2 == 1 {
					step++
				}
				offset += 8 + step
			}
		}
	}
	if _, err := exec.LookPath("ffprobe"); err != nil || len(data) == 0 {
		return 0
	}
	cleanExt := strings.ToLower(strings.TrimSpace(ext))
	if cleanExt == "" || !strings.HasPrefix(cleanExt, ".") {
		cleanExt = ".audio"
	}
	tmp, err := os.CreateTemp("", "studio-audio-*"+cleanExt)
	if err != nil {
		return 0
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return 0
	}
	_ = tmp.Close()
	probe, err := ffmpeg.Probe(ctx, tmpPath)
	if err != nil || probe.DurationMS <= 0 {
		return 0
	}
	return probe.DurationMS
}

func executeSoundFXGenerate(
	ctx context.Context,
	resolver slotExecutionResolver,
	httpClient *http.Client,
	blobStore blob.Store,
	blobBackend string,
	task *catalog.Task,
	extra map[string]any,
) (map[string]any, int, error) {
	started := time.Now()
	if blobStore == nil {
		return nil, 1, errors.New("对象存储未就绪，无法持久化生成的音频文件")
	}
	req := extractImageRequestFromPayload(task.Payload)
	kind, _ := extra["kind"].(string)
	style, _ := extra["style"].(string)
	durationSec, _ := extra["duration_sec"].(float64)
	if (kind != "bgm" && kind != "sfx") || durationSec < 2 || durationSec > 30 {
		return nil, 1, errors.New("请指定本地音频类型和 2 至 30 秒的时长")
	}
	// Route through a live music/SFX provider (cloud HTTP /audio/generations or GPU worker audio_gen) when bound.
	if resolver != nil {
		if execSlot, rErr := resolver.ResolveTaskExecution(ctx, task.SlotCode, task.CapabilityID); rErr == nil && execSlot != nil && strings.TrimSpace(execSlot.Provider.BaseURL) != "" {
			if mediaRes, pErr := providers.GenerateProviderAudioFX(ctx, httpClient, execSlot.Provider, execSlot.APIKey, execSlot.Model.ModelCode, kind, style, req.Prompt, durationSec); pErr == nil && mediaRes != nil && mediaRes.MediaURL != "" {
				if media, sErr := persistGeneratedMedia(ctx, httpClient, blobStore, task.WorkspaceID, task.ID, mediaRes.MediaURL, "audio"); sErr == nil {
					storedURL := "/api/v1/media/" + media.Key
					durMS := int(math.Round(durationSec * 1000))
					if rc, gErr := blobStore.GetStream(ctx, media.Key); gErr == nil {
						if raw, rdErr := io.ReadAll(io.LimitReader(rc, 64<<20)); rdErr == nil {
							if probed := probeAudioDurationMS(ctx, raw, path.Ext(media.Key)); probed > 0 {
								durMS = probed
							}
						}
						_ = rc.Close()
					}
					latencyMS := int(time.Since(started).Milliseconds())
					if latencyMS <= 0 {
						latencyMS = 1
					}
					return map[string]any{
						"media_url":       storedURL,
						"output_url":      storedURL,
						"slot_code":       task.SlotCode,
						"mode":            "live_audio_model",
						"model_code":      execSlot.Model.ModelCode,
						"duration_sec":    float64(durMS) / 1000.0,
						"duration_ms":     durMS,
						"storage_backend": blobBackend,
						"storage_key":     media.Key,
						"size_bytes":      media.SizeBytes,
					}, latencyMS, nil
				}
			}
			if out, iErr := inferSpeech(ctx, resolver, httpClient, task, "audio_gen", map[string]any{
				"kind": kind, "style": style, "prompt": req.Prompt, "duration_sec": durationSec,
			}); iErr == nil && out != nil && out.AudioBase64 != "" && strings.HasPrefix(out.Mime, "audio/") {
				dataURI := "data:" + out.Mime + ";base64," + out.AudioBase64
				if media, pErr := persistGeneratedMedia(ctx, httpClient, blobStore, task.WorkspaceID, task.ID, dataURI, "audio"); pErr == nil {
					storedURL := "/api/v1/media/" + media.Key
					durMS := int(math.Round(durationSec * 1000))
					if rc, gErr := blobStore.GetStream(ctx, media.Key); gErr == nil {
						if raw, rdErr := io.ReadAll(io.LimitReader(rc, 64<<20)); rdErr == nil {
							if probed := probeAudioDurationMS(ctx, raw, path.Ext(media.Key)); probed > 0 {
								durMS = probed
							}
						}
						_ = rc.Close()
					}
					latencyMS := int(time.Since(started).Milliseconds())
					if latencyMS <= 0 {
						latencyMS = 1
					}
					return map[string]any{
						"media_url":       storedURL,
						"output_url":      storedURL,
						"slot_code":       task.SlotCode,
						"mode":            "live_audio_model",
						"duration_sec":    float64(durMS) / 1000.0,
						"duration_ms":     durMS,
						"storage_backend": blobBackend,
						"storage_key":     media.Key,
						"size_bytes":      media.SizeBytes,
					}, latencyMS, nil
				}
			}
		}
	}
	wavBytes := synthesizeProceduralWAV(kind, style, req.Prompt, durationSec)
	key := "outputs/" + safePathSegment(task.WorkspaceID, "ws_default") + "/" + safePathSegment(task.ID, "sfx") + fmt.Sprintf("-%d.wav", task.Attempt)
	info, err := blobStore.PutStream(ctx, key, bytes.NewReader(wavBytes), "audio/wav")
	if err != nil {
		return nil, int(time.Since(started).Milliseconds()), err
	}
	storedURL := "/api/v1/media/" + info.Key
	latencyMS := int(time.Since(started).Milliseconds())
	if latencyMS <= 0 {
		latencyMS = 1
	}
	return map[string]any{
		"media_url":           storedURL,
		"output_url":          storedURL,
		"slot_code":           task.SlotCode,
		"mode":                "procedural_wav",
		"procedural_fallback": true,
		"duration_sec":        durationSec,
		"duration_ms":         int(math.Round(durationSec * 1000)),
		"storage_backend":     blobBackend,
		"storage_key":         info.Key,
		"size_bytes":          info.SizeBytes,
	}, latencyMS, nil
}

// extractVideoLastFrame extracts the final display frame of a video as a PNG via ffmpeg.
func extractVideoLastFrame(ctx context.Context, videoPath, outPNGPath string) error {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return err
	}
	attempts := [][]string{
		{"-nostdin", "-hide_banner", "-loglevel", "error", "-sseof", "-0.15", "-i", videoPath, "-frames:v", "1", "-q:v", "2", "-y", outPNGPath},
		{"-nostdin", "-hide_banner", "-loglevel", "error", "-ss", "0", "-i", videoPath, "-frames:v", "1", "-q:v", "2", "-y", outPNGPath},
	}
	var lastErr error
	for _, args := range attempts {
		cmd := exec.CommandContext(ctx, ffmpegBin, args...)
		if out, runErr := cmd.CombinedOutput(); runErr != nil {
			lastErr = fmt.Errorf("ffmpeg last frame failed: %w (%s)", runErr, strings.TrimSpace(string(out)))
			continue
		}
		if fi, statErr := os.Stat(outPNGPath); statErr == nil && fi.Size() > 0 {
			return nil
		}
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("last frame png empty")
}

// extractAndPersistVideoLastFrame implements best-effort tail-frame continuity anchoring
// (Clip Storyboard Director clue-frame chain): stores <taskID>-lastframe.png alongside the video.
func extractAndPersistVideoLastFrame(ctx context.Context, store blob.Store, workspaceID, taskID, videoStorageKey string) string {
	if store == nil || strings.TrimSpace(videoStorageKey) == "" {
		return ""
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return ""
	}
	rc, err := store.GetStream(ctx, videoStorageKey)
	if err != nil {
		return ""
	}
	defer rc.Close()

	workDir, err := os.MkdirTemp("", "studio-lastframe-*")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(workDir)

	ext := path.Ext(videoStorageKey)
	if ext == "" {
		ext = ".mp4"
	}
	videoPath := filepath.Join(workDir, "shot"+ext)
	outFile, err := os.Create(videoPath)
	if err != nil {
		return ""
	}
	if _, err := io.Copy(outFile, io.LimitReader(rc, 256<<20)); err != nil {
		_ = outFile.Close()
		return ""
	}
	if err := outFile.Close(); err != nil {
		return ""
	}

	pngPath := filepath.Join(workDir, "lastframe.png")
	extractCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := extractVideoLastFrame(extractCtx, videoPath, pngPath); err != nil {
		return ""
	}
	f, err := os.Open(pngPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	key := "outputs/" + safePathSegment(workspaceID, "ws_default") + "/" + safePathSegment(taskID, "shot") + "-lastframe.png"
	info, err := store.PutStream(ctx, key, f, "image/png")
	if err != nil {
		return ""
	}
	return "/api/v1/media/" + info.Key
}
