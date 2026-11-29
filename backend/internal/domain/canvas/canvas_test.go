package canvas

import "testing"

func TestValidateMultiModelRequestAndNonDestructiveLayers(t *testing.T) {
	if err := ValidateMultiModelRequest(MultiModelGenerateRequest{
		Prompt: "Product hero shot",
		Targets: []ModelTarget{
			{SlotCode: "canvas.image_fast"},
			{SlotCode: "canvas.image_hq"},
		},
	}); err != nil {
		t.Fatalf("expected valid 2-model request, got %v", err)
	}

	// Reject 5 concurrent targets
	if err := ValidateMultiModelRequest(MultiModelGenerateRequest{
		Prompt:  "too many",
		Targets: make([]ModelTarget, 5),
	}); err == nil {
		t.Fatal("expected error for >4 concurrent model targets")
	}

	layers, err := ValidatePosterLayers([]PosterLayer{
		{ID: "lyr_title", Kind: "text", Text: "新品上市", X: 40, Y: 40, Width: 300, Height: 60, FontSize: 36, ZIndex: 2},
		{ID: "lyr_logo", Kind: "logo", AssetURL: "s3://brand/logo.png", X: 20, Y: 20, Width: 80, Height: 40, Locked: true, ZIndex: 3},
	})
	if err != nil {
		t.Fatalf("expected valid poster layers, got %v", err)
	}

	merged := MergePosterLayersNonDestructive(map[string]any{
		"original_asset_url": "s3://renders/base-1024.png",
		"seed":               42,
	}, layers)
	if merged["original_asset_url"] != "s3://renders/base-1024.png" || merged["seed"] != 42 {
		t.Fatalf("base image metadata must remain intact, got %#v", merged)
	}
}
