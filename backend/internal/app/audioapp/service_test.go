package audioapp

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/audio"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type seqAudioID struct {
	mu sync.Mutex
	n  int
}

func (g *seqAudioID) NewToken() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.n++
	return fmt.Sprintf("%016d", g.n), nil
}

type fakeAudioStore struct {
	mu          sync.Mutex
	voices      map[string]audio.VoiceProfile
	projects    map[string]audio.DubbingProject
	transcripts map[string]audio.Transcript
}

func newFakeAudioStore() *fakeAudioStore {
	return &fakeAudioStore{
		voices:      map[string]audio.VoiceProfile{},
		projects:    map[string]audio.DubbingProject{},
		transcripts: map[string]audio.Transcript{},
	}
}

func (f *fakeAudioStore) ListVoices(context.Context, string, string) ([]audio.VoiceProfile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []audio.VoiceProfile
	for _, v := range f.voices {
		out = append(out, v)
	}
	return out, nil
}
func (f *fakeAudioStore) GetVoice(_ context.Context, id string) (*audio.VoiceProfile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.voices[id]
	if !ok {
		return nil, audio.ErrNotFound("not found")
	}
	return &v, nil
}
func (f *fakeAudioStore) CreateVoice(_ context.Context, v audio.VoiceProfile) (*audio.VoiceProfile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.voices[v.ID] = v
	return &v, nil
}
func (f *fakeAudioStore) DeleteVoice(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.voices, id)
	return nil
}
func (f *fakeAudioStore) ListDubbingProjects(context.Context, string) ([]audio.DubbingProject, error) {
	return nil, nil
}
func (f *fakeAudioStore) GetDubbingProject(_ context.Context, id string) (*audio.DubbingProject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.projects[id]
	if !ok {
		return nil, audio.ErrNotFound("not found")
	}
	return &p, nil
}
func (f *fakeAudioStore) CreateDubbingProject(_ context.Context, p audio.DubbingProject) (*audio.DubbingProject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.projects[p.ID] = p
	return &p, nil
}
func (f *fakeAudioStore) UpdateDubbingProject(_ context.Context, p audio.DubbingProject) (*audio.DubbingProject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.projects[p.ID] = p
	return &p, nil
}
func (f *fakeAudioStore) ListTranscripts(context.Context, string) ([]audio.Transcript, error) {
	return nil, nil
}
func (f *fakeAudioStore) GetTranscript(_ context.Context, id string) (*audio.Transcript, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tr, ok := f.transcripts[id]
	if !ok {
		return nil, audio.ErrNotFound("not found")
	}
	return &tr, nil
}
func (f *fakeAudioStore) CreateTranscript(_ context.Context, tr audio.Transcript) (*audio.Transcript, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.transcripts[tr.ID] = tr
	return &tr, nil
}
func (f *fakeAudioStore) UpdateTranscriptSegments(_ context.Context, id string, segs []audio.TranscriptSegment) (*audio.Transcript, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tr := f.transcripts[id]
	tr.Segments = segs
	f.transcripts[id] = tr
	return &tr, nil
}

type fakeAudioDisp struct{}

func (fakeAudioDisp) DispatchTask(context.Context, iam.SubjectContext, TaskDispatchRequest) (string, error) {
	return "tsk_audio_1", nil
}

func TestAudioService_CloneDubbingAndSubtitleExport(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newFakeAudioStore(), fakeAudioDisp{}, &seqAudioID{})
	actor := iam.SubjectContext{
		UserID:        "usr_dir",
		PrimaryDeptID: "dept_drama",
		Access:        iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionWorkspaceWrite: true}},
	}

	v, err := svc.CloneVoice(ctx, actor, CloneVoiceInput{
		WorkspaceID:          "ws_1",
		Name:                 "古风女主音色",
		Engine:               "cosyvoice",
		ReferenceAudioURL:    "s3://voice/heroine.wav",
		ReferenceDurationSec: 9.2,
		Scope:                "dept",
	})
	if err != nil || v.Engine != "cosyvoice_2" {
		t.Fatalf("CloneVoice failed: err=%v voice=%+v", err, v)
	}

	proj, err := svc.CreateDubbingProject(ctx, actor, CreateDubbingProjectInput{
		WorkspaceID: "ws_1",
		Title:       "第一集对白",
		Lines: []audio.DubbingLine{
			{ID: "ln_1", CharacterName: "女主", VoiceID: v.ID, Text: "天色已晚，我们出发吧。", Speed: 1.0, PauseMS: 200},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID, updatedProj, err := svc.SynthesizeDubbingLine(ctx, actor, proj.ID, "ln_1")
	if err != nil || taskID != "tsk_audio_1" || updatedProj.Lines[0].OutputTaskID != "tsk_audio_1" {
		t.Fatalf("SynthesizeDubbingLine failed: %v", err)
	}

	tr, _, err := svc.CreateTranscript(ctx, actor, CreateTranscriptInput{
		WorkspaceID:        "ws_1",
		Title:              "采访录音",
		SourceMediaURL:     "s3://audio/interview.mp4",
		DiarizationEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tr.Status != "queued" || tr.TaskID == "" {
		t.Fatalf("unexpected transcript: %+v", tr)
	}
	tr.Status = "ready"
	if _, err = svc.store.CreateTranscript(ctx, *tr); err != nil {
		t.Fatal(err)
	}
	_, err = svc.UpdateTranscriptSegments(ctx, actor, tr.ID, []audio.TranscriptSegment{
		{ID: "s1", Speaker: "主持人", Text: "大家好。", StartMS: 100, EndMS: 1200},
	})
	if err != nil {
		t.Fatal(err)
	}
	vtt, _, err := svc.ExportSubtitles(ctx, actor, tr.ID, "vtt")
	if err != nil || !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "<v 主持人>大家好。") {
		t.Fatalf("unexpected VTT export:\n%s", vtt)
	}
}

func TestUnconfiguredASRDoesNotCreateReadyTranscript(t *testing.T) {
	store := newFakeAudioStore()
	svc := NewService(store, nil, &seqAudioID{})
	actor := iam.SubjectContext{UserID: "director", Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionWorkspaceWrite: true}}}
	tr, _, err := svc.CreateTranscript(context.Background(), actor, CreateTranscriptInput{Title: "Test", SourceMediaURL: "demo.mp4"})
	if err == nil || tr != nil || len(store.transcripts) != 0 {
		t.Fatal("unexpected transcript without dispatcher")
	}
}
