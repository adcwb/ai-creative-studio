package main

import (
	"context"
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
