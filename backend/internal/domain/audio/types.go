package audio

import "time"

type VoiceProfile struct {
	ID                   string    `json:"id"`
	WorkspaceID          string    `json:"workspace_id"`
	OwnerUserID          string    `json:"owner_user_id"`
	DeptID               string    `json:"dept_id"`
	Scope                string    `json:"scope"` // self | group | dept | company
	Name                 string    `json:"name"`
	Language             string    `json:"language"`
	Engine               string    `json:"engine"`
	ReferenceAudioURL    string    `json:"reference_audio_url,omitempty"`
	ReferenceDurationSec float64   `json:"reference_duration_sec"`
	ReferenceTranscript  string    `json:"reference_transcript,omitempty"`
	Tags                 []string  `json:"tags"`
	IsBuiltin            bool      `json:"is_builtin"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type DubbingLine struct {
	ID            string  `json:"id"`
	CharacterName string  `json:"character_name"`
	VoiceID       string  `json:"voice_id"`
	Text          string  `json:"text"`
	Emotion       string  `json:"emotion,omitempty"`
	Speed         float64 `json:"speed"`
	PauseMS       int     `json:"pause_ms"`
	OutputTaskID  string  `json:"output_task_id,omitempty"`
	OutputURL     string  `json:"output_url,omitempty"`
}

type DubbingProject struct {
	ID          string        `json:"id"`
	WorkspaceID string        `json:"workspace_id"`
	OwnerUserID string        `json:"owner_user_id"`
	Title       string        `json:"title"`
	Lines       []DubbingLine `json:"lines_json"`
	CreatedAt   time.Time     `json:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

type WordTimestamp struct {
	Word    string `json:"word"`
	StartMS int    `json:"start_ms"`
	EndMS   int    `json:"end_ms"`
}

type TranscriptSegment struct {
	ID      string          `json:"id"`
	Speaker string          `json:"speaker,omitempty"`
	Text    string          `json:"text"`
	StartMS int             `json:"start_ms"`
	EndMS   int             `json:"end_ms"`
	Words   []WordTimestamp `json:"words,omitempty"`
}

type Transcript struct {
	TaskID             string              `json:"task_id,omitempty"`
	ErrorMessage       string              `json:"error_message,omitempty"`
	ID                 string              `json:"id"`
	WorkspaceID        string              `json:"workspace_id"`
	OwnerUserID        string              `json:"owner_user_id"`
	Title              string              `json:"title"`
	SourceMediaURL     string              `json:"source_media_url"`
	Language           string              `json:"language"`
	Hotwords           []string            `json:"hotwords"`
	DiarizationEnabled bool                `json:"diarization_enabled"`
	Segments           []TranscriptSegment `json:"segments_json"`
	Status             string              `json:"status"`
	CreatedAt          time.Time           `json:"created_at"`
	UpdatedAt          time.Time           `json:"updated_at"`
}
