package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/blob"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/providers"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/netguard"
)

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
	ct := http.DetectContentType(data)
	extensions := map[string]string{"video/mp4": ".mp4", "audio/mpeg": ".mp3", "audio/wave": ".wav", "audio/ogg": ".ogg"}
	extension := extensions[ct]
	if extension == "" || !strings.HasPrefix(ct, kind+"/") {
		return blob.ObjectInfo{}, fmt.Errorf("媒体产物格式与预期不符: %s", ct)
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
	// request instead of the shared 180-second client deadline.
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
	downloadCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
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

// Remove the solid green Qwen backdrop only where it is connected to the image boundary.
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
	clearPixel := func(x, y int) {
		pixel := out.NRGBAAt(x, y)
		if pixel.A == 0 || pixel.G < 140 || int(pixel.G)-max(int(pixel.R), int(pixel.B)) < 70 {
			return
		}
		out.SetNRGBA(x, y, color.NRGBA{})
		queue = append(queue, y*cfg.Width+x)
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
	if len(queue) == 0 || len(queue) == cfg.Width*cfg.Height {
		return "", errors.New("模型未能分离主体和背景，请调整参考图或更换抠图模型")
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
