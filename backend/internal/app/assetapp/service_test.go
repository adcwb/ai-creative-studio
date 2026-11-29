package assetapp

import (
	"context"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/asset"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type memAssetStore struct {
	items []asset.Asset
}

func (m *memAssetStore) ListAssets(context.Context, string) ([]asset.Asset, error) {
	return m.items, nil
}

func (m *memAssetStore) CreateAsset(_ context.Context, a asset.Asset) (*asset.Asset, error) {
	m.items = append(m.items, a)
	return &a, nil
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
