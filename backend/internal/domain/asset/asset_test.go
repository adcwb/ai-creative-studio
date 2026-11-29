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
}
