package application

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/modules/prompts"
)

type shotBatchInput struct {
	Kind               string   `json:"kind"`
	Mode               string   `json:"mode,omitempty"`
	ExpectedVersion    int      `json:"expected_version"`
	ShotIDs            []string `json:"shot_ids"`
	ModelConfigID      string   `json:"model_config_id"`
	ModelConfigVersion int64    `json:"model_config_version"`
	Ratio              string   `json:"ratio,omitempty"`
	Style              string   `json:"style,omitempty"`
	PlanDigest         string   `json:"plan_digest,omitempty"`
}

type shotBatchItem struct {
	ShotID          string               `json:"shot_id"`
	ReferenceID     string               `json:"reference_asset_id,omitempty"`
	References      []string             `json:"references,omitempty"`
	ImageReferences []string             `json:"image_references,omitempty"`
	Warnings        []string             `json:"warnings,omitempty"`
	Error           string               `json:"error,omitempty"`
	JobID           string               `json:"job_id,omitempty"`
	Quote           *RuntimeQuotePreview `json:"quote,omitempty"`
	input           CreativeJobInput
	libraryContext  string
	compiledInput   CreativeJobInput
}

func shotBatchPrompt(project Project, shot StoryboardShot, kind string) string {
	parts := []string{"镜头画面：" + shot.Description}
	clip := func(s string, size int) string {
		runes := []rune(strings.TrimSpace(s))
		return string(runes[:min(len(runes), size)])
	}
	if project.Script != nil {
		for index, scene := range project.Script.Scenes {
			if (shot.SceneID != "" && scene.ID == shot.SceneID) || (shot.SceneID == "" && shot.SceneIndex == index+1) {
				parts = append(parts, "场次："+clip(scene.Heading, 100), "场景上下文："+clip(scene.Action, 320))
				cast := []string{}
				for _, char := range project.Script.Characters {
					if char.Name != "" && strings.Contains(shot.Description+" "+shot.Dialogue+" "+scene.Action+" "+scene.Heading, char.Name) {
						cast = append(cast, char.Name+"："+clip(char.Description, 85))
					}
				}
				if len(cast) > 0 {
					parts = append(parts, "角色设定："+clip(strings.Join(cast, "；"), 260))
				}
				break
			}
		}
	}
	parts = append(parts, "项目："+clip(project.Title, 100), "项目简报："+clip(project.Brief, 180))
	parts = append(parts, fmt.Sprintf("景别：%s；运镜：%s。", shot.ShotSize, shot.CameraMovement))
	for _, field := range []struct{ label, value string }{
		{"构图", shot.Composition}, {"机位", shot.Angle}, {"光线", shot.Lighting}, {"调度", shot.Blocking}, {"连贯性", shot.Continuity}, {"表演", shot.Performance},
	} {
		if field.value != "" {
			parts = append(parts, field.label+"："+clip(field.value, 95))
		}
	}
	if kind == "video" {
		parts = append(parts, "以镜头画面和运镜为依据生成连贯动作。")
	}
	return clip(strings.Join(parts, "\n"), 2000)
}

func (s *FileStore) shotBatchPlan(r *http.Request, space string, project Project, in shotBatchInput, model ModelRequest) ([]shotBatchItem, error) {
	if project.Storyboard == nil || project.Kind == "image" || in.ExpectedVersion < 1 || len(in.ShotIDs) < 1 || len(in.ShotIDs) > len(project.Storyboard.Shots) {
		return nil, ErrInvalidProjectInput
	}
	if project.Version != in.ExpectedVersion {
		return nil, ErrVersionConflict
	}
	if project.StoryboardStale {
		return nil, projectInputError("当前分镜已过期，请核对剧本并更新分镜后再批量生成")
	}
	board := make(map[string]StoryboardShot, len(project.Storyboard.Shots))
	for _, shot := range project.Storyboard.Shots {
		board[shot.ID] = shot
	}
	state := s.media.Get(project.ID, space)
	adopted := make(map[string]string)
	for _, selection := range state.Selections {
		if asset, ok := mediaAsset(state, selection.AssetID); ok && asset.Kind == "image" && (asset.ShotID == "" || asset.ShotID == selection.ShotID) {
			adopted[selection.ShotID] = asset.ID
		}
	}
	seen := make(map[string]bool)
	items := make([]shotBatchItem, 0, len(in.ShotIDs))
	for _, id := range in.ShotIDs {
		shot, ok := board[id]
		if !ok || seen[id] {
			return nil, ErrInvalidProjectInput
		}
		seen[id] = true
		job := CreativeJobInput{Kind: in.Kind, ExpectedVersion: project.Version, ShotID: id, Prompt: shotBatchPrompt(project, shot, in.Kind), ModelRequest: model}
		item := shotBatchItem{ShotID: id}
		if in.Kind == "image" {
			job.ImageParameters = &prompts.Defaults{Kind: "general", Ratio: in.Ratio, Style: in.Style}
		}
		if in.Mode == "adopted_image" {
			job.ReferenceAssetID = adopted[id]
			item.ReferenceID = job.ReferenceAssetID
			caps := model.selectedCaps
			if job.ReferenceAssetID == "" {
				item.Error = "该镜头缺少已采用的镜头图"
			} else if caps.Provider != "gemini-video" && caps.Provider != "ark-video" && caps.Provider != "minimax-video" {
				item.Error = "当前模型接入不支持使用镜头图生成视频"
			} else if _, mime, err := s.media.file(project.ID, space, job.ReferenceAssetID, false, false); err != nil || (mime != "image/png" && mime != "image/jpeg") {
				item.Error = "已采用的镜头图不可用或格式不受支持"
			}
		}
		item.compiledInput = job
		for _, binding := range state.LibraryBindings {
			if binding.Kind == "voice" {
				continue
			}
			// Only use assets explicitly bound to this shot or identifiable in its context.
			if binding.ShotID != id && (binding.ShotID != "" || (binding.Kind != "style" && (binding.Name == "" || !strings.Contains(job.Prompt, binding.Name)))) {
				continue
			}
			if len(binding.MediaAssetIDs) == 0 {
				item.Warnings = append(item.Warnings, "缺少参考图："+binding.Name)
			}
			choice := libraryInputChoice{BindingID: binding.ID, Mode: "prompt_only"}
			if in.Mode == "references" {
				for _, id := range binding.MediaAssetIDs {
					withImage := libraryInputChoice{BindingID: binding.ID, Mode: "reference", MediaAssetIDs: []string{id}}
					if s.addShotBatchReference(r, project, &job, &item, withImage) {
						item.ImageReferences = append(item.ImageReferences, binding.Name)
						choice = withImage
						break
					}
				}
				if choice.Mode == "prompt_only" && len(binding.MediaAssetIDs) > 0 {
					item.Warnings = append(item.Warnings, "参考图不可用于本次生成："+binding.Name)
				}
			}
			if choice.Mode == "reference" || s.addShotBatchReference(r, project, &job, &item, choice) {
				item.References = append(item.References, binding.Name)
			} else {
				item.Warnings = append(item.Warnings, "参考资产无法用于本次提示："+binding.Name)
			}
		}
		if in.Mode == "references" && len(item.ImageReferences) == 0 {
			item.Error = "该镜头没有可用于当前模型的已绑定参考图"
		}
		if len(item.References) == 0 && in.Kind == "image" {
			item.Warnings = append(item.Warnings, "未找到可用的角色、场景或风格参考资产，将采用项目与分镜文字")
		}
		item.input = job
		items = append(items, item)
	}
	return items, nil
}

func (s *FileStore) addShotBatchReference(r *http.Request, project Project, job *CreativeJobInput, item *shotBatchItem, choice libraryInputChoice) bool {
	candidate := *job
	candidate.LibraryInputs = append(append([]libraryInputChoice(nil), job.LibraryInputs...), choice)
	caps := candidate.selectedCaps
	_, direction, err := s.compileLibraryInputs(r.Context(), project.ID, project.SpaceID, &candidate, caps)
	if err != nil {
		return false
	}
	if candidate.Kind == "image" && candidate.ReferenceAssetID != "" {
		if candidate.selection == nil || !s.runtime.imageReferenceSupported(*candidate.selection, caps.Provider, caps.Model) {
			return false
		}
		if _, mime, err := s.media.file(project.ID, project.SpaceID, candidate.ReferenceAssetID, false, false); err != nil || (mime != "image/png" && mime != "image/jpeg") {
			return false
		}
	}
	if s.validateCreativeControls(project.ID, project.SpaceID, candidate, caps) != nil {
		return false
	}
	job.LibraryInputs = candidate.LibraryInputs
	item.compiledInput, item.libraryContext = candidate, direction
	return true
}

func (s *FileStore) quoteShotBatchItem(r *http.Request, project Project, item shotBatchItem) *RuntimeQuotePreview {
	if s.execution == nil || s.execution.Quoter == nil {
		return nil
	}
	in := item.compiledInput
	job := CreativeJob{SpaceID: project.SpaceID, ProjectID: project.ID, Kind: in.Kind, ShotID: in.ShotID, Prompt: in.Prompt, Provider: in.selectedCaps.Provider, Model: in.selectedCaps.Model, RuntimeSelection: in.selection, ImageParameters: in.ImageParameters, ReferenceAssetID: in.ReferenceAssetID, ReferenceAssetIDs: in.ReferenceAssetIDs, LibraryInputContext: item.libraryContext, Source: ProjectInput{Title: project.Title, Brief: project.Brief}}
	req, err := s.creativeExecutionRequest(job)
	if err != nil {
		return nil
	}
	quote, err := s.execution.Quoter.QuoteExecution(r.Context(), req)
	units, currencyErr := CurrencyMinorUnits(quote.Currency)
	if err != nil || currencyErr != nil || quote.MaximumMinor <= 0 || quote.MaximumMinor > 9007199254740991 || quote.Evidence == "" || !quote.ExpiresAt.After(time.Now()) {
		return nil
	}
	return &RuntimeQuotePreview{Currency: quote.Currency, MaximumMinor: quote.MaximumMinor, MinorUnits: units, Source: quote.Evidence, ExpiresAt: quote.ExpiresAt, Contract: "studio-request-v1"}
}

func registerShotBatches(mux *http.ServeMux, s *FileStore) {
	mux.HandleFunc("POST /api/v1/projects/{id}/gateway-shot-batches", func(w http.ResponseWriter, r *http.Request) {
		space, key, ok := projectWriteScope(w, r)
		if !ok {
			return
		}
		var in shotBatchInput
		if !decodeProject(w, r, &in) {
			return
		}
		image := in.Kind == "image" && (in.Mode == "" || in.Mode == "references")
		video := in.Kind == "video" && (in.Mode == "text" || in.Mode == "adopted_image") && in.Ratio == "" && in.Style == ""
		if !image && !video {
			storeError(w, ErrInvalidProjectInput)
			return
		}
		if in.Kind == "image" {
			if in.Ratio == "" {
				in.Ratio = "16:9"
			}
			if in.Style == "" {
				in.Style = "natural"
			}
			if _, err := Normalize(Input{Kind: "general", Ratio: in.Ratio, Style: in.Style, Prompt: "validate image settings"}); err != nil {
				storeError(w, err)
				return
			}
		}
		model := ModelRequest{ModelConfigID: in.ModelConfigID, ModelConfigVersion: in.ModelConfigVersion}
		r = r.WithContext(context.WithValue(r.Context(), gatewayCreationKey{}, true))
		feature := operationFeature("creative", &CreativeJobInput{Kind: in.Kind, ShotID: "shot"})
		if in.Mode == "references" {
			feature = "image_edit"
		}
		if !resolveModelRequest(w, r, s, &model, in.Kind, feature) {
			return
		}
		scope, _ := r.Context().Value(authScopeKey{}).(authScope)
		project, err := s.GetProject(space, r.PathValue("id"))
		if err != nil {
			storeError(w, err)
			return
		}
		items, err := s.shotBatchPlan(r, space, project, in, model)
		if err != nil {
			storeError(w, err)
			return
		}
		type reviewedShot struct {
			Input     CreativeJobInput
			Direction string
			Error     string
		}
		inputs := make([]reviewedShot, len(items))
		for i := range items {
			inputs[i] = reviewedShot{items[i].compiledInput, items[i].libraryContext, items[i].Error}
		}
		digest, err := projectFingerprint("shot-batch:"+in.Mode, project.ID, inputs)
		if err != nil {
			storeError(w, err)
			return
		}
		if in.PlanDigest == "" {
			for i := range items {
				if items[i].Error == "" {
					items[i].Quote = s.quoteShotBatchItem(r, project, items[i])
				}
			}
			respond(w, 200, map[string]any{"plan_digest": digest, "model": model.selectedCaps.Model, "items": items})
			return
		}
		if in.PlanDigest != digest {
			storeError(w, ErrVersionConflict)
			return
		}
		if err = s.reserveShotBatch(space, key, digest); err != nil {
			storeError(w, err)
			return
		}
		accepted := false
		for i := range items {
			item := &items[i]
			if item.Error != "" {
				continue
			}
			childKey, _ := projectFingerprint("shot-batch-child", project.ID, []string{key, item.ShotID})
			item.input.consentActor = scope.UserID
			job, _, err := s.createCreativeJob(space, project.ID, childKey, item.input)
			if err != nil {
				item.Error = shotBatchError(err)
				continue
			}
			item.JobID = job.ID
			accepted = true
		}
		status := http.StatusOK
		if accepted {
			status = http.StatusAccepted
		}
		respond(w, status, map[string]any{"plan_digest": digest, "model": model.selectedCaps.Model, "items": items})
	})
}

func (s *FileStore) reserveShotBatch(space, key, digest string) error {
	c := s.creative
	c.mu.Lock()
	defer c.mu.Unlock()
	index := projectReceiptKey(space, "shot-batch:"+key)
	if previous, ok := c.data.Receipts[index]; ok {
		if previous.Fingerprint != digest {
			return ErrIdempotencyConflict
		}
		return nil
	}
	c.data.Receipts[index] = creativeReceipt{Fingerprint: digest}
	if err := c.saveLocked(); err != nil {
		delete(c.data.Receipts, index)
		return err
	}
	return nil
}

func shotBatchError(err error) string {
	switch {
	case errors.Is(err, ErrVersionConflict):
		return "项目已更新，请刷新后重新检查"
	case errors.Is(err, ErrProviderNotReady), errors.Is(err, ErrProviderChanged):
		return "生成模型暂不可用，请重新确认模型"
	case errors.Is(err, ErrInvalidProjectInput):
		return "镜头、参考素材或生成参数不可用"
	default:
		return "镜头未能入队，请检查模型与参考资产后重试"
	}
}
