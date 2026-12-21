package ffmpeg

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"strconv"
)

func Probe(ctx context.Context, file string) (ProbeSummary, error) {
	var result ProbeSummary
	raw, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "stream=codec_type,codec_name,width,height:format=duration", "-of", "json", file).Output()
	if err != nil {
		return result, fmt.Errorf("ffprobe 检查媒体失败: %w", err)
	}
	var meta struct {
		Streams []struct {
			Kind          string `json:"codec_type"`
			Codec         string `json:"codec_name"`
			Width, Height int
		}
		Format struct{ Duration string }
	}
	if err = json.Unmarshal(raw, &meta); err != nil {
		return result, err
	}
	for _, stream := range meta.Streams {
		switch stream.Kind {
		case "video":
			if result.VideoCodec == "" {
				result.VideoCodec, result.Width, result.Height = stream.Codec, stream.Width, stream.Height
			}
		case "subtitle":
			result.SubtitleCodec = stream.Codec
		case "audio":
			result.AudioCodec = stream.Codec
		}
	}
	d, _ := strconv.ParseFloat(meta.Format.Duration, 64)
	result.DurationMS = int(math.Round(d * 1000))
	return result, nil
}
