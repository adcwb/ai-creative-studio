package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/catalogapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
)

type fakeWorkerStore struct {
	queued    []*catalog.Task
	renewed   bool
	completed []catalogapp.CompleteTaskInput
}

func (f *fakeWorkerStore) ClaimNextTask(_ context.Context, _ string, _ time.Duration, _ time.Time) (*catalog.Task, error) {
	if len(f.queued) == 0 {
		return nil, nil
	}
	next := f.queued[0]
	f.queued = f.queued[1:]
	return next, nil
}

func (f *fakeWorkerStore) RenewTaskLease(context.Context, string, string, time.Duration, time.Time) error {
	f.renewed = true
	return nil
}

func (f *fakeWorkerStore) CompleteTask(_ context.Context, input catalogapp.CompleteTaskInput, _ time.Time) error {
	f.completed = append(f.completed, input)
	return nil
}

func (f *fakeWorkerStore) ReclaimExpiredLeases(context.Context, time.Time) (int, error) {
	return 0, nil
}

func TestWorkerConcurrencyBounds(t *testing.T) {
	for _, v := range []string{"-1", "0", "17", "1.5", "x", "9999999999999999999999"} {
		if _, e := workerConcurrency(v); e == nil {
			t.Fatalf("accepted %q", v)
		}
	}
	for v, want := range map[string]int{"": 2, "1": 1, "16": 16} {
		got, e := workerConcurrency(v)
		if e != nil || got != want {
			t.Fatalf("%q %d %v", v, got, e)
		}
	}
}

func TestWorkerClaimsRenewsAndCompletesTask(t *testing.T) {
	store := &fakeWorkerStore{
		queued: []*catalog.Task{
			{ID: "tsk_101", WorkspaceID: "ws_demo", SlotCode: "canvas.image_fast"},
		},
	}
	worked, err := processNextTask(context.Background(), store, time.Now().UTC())
	if err != nil || !worked {
		t.Fatalf("processNextTask failed: worked=%v err=%v", worked, err)
	}
	if !store.renewed || len(store.completed) != 1 || !store.completed[0].Succeeded {
		t.Fatalf("expected lease renewal and completion ledger entry, got %+v", store)
	}
}

type fakeExecutionResolver struct {
	slot *catalogapp.ResolvedSlotExecution
	err  error
}

func (f *fakeExecutionResolver) ResolveTaskExecution(context.Context, string, *string) (*catalogapp.ResolvedSlotExecution, error) {
	return f.slot, f.err
}

func TestWorkerLiveImageExecutionSuccessAndFailure(t *testing.T) {
	t.Run("success records media_url and output_url", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"data":[{"url":"https://cdn.example.com/generated-1.png"}]}`))
		}))
		defer srv.Close()

		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_live",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload: map[string]any{
						"prompt":       "极简钛金属音响",
						"aspect_ratio": "16:9",
						"resolution":   "1k",
					},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "canvas.image_fast",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: srv.URL + "/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		executor := buildLiveTaskExecutor(resolver, srv.Client())
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked {
			t.Fatalf("processNextTaskWithExecutor failed: worked=%v err=%v", worked, err)
		}
		if len(store.completed) != 1 || !store.completed[0].Succeeded {
			t.Fatalf("expected succeeded completion, got %+v", store.completed)
		}
		res := store.completed[0].Result
		if res["media_url"] != "https://cdn.example.com/generated-1.png" || res["output_url"] != "https://cdn.example.com/generated-1.png" {
			t.Fatalf("unexpected task result: %+v", res)
		}
	})

	t.Run("upstream error marks task failed", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_fail",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload:     map[string]any{"prompt": "test failure"},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode:   "canvas.image_fast",
				Provider:   catalog.Provider{Protocol: catalog.ProtocolOpenAIChat, BaseURL: srv.URL + "/v1"},
				APIKey:     "sk-live-test",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		executor := buildLiveTaskExecutor(resolver, srv.Client())
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked {
			t.Fatalf("expected clean failure handling, got worked=%v err=%v", worked, err)
		}
		if len(store.completed) != 1 || store.completed[0].Succeeded {
			t.Fatalf("expected Succeeded=false on upstream failure, got %+v", store.completed)
		}
		if store.completed[0].ErrorCode != "upstream_generation_failed" {
			t.Fatalf("unexpected ErrorCode: %q", store.completed[0].ErrorCode)
		}
	})

	t.Run("encrypted credential without worker KEK fails visibly instead of returning bin stub", func(t *testing.T) {
		store := &fakeWorkerStore{
			queued: []*catalog.Task{
				{
					ID:          "tsk_img_nokek",
					WorkspaceID: "ws_demo",
					SlotCode:    "canvas.image_fast",
					Payload:     map[string]any{"prompt": "test missing kek"},
				},
			},
		}
		resolver := &fakeExecutionResolver{
			slot: &catalogapp.ResolvedSlotExecution{
				SlotCode: "canvas.image_fast",
				Provider: catalog.Provider{
					Protocol:      catalog.ProtocolOpenAIChat,
					BaseURL:       "https://dashscope.aliyuncs.com/compatible-mode/v1",
					HasCredential: true,
				},
				APIKey:     "",
				Model:      catalog.Model{ModelCode: "qwen-image-3.0-pro"},
				Capability: catalog.ModelCapability{Modality: catalog.ModalityImageGeneration},
			},
		}
		executor := buildLiveTaskExecutor(resolver, http.DefaultClient)
		worked, err := processNextTaskWithExecutor(context.Background(), store, executor, time.Now().UTC())
		if err != nil || !worked {
			t.Fatalf("expected clean failure handling, got worked=%v err=%v", worked, err)
		}
		if len(store.completed) != 1 || store.completed[0].Succeeded {
			t.Fatalf("expected Succeeded=false when KEK missing, got %+v", store.completed)
		}
		if store.completed[0].ErrorCode != "upstream_generation_failed" {
			t.Fatalf("unexpected ErrorCode: %q", store.completed[0].ErrorCode)
		}
		if !strings.Contains(store.completed[0].ErrorMessage, "STUDIO_KEK_BASE64") {
			t.Fatalf("expected ErrorMessage to mention STUDIO_KEK_BASE64, got %q", store.completed[0].ErrorMessage)
		}
		if store.completed[0].Result != nil {
			t.Fatalf("expected no stub result on KEK failure, got %+v", store.completed[0].Result)
		}
	})
}
