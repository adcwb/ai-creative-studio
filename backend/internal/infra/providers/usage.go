package providers

import "encoding/json"

// UpstreamUsage normalizes token and media consumption fields returned by upstream AI providers.
type UpstreamUsage struct {
	InputTokens     int     `json:"input_tokens,omitempty"`
	OutputTokens    int     `json:"output_tokens,omitempty"`
	TotalTokens     int     `json:"total_tokens,omitempty"`
	ImageCount      int     `json:"image_count,omitempty"`
	DurationSeconds float64 `json:"duration_seconds,omitempty"`
	Characters      int     `json:"characters,omitempty"`
	Width           int     `json:"width,omitempty"`
	Height          int     `json:"height,omitempty"`
}

// ParseUpstreamUsage extracts token or media usage counts from an upstream response's JSON "usage" object.
func ParseUpstreamUsage(raw json.RawMessage) *UpstreamUsage {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var payload struct {
		InputTokens         int     `json:"input_tokens"`
		PromptTokens        int     `json:"prompt_tokens"`
		OutputTokens        int     `json:"output_tokens"`
		CompletionTokens    int     `json:"completion_tokens"`
		TotalTokens         int     `json:"total_tokens"`
		ImageCount          int     `json:"image_count"`
		VideoDuration       float64 `json:"video_duration"`
		Duration            float64 `json:"duration"`
		OutputVideoDuration float64 `json:"output_video_duration"`
		Characters          int     `json:"characters"`
		Width               int     `json:"width"`
		Height              int     `json:"height"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	inTokens := payload.InputTokens
	if inTokens <= 0 {
		inTokens = payload.PromptTokens
	}
	outTokens := payload.OutputTokens
	if outTokens <= 0 {
		outTokens = payload.CompletionTokens
	}
	totalTokens := payload.TotalTokens
	if totalTokens <= 0 && (inTokens > 0 || outTokens > 0) {
		totalTokens = inTokens + outTokens
	}
	dur := payload.VideoDuration
	if dur <= 0 {
		dur = payload.OutputVideoDuration
	}
	if dur <= 0 {
		dur = payload.Duration
	}
	if inTokens <= 0 && outTokens <= 0 && totalTokens <= 0 &&
		payload.ImageCount <= 0 && dur <= 0 && payload.Characters <= 0 &&
		payload.Width <= 0 && payload.Height <= 0 {
		return nil
	}
	return &UpstreamUsage{
		InputTokens:     max(0, inTokens),
		OutputTokens:    max(0, outTokens),
		TotalTokens:     max(0, totalTokens),
		ImageCount:      max(0, payload.ImageCount),
		DurationSeconds: max(0, dur),
		Characters:      max(0, payload.Characters),
		Width:           max(0, payload.Width),
		Height:          max(0, payload.Height),
	}
}

// ToResultMap converts non-zero usage fields into a map suitable for task result_json storage.
func (u *UpstreamUsage) ToResultMap() map[string]any {
	if u == nil {
		return nil
	}
	m := map[string]any{}
	if u.InputTokens > 0 {
		m["input_tokens"] = u.InputTokens
	}
	if u.OutputTokens > 0 {
		m["output_tokens"] = u.OutputTokens
	}
	if u.TotalTokens > 0 {
		m["total_tokens"] = u.TotalTokens
	}
	if u.ImageCount > 0 {
		m["image_count"] = u.ImageCount
	}
	if u.DurationSeconds > 0 {
		m["duration_seconds"] = u.DurationSeconds
	}
	if u.Characters > 0 {
		m["characters"] = u.Characters
	}
	if u.Width > 0 {
		m["width"] = u.Width
	}
	if u.Height > 0 {
		m["height"] = u.Height
	}
	if len(m) == 0 {
		return nil
	}
	return m
}
