package catalog

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidateRequestAgainstSpec_StrictBoundaries(t *testing.T) {
	spec := CapabilitySpec{
		Modality:            ModalityImageGeneration,
		AspectRatios:        []string{"1:1", "16:9"},
		Resolutions:         []string{"1K", "2K"},
		MaxReferenceImages:  2,
		SupportsInpaintMask: false,
		MaxPromptChars:      20,
	}

	// Valid request passes
	err := ValidateRequestAgainstSpec(spec, TaskRequestParams{
		Prompt:              "Cyberpunk skyline",
		AspectRatio:         "16:9",
		Resolution:          "2K",
		ReferenceImageCount: 2,
	})
	if err != nil {
		t.Fatalf("expected valid request to pass, got %v", err)
	}

	cases := []struct {
		name  string
		req   TaskRequestParams
		field string
	}{
		{
			name:  "prompt too long never silently truncated",
			req:   TaskRequestParams{Prompt: strings.Repeat("画", 21)},
			field: "prompt",
		},
		{
			name:  "unsupported aspect ratio",
			req:   TaskRequestParams{Prompt: "ok", AspectRatio: "21:9"},
			field: "aspect_ratio",
		},
		{
			name:  "unsupported resolution",
			req:   TaskRequestParams{Prompt: "ok", Resolution: "4K"},
			field: "resolution",
		},
		{
			name:  "too many reference images",
			req:   TaskRequestParams{Prompt: "ok", ReferenceImageCount: 3},
			field: "reference_image_count",
		},
		{
			name:  "inpaint mask unsupported",
			req:   TaskRequestParams{Prompt: "ok", RequiresInpaintMask: true},
			field: "requires_inpaint_mask",
		},
		{
			name:  "first last frame unsupported",
			req:   TaskRequestParams{Prompt: "ok", RequiresFirstLastFrame: true},
			field: "requires_first_last_frame",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateRequestAgainstSpec(spec, tc.req)
			var catErr *Error
			if !errors.As(err, &catErr) {
				t.Fatalf("expected *catalog.Error, got %v", err)
			}
			if catErr.HTTPStatus != 400 || catErr.Code != "capability_constraint_violation" {
				t.Fatalf("unexpected error status/code: %d / %s", catErr.HTTPStatus, catErr.Code)
			}
			if catErr.Field != tc.field {
				t.Fatalf("expected field %q, got %q", tc.field, catErr.Field)
			}
		})
	}
}

func TestSelectHealthyNode(t *testing.T) {
	now := time.Now().UTC()
	fresh := now.Add(-10 * time.Second)
	stale := now.Add(-2 * time.Minute)

	nodes := []ComputeNode{
		{ID: "n1", Status: NodeStatusOnline, LastHeartbeatAt: &stale, MaxSlots: 2, ActiveLeases: 0, SupportedEngines: []string{"comfyui"}},
		{ID: "n2", Status: NodeStatusOnline, LastHeartbeatAt: &fresh, MaxSlots: 2, ActiveLeases: 2, SupportedEngines: []string{"comfyui"}},
		{ID: "n3", Status: NodeStatusOnline, LastHeartbeatAt: &fresh, MaxSlots: 4, ActiveLeases: 1, SupportedEngines: []string{"comfyui"}},
	}

	picked, err := SelectHealthyNode(nodes, "comfyui", now)
	if err != nil {
		t.Fatalf("expected healthy node, got %v", err)
	}
	if picked.ID != "n3" {
		t.Fatalf("expected n3, got %s", picked.ID)
	}

	if _, err := SelectHealthyNode(nodes, "musetalk_1_5", now); err == nil {
		t.Fatal("expected unavailable error when no node supports engine")
	}
}

func TestValidateProviderInput_TimeoutBounds(t *testing.T) {
	if err := ValidateProviderInput("autodl_art", "AutoDL.Art ComfyUI", ProtocolAutoDLComfyUI, "https://www.autodl.art", 5, 1800000); err != nil {
		t.Fatalf("expected 1800000ms timeout valid, got %v", err)
	}
	if err := ValidateProviderInput("autodl_art", "AutoDL.Art ComfyUI", ProtocolAutoDLComfyUI, "https://www.autodl.art", 5, 3600001); err == nil {
		t.Fatal("expected 3600001ms timeout rejected")
	}
	if err := ValidateProviderInput("autodl_art", "AutoDL.Art ComfyUI", ProtocolAutoDLComfyUI, "https://www.autodl.art", 5, 999); err == nil {
		t.Fatal("expected 999ms timeout rejected")
	}
}
