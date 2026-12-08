package connectorapp

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type fakeDriver struct {
	meta connector.Meta
}

func (f *fakeDriver) Meta() connector.Meta { return f.meta }
func (f *fakeDriver) Status(_ context.Context, userSegment string, cfg connector.ConfigState) (connector.StatusReport, error) {
	return connector.StatusReport{
		Meta:              f.meta,
		Enabled:           cfg.Enabled,
		BinaryOverride:    cfg.BinaryOverride,
		Installed:         true,
		Version:           "1.0.0",
		AccountLabel:      userSegment,
		AuthIsolationMode: "per_user_dir",
	}, nil
}
func (f *fakeDriver) InstallOrUpgrade(_ context.Context, cfg connector.ConfigState) (connector.StatusReport, error) {
	return connector.StatusReport{Meta: f.meta, Enabled: cfg.Enabled, Installed: true, Version: "1.0.1"}, nil
}
func (f *fakeDriver) BeginAuth(_ context.Context, _ string, _ connector.ConfigState, _ connector.AuthBeginInput) (connector.AuthBeginResult, error) {
	return connector.AuthBeginResult{Status: "pending", AuthURL: "https://example.com/auth"}, nil
}
func (f *fakeDriver) CompleteAuth(_ context.Context, _ string, _ connector.ConfigState) (connector.AuthCompleteResult, error) {
	return connector.AuthCompleteResult{Status: "success", LoggedIn: true}, nil
}
func (f *fakeDriver) Logout(_ context.Context, _ string, _ connector.ConfigState) error { return nil }
func (f *fakeDriver) ListResources(_ context.Context, _ string, _ connector.ConfigState, q connector.ResourceQuery) (connector.ResourceListResult, error) {
	return connector.ResourceListResult{Items: []connector.ResourceItem{{ID: "res_1", Kind: q.Kind, Title: "Sample"}}}, nil
}
func (f *fakeDriver) ReadResource(_ context.Context, _ string, _ connector.ConfigState, id, _ string) (connector.ResourceContent, error) {
	return connector.ResourceContent{ID: id, Title: "Sample", Text: "Extracted content"}, nil
}
func (f *fakeDriver) PreparePublish(_ context.Context, _ connector.ConfigState, in connector.PublishPrepInput) (connector.PublishPrepPlan, error) {
	return connector.PublishPrepPlan{Title: in.Title, SpecCompatible: true}, nil
}

type fakeRegistry struct {
	order []string
	items map[string]Driver
}

func (r *fakeRegistry) List() []Driver {
	out := make([]Driver, 0, len(r.order))
	for _, k := range r.order {
		out = append(out, r.items[k])
	}
	return out
}

func (r *fakeRegistry) Get(code string) (Driver, bool) {
	d, ok := r.items[code]
	return d, ok
}

type memStore struct {
	mu    sync.RWMutex
	items map[string]connector.ConfigState
}

func (m *memStore) Get(code string) (connector.ConfigState, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.items[code]
	return v, ok
}

func (m *memStore) Upsert(st connector.ConfigState) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[st.Code] = st
	return nil
}

type fakeAudit struct {
	entries []iam.AuditLogEntry
}

func (a *fakeAudit) WriteAuditLog(_ context.Context, entry iam.AuditLogEntry) error {
	a.entries = append(a.entries, entry)
	return nil
}

type fakeID struct{}

func (fakeID) NewToken() (string, error) { return "tok_1234567890abcdef", nil }

func TestConnectorServiceRBACDisableAndAudit(t *testing.T) {
	reg := &fakeRegistry{
		order: []string{"douyin", "feishu"},
		items: map[string]Driver{
			"douyin": &fakeDriver{meta: connector.Meta{Code: "douyin", Name: "抖音"}},
			"feishu": &fakeDriver{meta: connector.Meta{Code: "feishu", Name: "飞书"}},
		},
	}
	store := &memStore{items: map[string]connector.ConfigState{}}
	audit := &fakeAudit{}
	svc := NewService(reg, store, fakeID{})
	svc.SetAuditWriter(audit)

	regular := iam.SubjectContext{UserID: "usr_designer"}
	admin := iam.SubjectContext{UserID: "usr_admin", Access: iam.EffectiveAccess{IsSuperAdmin: true}}

	if _, err := svc.InstallConnector(context.Background(), regular, "feishu"); err == nil {
		t.Fatalf("expected non-admin install to fail")
	}
	if _, err := svc.InstallConnector(context.Background(), admin, "feishu"); err != nil {
		t.Fatalf("admin install failed: %v", err)
	}
	if len(audit.entries) != 1 || audit.entries[0].Action != "agent.connector.install" {
		t.Fatalf("expected install audit log, got %+v", audit.entries)
	}

	disabled := false
	if _, err := svc.UpdateConnectorConfig(context.Background(), admin, "feishu", connector.UpdateConfigInput{Enabled: &disabled}); err != nil {
		t.Fatalf("disable connector failed: %v", err)
	}
	if _, err := svc.ListResources(context.Background(), regular, "feishu", connector.ResourceQuery{}); err == nil {
		t.Fatalf("expected disabled connector access to fail")
	} else {
		var cErr *connector.Error
		if !errors.As(err, &cErr) || cErr.Code != "connector_disabled" {
			t.Fatalf("expected connector_disabled, got %v", err)
		}
	}

	visible, err := svc.ListUserConnectors(context.Background(), regular)
	if err != nil || len(visible) != 1 || visible[0].Code != "douyin" {
		t.Fatalf("expected only enabled douyin connector visible, got %+v err=%v", visible, err)
	}
}
