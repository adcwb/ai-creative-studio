package asset

import "testing"

func TestValidateAssetScopesAndKinds(t *testing.T) {
	a := Asset{
		Kind:      KindBrand,
		ScopeCode: "company",
		Name:      "品牌标准字标",
		MediaURL:  "s3://studio/assets/logo.png",
	}
	if err := ValidateAsset(&a); err != nil {
		t.Fatalf("expected valid asset, got %v", err)
	}
	if a.ScopeLevel != 5 || a.LockedVersion != 1 {
		t.Fatalf("unexpected normalized asset: %+v", a)
	}

	img := Asset{
		Kind:      KindImage,
		ScopeCode: "self",
		Name:      "渲染成片主图",
		MediaURL:  "s3://studio/assets/render.png",
	}
	if err := ValidateAsset(&img); err != nil {
		t.Fatalf("expected valid image asset, got %v", err)
	}
}
