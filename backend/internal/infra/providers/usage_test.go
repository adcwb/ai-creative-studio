package providers

import (
	"encoding/json"
	"testing"
)

func TestParseUpstreamUsage(t *testing.T) {
	if got := ParseUpstreamUsage(nil); got != nil {
		t.Fatalf("expected nil for empty usage, got %+v", got)
	}
	if got := ParseUpstreamUsage(json.RawMessage(`{}`)); got != nil {
		t.Fatalf("expected nil for empty json object, got %+v", got)
	}

	// OpenAI chat / image token usage
	openAI := ParseUpstreamUsage(json.RawMessage(`{"prompt_tokens":120,"completion_tokens":45}`))
	if openAI == nil || openAI.InputTokens != 120 || openAI.OutputTokens != 45 || openAI.TotalTokens != 165 {
		t.Fatalf("unexpected OpenAI usage: %+v", openAI)
	}

	// DashScope image usage with counts, dimensions, and token counts
	dashImg := ParseUpstreamUsage(json.RawMessage(`{"image_count":1,"width":1920,"height":1080,"input_tokens":50,"output_tokens":200,"total_tokens":250}`))
	if dashImg == nil || dashImg.ImageCount != 1 || dashImg.Width != 1920 || dashImg.Height != 1080 || dashImg.TotalTokens != 250 {
		t.Fatalf("unexpected DashScope image usage: %+v", dashImg)
	}
	resMap := dashImg.ToResultMap()
	if resMap["image_count"] != 1 || resMap["total_tokens"] != 250 {
		t.Fatalf("unexpected result map: %+v", resMap)
	}

	// DashScope video / audio usage
	dashMedia := ParseUpstreamUsage(json.RawMessage(`{"video_duration":5.5,"characters":48}`))
	if dashMedia == nil || dashMedia.DurationSeconds != 5.5 || dashMedia.Characters != 48 {
		t.Fatalf("unexpected DashScope media usage: %+v", dashMedia)
	}
}
