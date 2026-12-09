package assetapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type memAssetStore struct {
	items    []asset.Asset
	versions map[string][]asset.AssetVersion
	sessions map[string]asset.UploadSession
	parts    map[string]map[int]asset.UploadPart
	nextSeq  int
}

func newMemAssetStore() *memAssetStore {
	return &memAssetStore{
		versions: map[string][]asset.AssetVersion{},
		sessions: map[string]asset.UploadSession{},
		parts:    map[string]map[int]asset.UploadPart{},
	}
}

func (m *memAssetStore) ListAssets(context.Context, string) ([]asset.Asset, error) {
	return m.items, nil
}

func (m *memAssetStore) CreateAsset(_ context.Context, a asset.Asset) (*asset.Asset, error) {
	m.items = append(m.items, a)
	return &a, nil
}

func (m *memAssetStore) GetAssetByID(_ context.Context, id string) (*asset.Asset, error) {
	for i := range m.items {
		if m.items[i].ID == id {
			c := m.items[i]
			return &c, nil
		}
	}
	return nil, nil
}

func (m *memAssetStore) GetAssetByMediaKey(_ context.Context, key string) (*asset.Asset, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(key), "/")
	mediaURL := "/api/v1/media/" + clean
	for i := range m.items {
		if m.items[i].StorageKey == clean || m.items[i].MediaURL == mediaURL {
			c := m.items[i]
			return &c, nil
		}
	}
	return nil, nil
}

func (m *memAssetStore) DeleteAsset(_ context.Context, id string) error {
	filtered := m.items[:0]
	for _, item := range m.items {
		if item.ID != id {
			filtered = append(filtered, item)
		}
	}
	m.items = filtered
	return nil
}

func (m *memAssetStore) CreateUploadSession(_ context.Context, s asset.UploadSession) (*asset.UploadSession, error) {
	m.sessions[s.ID] = s
	return &s, nil
}

func (m *memAssetStore) GetUploadSession(_ context.Context, uploadID string) (*asset.UploadSession, error) {
	s, ok := m.sessions[uploadID]
	if !ok {
		return nil, nil
	}
	return &s, nil
}

func (m *memAssetStore) ListUploadParts(_ context.Context, uploadID string) ([]asset.UploadPart, error) {
	pm := m.parts[uploadID]
	out := make([]asset.UploadPart, 0, len(pm))
	for _, p := range pm {
		out = append(out, p)
	}
	return out, nil
}

func (m *memAssetStore) UpsertUploadPart(_ context.Context, part asset.UploadPart) (*asset.UploadPart, error) {
	if m.parts[part.UploadID] == nil {
		m.parts[part.UploadID] = map[int]asset.UploadPart{}
	}
	m.parts[part.UploadID][part.PartNumber] = part
	return &part, nil
}

func (m *memAssetStore) UpdateUploadSessionStatus(_ context.Context, uploadID string, status asset.UploadStatus, updatedAt time.Time) error {
	s, ok := m.sessions[uploadID]
	if !ok {
		return nil
	}
	s.Status = status
	s.UpdatedAt = updatedAt
	m.sessions[uploadID] = s
	return nil
}

func (m *memAssetStore) CompleteUploadSession(_ context.Context, uploadID string, finalAsset asset.Asset, version asset.AssetVersion) (*asset.Asset, error) {
	m.items = append(m.items, finalAsset)
	m.versions[finalAsset.ID] = append(m.versions[finalAsset.ID], version)
	if s, ok := m.sessions[uploadID]; ok {
		s.Status = asset.UploadStatusCompleted
		s.AssetID = finalAsset.ID
		s.AssetVersion = version.Version
		m.sessions[uploadID] = s
	}
	return &finalAsset, nil
}

type memBlobTransfer struct {
	objects  map[string][]byte
	ctypes   map[string]string
	failStat bool
}

func newMemBlobTransfer() *memBlobTransfer {
	return &memBlobTransfer{
		objects: map[string][]byte{},
		ctypes:  map[string]string{},
	}
}

func (b *memBlobTransfer) PutStream(_ context.Context, key string, r io.Reader, contentType string) (BlobObjectInfo, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return BlobObjectInfo{}, err
	}
	b.objects[key] = data
	b.ctypes[key] = contentType
	return BlobObjectInfo{Key: key, ContentType: contentType, SizeBytes: int64(len(data))}, nil
}

func (b *memBlobTransfer) GetStream(_ context.Context, key string) (io.ReadCloser, error) {
	data, ok := b.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (b *memBlobTransfer) Stat(_ context.Context, key string) (BlobObjectInfo, error) {
	if b.failStat {
		return BlobObjectInfo{}, errors.New("storage unreadable")
	}
	data, ok := b.objects[key]
	if !ok {
		return BlobObjectInfo{}, os.ErrNotExist
	}
	return BlobObjectInfo{Key: key, ContentType: b.ctypes[key], SizeBytes: int64(len(data))}, nil
}

func (b *memBlobTransfer) Delete(_ context.Context, key string) error {
	delete(b.objects, key)
	delete(b.ctypes, key)
	return nil
}

type fakeWSChecker struct {
	allowed map[string]bool
}

func (f fakeWSChecker) CanAccessWorkspace(_ context.Context, _ iam.SubjectContext, workspaceID string) (bool, error) {
	return f.allowed[workspaceID], nil
}

func TestFiveLevelAssetVisibilityIsolation(t *testing.T) {
	svc := NewService(&memAssetStore{}, nil)
	ctx := context.Background()

	zhangsan := iam.SubjectContext{
		UserID:          "u_zhangsan",
		PrimaryDeptID:   "dept_v1",
		PrimaryDeptPath: "/root/brand/v1/",
		GroupIDs:        []string{"grp_1111"},
		Access: iam.EffectiveAccess{
			MaxDataScope: iam.ScopeAllPublic,
			PermissionSet: map[string]bool{
				PermissionAssetRead:   true,
				PermissionAssetWrite:  true,
				PermissionPublishDept: true,
			},
		},
	}
	lisiEcom := iam.SubjectContext{
		UserID:          "u_lisi",
		PrimaryDeptID:   "dept_ecom",
		PrimaryDeptPath: "/root/ecom/",
		GroupIDs:        []string{"grp_1111"},
		Access: iam.EffectiveAccess{
			MaxDataScope:  iam.ScopeAllPublic,
			PermissionSet: map[string]bool{PermissionAssetRead: true},
		},
	}

	grp := "grp_1111"
	_, err := svc.CreateAsset(ctx, zhangsan, CreateAssetInput{Kind: asset.KindCharacter, Name: "张三私人角色", ScopeCode: "self"})
	if err != nil {
		t.Fatalf("self create failed: %v", err)
	}
	_, err = svc.CreateAsset(ctx, zhangsan, CreateAssetInput{Kind: asset.KindProp, Name: "双十一共享道具", ScopeCode: "group", GroupID: &grp})
	if err != nil {
		t.Fatalf("group create failed: %v", err)
	}
	_, err = svc.CreateAsset(ctx, zhangsan, CreateAssetInput{Kind: asset.KindScene, Name: "视觉一部专有场景", ScopeCode: "dept"})
	if err != nil {
		t.Fatalf("dept create failed: %v", err)
	}
	// Public company publish blocked without publish_company
	if _, err := svc.CreateAsset(ctx, zhangsan, CreateAssetInput{Kind: asset.KindBrand, Name: "Logo", ScopeCode: "company"}); err == nil {
		t.Fatal("expected publish_company permission check")
	}

	// Lisi in Ecom + same grp_1111 can ONLY see group shared item (NOT Zhangsan self or dept_v1)
	visibleToLisi, err := svc.ListAssets(ctx, lisiEcom, "ws_default")
	if err != nil {
		t.Fatalf("ListAssets failed: %v", err)
	}
	if len(visibleToLisi) != 1 || visibleToLisi[0].Name != "双十一共享道具" {
		t.Fatalf("expected only group asset for Lisi, got %+v", visibleToLisi)
	}
}

func TestChunkedUploadResumeVerifyAndDelete(t *testing.T) {
	store := newMemAssetStore()
	blob := newMemBlobTransfer()
	svc := NewService(store, nil)
	svc.SetBlobTransfer(blob)
	svc.SetWorkspaceChecker(fakeWSChecker{allowed: map[string]bool{"ws_allowed": true}})

	ctx := context.Background()
	owner := iam.SubjectContext{
		UserID:        "u_owner",
		PrimaryDeptID: "dept_1",
		Access: iam.EffectiveAccess{
			MaxDataScope: iam.ScopeDept,
			PermissionSet: map[string]bool{
				PermissionAssetRead:  true,
				PermissionAssetWrite: true,
			},
		},
	}

	payload := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("AB"), 10)...) // 28 bytes
	sum := sha256.Sum256(payload)
	expectedHex := hex.EncodeToString(sum[:])

	// Cross-workspace init rejected with 403
	if _, err := svc.InitUpload(ctx, owner, InitUploadInput{
		WorkspaceID: "ws_forbidden",
		Kind:        asset.KindImage,
		Name:        "Forbidden",
		Filename:    "demo.png",
		TotalSize:   int64(len(payload)),
		ChunkSize:   16,
	}); err == nil {
		t.Fatal("expected 403 for forbidden workspace")
	}

	detail, err := svc.InitUpload(ctx, owner, InitUploadInput{
		WorkspaceID:    "ws_allowed",
		ScopeCode:      "self",
		Kind:           asset.KindImage,
		Name:           "品牌底图",
		Filename:       "poster.png",
		TotalSize:      int64(len(payload)),
		ChunkSize:      16,
		ExpectedSHA256: expectedHex,
	})
	if err != nil {
		t.Fatalf("InitUpload failed: %v", err)
	}
	if detail.Session.TotalParts != 2 {
		t.Fatalf("expected 2 parts, got %d", detail.Session.TotalParts)
	}

	// Wrong part SHA rejected
	if _, err := svc.UploadPart(ctx, owner, detail.Session.ID, 1, strings.Repeat("0", 64), bytes.NewReader(payload[:16])); err == nil {
		t.Fatal("expected part sha mismatch rejection")
	}

	// Upload part 1 & verify GetUpload resume list
	p1Sum := sha256.Sum256(payload[:16])
	if _, err := svc.UploadPart(ctx, owner, detail.Session.ID, 1, hex.EncodeToString(p1Sum[:]), bytes.NewReader(payload[:16])); err != nil {
		t.Fatalf("UploadPart 1 failed: %v", err)
	}
	resumed, err := svc.GetUpload(ctx, owner, detail.Session.ID)
	if err != nil || len(resumed.UploadedParts) != 1 || resumed.UploadedParts[0].PartNumber != 1 {
		t.Fatalf("expected 1 uploaded part on resume, got %+v err=%v", resumed, err)
	}

	// Upload part 2
	if _, err := svc.UploadPart(ctx, owner, detail.Session.ID, 2, "", bytes.NewReader(payload[16:])); err != nil {
		t.Fatalf("UploadPart 2 failed: %v", err)
	}

	// If Stat fails, CompleteUpload must NOT register an asset
	blob.failStat = true
	if _, err := svc.CompleteUpload(ctx, owner, detail.Session.ID); err == nil {
		t.Fatal("expected CompleteUpload failure when object Stat fails")
	}
	if len(store.items) != 0 {
		t.Fatalf("expected 0 registered assets when Stat failed, got %d", len(store.items))
	}

	// Recover Stat and complete upload
	blob.failStat = false
	created, err := svc.CompleteUpload(ctx, owner, detail.Session.ID)
	if err != nil {
		t.Fatalf("CompleteUpload failed: %v", err)
	}
	if created.ContentType != "image/png" || created.SHA256 != expectedHex || created.LockedVersion != 1 {
		t.Fatalf("unexpected created asset metadata: %+v", created)
	}
	if len(store.versions[created.ID]) != 1 {
		t.Fatalf("expected immutable version v1 recorded, got %+v", store.versions[created.ID])
	}
	// Temp part objects cleaned up; only final object remains
	if len(blob.objects) != 1 {
		t.Fatalf("expected only final object in blob store, got %d", len(blob.objects))
	}

	// Owner-scoped media key check denies unrelated user
	other := iam.SubjectContext{UserID: "u_other", PrimaryDeptID: "dept_2", Access: iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionAssetRead: true}}}
	if err := svc.AuthorizeMediaKey(ctx, other, created.StorageKey); err == nil {
		t.Fatal("expected other user denied on self-scoped uploaded media")
	}

	// DeleteAsset removes asset and blob object
	if err := svc.DeleteAsset(ctx, owner, created.ID); err != nil {
		t.Fatalf("DeleteAsset failed: %v", err)
	}
	if len(store.items) != 0 || len(blob.objects) != 0 {
		t.Fatalf("expected asset and blob deleted, items=%d blobs=%d", len(store.items), len(blob.objects))
	}
}

type fakeAssetMirror struct {
	called bool
	fail   bool
}

func (m *fakeAssetMirror) MirrorExternalMedia(_ context.Context, wsID, assetID, _ string) (MirroredMedia, error) {
	m.called = true
	if m.fail {
		return MirroredMedia{}, errors.New("expired link")
	}
	return MirroredMedia{
		MediaURL:    "/api/v1/media/assets/" + wsID + "/" + assetID + ".png",
		StorageKey:  "assets/" + wsID + "/" + assetID + ".png",
		SHA256:      strings.Repeat("a", 64),
		ContentType: "image/png",
		SizeBytes:   256,
	}, nil
}

func TestCreateAssetMirrorsExternalMediaURL(t *testing.T) {
	store := newMemAssetStore()
	svc := NewService(store, nil)
	mirror := &fakeAssetMirror{}
	svc.SetMediaMirror(mirror)

	actor := iam.SubjectContext{
		UserID:        "u_creator",
		PrimaryDeptID: "dept_brand",
		Access:        iam.EffectiveAccess{PermissionSet: map[string]bool{PermissionAssetWrite: true}},
	}
	created, err := svc.CreateAsset(context.Background(), actor, CreateAssetInput{
		WorkspaceID: "ws_1",
		ScopeCode:   "self",
		Kind:        asset.KindImage,
		Name:        "外链归档图像",
		MediaURL:    "https://oss.example.com/signed-temp.png",
	})
	if err != nil {
		t.Fatalf("CreateAsset with external mirror failed: %v", err)
	}
	if !mirror.called || !strings.HasPrefix(created.MediaURL, "/api/v1/media/assets/ws_1/") || created.StorageKey == "" {
		t.Fatalf("expected mirrored /api/v1/media asset, got %+v", created)
	}

	mirror.fail = true
	if _, err := svc.CreateAsset(context.Background(), actor, CreateAssetInput{
		WorkspaceID: "ws_1",
		ScopeCode:   "self",
		Kind:        asset.KindImage,
		Name:        "失效外链",
		MediaURL:    "https://oss.example.com/expired.png",
	}); err == nil {
		t.Fatal("expected CreateAsset to reject unmirrorable external URL")
	}
}
