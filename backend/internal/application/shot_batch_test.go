package application

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adcwb/ai-creative-studio/backend/internal/modules/library"
)

func TestShotBatchPlanPinsSceneAndProjectAndRejectsStaleInputs(t *testing.T) {
	s := testStore(t)
	p := boardProject(t, s)
	shot := p.Storyboard.Shots[0]
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	in := shotBatchInput{Kind: "image", ExpectedVersion: p.Version, ShotIDs: []string{shot.ID}, Ratio: "16:9", Style: "natural"}
	model := ModelRequest{}
	items, err := s.shotBatchPlan(request, p.SpaceID, p, in, model)
	if err != nil || len(items) != 1 || items[0].input.ExpectedVersion != p.Version || items[0].input.ShotID != shot.ID {
		t.Fatalf("incorrect plan: %+v, %v", items, err)
	}
	for _, expected := range []string{p.Title, p.Brief, shot.Description, p.Script.Scenes[shot.SceneIndex-1].Heading} {
		if !strings.Contains(items[0].input.Prompt, expected) {
			t.Fatalf("missing shot context %q in %q", expected, items[0].input.Prompt)
		}
	}
	in.Kind, in.Mode = "video", "adopted_image"
	items, err = s.shotBatchPlan(request, p.SpaceID, p, in, model)
	if err != nil || items[0].Error == "" || items[0].input.ReferenceAssetID != "" {
		t.Fatalf("shot without an adopted image was eligible: %+v, %v", items, err)
	}
	in.Mode = "text"
	items, err = s.shotBatchPlan(request, p.SpaceID, p, in, model)
	if err != nil || items[0].Error != "" || items[0].input.ReferenceAssetID != "" {
		t.Fatalf("text video should be eligible without an image: %+v, %v", items, err)
	}
	in.ShotIDs = []string{shot.ID, shot.ID}
	if _, err = s.shotBatchPlan(request, p.SpaceID, p, in, model); !errors.Is(err, ErrInvalidProjectInput) {
		t.Fatalf("duplicate accepted: %v", err)
	}
	in.ShotIDs, in.ExpectedVersion = []string{shot.ID}, p.Version-1
	if _, err = s.shotBatchPlan(request, p.SpaceID, p, in, model); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("outdated project version accepted: %v", err)
	}
	in.ExpectedVersion, p.StoryboardStale = p.Version, true
	if _, err = s.shotBatchPlan(request, p.SpaceID, p, in, model); !errors.Is(err, ErrInvalidProjectInput) {
		t.Fatalf("stale storyboard accepted: %v", err)
	}
}

func TestShotBatchVideoUsesOnlyTheAdoptedImageForItsShot(t *testing.T) {
	s := testStore(t)
	p := boardProject(t, s)
	shots := p.Storyboard.Shots
	state, err := s.media.AddAsset(p.ID, p.SpaceID, "video-image-upload", "Adopted frame", "shot", "", shots[0].ID, "uploaded", syntheticCreativePNG(), "image/png")
	if err != nil {
		t.Fatal(err)
	}
	asset := state.Assets[0]
	decision := ProductionDecision{ExpectedVersion: state.Version, Action: "select", AssetID: asset.ID, ShotID: shots[0].ID, Text: "Approved for the first shot"}
	projectHTTP(t, s, http.MethodPost, "/projects/"+p.ID+"/media/decisions?space_id="+p.SpaceID, "video-image-adopt", projectJSON(t, decision), http.StatusOK)
	in := shotBatchInput{Kind: "video", Mode: "adopted_image", ExpectedVersion: p.Version, ShotIDs: []string{shots[0].ID, shots[1].ID}}
	model := ModelRequest{selectedCaps: Capabilities{Provider: "gemini-video", Mode: "real", Ready: true}}
	items, err := s.shotBatchPlan(httptest.NewRequest(http.MethodPost, "/", nil), p.SpaceID, p, in, model)
	if err != nil || items[0].ReferenceID != asset.ID || items[0].Error != "" || items[1].ReferenceID != "" || items[1].Error == "" {
		t.Fatalf("wrong adopted image eligibility: %+v, %v", items, err)
	}
}

func TestShotBatchReferencesRespectTheFixedAssetAuthorization(t *testing.T) {
	s := testStore(t)
	p, asset, binding, references := inputLibraryFixture(t, s, "style", library.Card{Name: "Moonlight style", Description: "A cool blue palette", ProhibitedChanges: []string{}, Style: &library.Style{Palette: "Blue and gray"}})
	p.Storyboard = &Storyboard{Shots: []StoryboardShot{{ID: "shot-1", Description: "Boat crossing the river", ShotSize: "wide", CameraMovement: "static"}}}
	in := shotBatchInput{Kind: "image", Mode: "references", ExpectedVersion: p.Version, ShotIDs: []string{"shot-1"}, Ratio: "16:9", Style: "natural"}
	model := ModelRequest{selection: &RuntimeSelection{}, selectedCaps: Capabilities{Provider: "openai-images", Mode: "real", Ready: true}}
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	items, err := s.shotBatchPlan(r, p.SpaceID, p, in, model)
	if err != nil || items[0].Error == "" || len(items[0].ImageReferences) != 0 {
		t.Fatalf("an unauthorized reference was eligible: %+v, %v", items, err)
	}
	inputLibraryGrant(t, s, asset, 0, "batch-reference-grant", "prompt_context", "image_reference")
	items, err = s.shotBatchPlan(r, p.SpaceID, p, in, model)
	if err != nil || items[0].Error != "" || items[0].compiledInput.ReferenceAssetID != references[0] || items[0].input.LibraryInputs[0].BindingID != binding || !strings.Contains(items[0].libraryContext, "Blue and gray") {
		t.Fatalf("authorized fixed reference was omitted: %+v, %v", items, err)
	}
}
