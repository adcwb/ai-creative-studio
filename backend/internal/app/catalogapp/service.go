package catalogapp

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/catalog"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

const (
	PermissionCatalogManage  = "catalog:model:manage"
	PermissionCatalogExecute = "catalog:model:execute"
	defaultLeaseTTL          = 5 * time.Minute
)

// ResolvedSlotView describes a semantic slot plus active model capability details for clients/runtimes.
type ResolvedSlotView struct {
	AsyncSupported bool                      `json:"async_supported"`
	Binding        catalog.SlotBinding       `json:"binding"`
	Primary        *catalog.ModelCapability  `json:"primary,omitempty"`
	Candidates     []catalog.ModelCapability `json:"candidates,omitempty"`
	Fallback       *catalog.ModelCapability  `json:"fallback,omitempty"`
	ProviderCode   string                    `json:"provider_code,omitempty"`
	ModelCode      string                    `json:"model_code,omitempty"`
}

// ResolvedSlotExecution holds decrypted upstream provider connection details for server/runtime callers only.
type ResolvedSlotExecution struct {
	SlotCode   string
	Provider   catalog.Provider
	APIKey     string
	Model      catalog.Model
	Capability catalog.ModelCapability
}

// Service implements T-201 four-layer catalog, compute pool, slot routing, and task lease orchestration.
type Service struct {
	store             Store
	cipher            SecretCipher
	providerProber    ProviderProber
	nodeProber        NodeProber
	idGen             IDGenerator
	audit             AuditWriter
	workspaceChecker  WorkspaceAccessChecker
	authorizeAssetKey func(context.Context, iam.SubjectContext, string) error
	now               func() time.Time
}

func NewService(store Store, cipher SecretCipher, providerProber ProviderProber, nodeProber NodeProber, idGen IDGenerator) *Service {
	return &Service{
		store:          store,
		cipher:         cipher,
		providerProber: providerProber,
		nodeProber:     nodeProber,
		idGen:          idGen,
		now:            func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) SetWorkspaceChecker(checker WorkspaceAccessChecker) {
	s.workspaceChecker = checker
}

func (s *Service) checkWorkspaceAccess(ctx context.Context, actor iam.SubjectContext, workspaceID string) error {
	if s.workspaceChecker == nil || actor.Access.IsSuperAdmin {
		return nil
	}
	ws := strings.TrimSpace(workspaceID)
	if ws == "" {
		return nil
	}
	ok, err := s.workspaceChecker.CanAccessWorkspace(ctx, actor, ws)
	if err != nil {
		return err
	}
	if !ok {
		return iam.NewError(403, "permission_denied", "当前账号无权访问目标工作空间")
	}
	return nil
}

// SetAuditWriter attaches an optional audit log sink for catalog governance actions.
func (s *Service) SetAssetMediaAuthorizer(authorize func(context.Context, iam.SubjectContext, string) error) {
	s.authorizeAssetKey = authorize
}

func (s *Service) authorizeModelReferences(ctx context.Context, actor iam.SubjectContext, workspaceID string, extra map[string]any) error {
	refs, _ := extra["reference_urls"].([]string)
	if values, ok := extra["reference_urls"].([]any); ok {
		for _, value := range values {
			if ref, ok := value.(string); ok {
				refs = append(refs, ref)
			}
		}
	}
	if src, ok := extra["source_image_url"].(string); ok && !slices.Contains(refs, src) {
		refs = append(refs, src)
	}
	for _, ref := range refs {
		key, local := strings.CutPrefix(strings.TrimSpace(ref), "/api/v1/media/")
		if !local {
			continue
		}
		if key != path.Clean(key) || strings.ContainsAny(key, "\\?#") {
			return catalog.ErrInvalidInput("reference_urls", "参考图地址无效")
		}
		parts := strings.Split(key, "/")
		if len(parts) == 3 && parts[0] == "outputs" && parts[1] == workspaceID {
			taskID := strings.TrimSuffix(parts[2], path.Ext(parts[2]))
			task, err := s.GetTaskForWorkspace(ctx, actor, workspaceID, taskID)
			if err == nil && task != nil && task.WorkspaceID == workspaceID && task.Status == catalog.TaskSucceeded &&
				(task.Result["storage_key"] == key || task.Result["media_url"] == ref) {
				continue
			}
		}
		if len(parts) == 4 && parts[0] == "assets" && s.authorizeAssetKey != nil {
			if err := s.authorizeAssetKey(ctx, actor, key); err == nil {
				continue
			}
		}
		return iam.NewError(403, "permission_denied", "无法使用该工作区参考图")
	}
	return nil
}

func (s *Service) SetAuditWriter(audit AuditWriter) {
	s.audit = audit
}

func (s *Service) recordAudit(ctx context.Context, actor iam.SubjectContext, action, targetType, targetID string, meta map[string]any) {
	if s.audit == nil {
		return
	}
	id, err := s.newID("aud_")
	if err != nil {
		return
	}
	_ = s.audit.WriteAuditLog(ctx, iam.AuditLogEntry{
		ID:          id,
		ActorUserID: actor.UserID,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		Metadata:    meta,
		CreatedAt:   s.now(),
	})
}

func requireManageCatalog(actor iam.SubjectContext) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录后才能操作模型与算力目录")
	}
	if !iam.HasPermission(actor.Access, PermissionCatalogManage) {
		return iam.NewError(403, "permission_denied", "缺少模型与算力管理权限")
	}
	return nil
}

func canExecuteSlot(actor iam.SubjectContext, slotCode string) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录后才能调用模型槽位")
	}
	if catalog.IsAvatarSlot(slotCode) {
		if !iam.CanAccessAvatar(actor.Access) {
			return iam.NewError(403, "avatar_admin_required", "数字人专用算力槽位仅限超级管理员控制")
		}
		return nil
	}
	if !iam.HasPermission(actor.Access, PermissionCatalogExecute) && !iam.HasPermission(actor.Access, PermissionCatalogManage) {
		return iam.NewError(403, "permission_denied", "当前角色未授权调用创作模型")
	}
	// If the actor's roles explicitly configure model_slot grants, enforce whitelist/denylist.
	hasSlotRules := false
	for _, g := range actor.Access.ResourceGrants {
		if g.ResourceType == iam.ResourceModelSlot {
			hasSlotRules = true
			break
		}
	}
	if hasSlotRules && !iam.CanAccessResource(actor.Access, iam.ResourceModelSlot, slotCode) {
		return iam.NewError(403, "permission_denied", "当前角色未被授权访问该业务槽位")
	}
	return nil
}

func (s *Service) newID(prefix string) (string, error) {
	if s.idGen == nil {
		return "", catalog.NewError(500, "internal_error", "ID 生成器未初始化")
	}
	tok, err := s.idGen.NewToken()
	if err != nil {
		return "", catalog.NewError(500, "internal_error", "生成唯一标识失败")
	}
	if len(tok) > 16 {
		tok = tok[:16]
	}
	return prefix + tok, nil
}

// --- Providers ---

func (s *Service) ListProviders(ctx context.Context, actor iam.SubjectContext) ([]catalog.Provider, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	recs, err := s.store.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]catalog.Provider, 0, len(recs))
	for _, r := range recs {
		p := r.Provider
		p.HasCredential = r.EncryptedCredential != ""
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) CreateProvider(ctx context.Context, actor iam.SubjectContext, in CreateProviderInput) (*catalog.Provider, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	maxConc := in.MaxConcurrency
	if maxConc == 0 {
		maxConc = 10
	}
	timeoutMS := in.TimeoutMS
	if timeoutMS == 0 {
		timeoutMS = 300000
	}
	if err := catalog.ValidateProviderInput(in.ProviderCode, in.DisplayName, in.Protocol, in.BaseURL, maxConc, timeoutMS); err != nil {
		return nil, err
	}
	baseURL, _ := catalog.ValidateHTTPURL("base_url", in.BaseURL)
	id, err := s.newID("prv_")
	if err != nil {
		return nil, err
	}
	encrypted := ""
	if trimmedKey := strings.TrimSpace(in.APIKey); trimmedKey != "" {
		if s.cipher == nil {
			return nil, catalog.NewError(503, "envelope_error", "服务端 KEK 尚未配置，无法安全加密保存供应商凭据")
		}
		encrypted, err = s.cipher.Encrypt("ai_provider:"+id, trimmedKey)
		if err != nil {
			return nil, catalog.NewError(500, "envelope_error", "加密供应商凭据失败")
		}
	}
	now := s.now()
	rec := ProviderRecord{
		Provider: catalog.Provider{
			ID:             id,
			ProviderCode:   strings.TrimSpace(in.ProviderCode),
			DisplayName:    strings.TrimSpace(in.DisplayName),
			Protocol:       in.Protocol,
			BaseURL:        baseURL,
			HasCredential:  encrypted != "",
			MaxConcurrency: maxConc,
			TimeoutMS:      timeoutMS,
			Status:         "active",
			LastProbeState: "unknown",
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		EncryptedCredential: encrypted,
	}
	created, err := s.store.CreateProvider(ctx, rec)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "catalog.provider.create", "ai_provider", created.ID, map[string]any{"provider_code": created.ProviderCode, "protocol": string(created.Protocol)})
	out := created.Provider
	out.HasCredential = created.EncryptedCredential != ""
	return &out, nil
}

func (s *Service) UpdateProvider(ctx context.Context, actor iam.SubjectContext, id string, in UpdateProviderInput) (*catalog.Provider, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	existing, err := s.store.GetProvider(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.DisplayName != nil {
		existing.DisplayName = strings.TrimSpace(*in.DisplayName)
	}
	if in.Protocol != nil {
		existing.Protocol = *in.Protocol
	}
	if in.BaseURL != nil {
		existing.BaseURL = strings.TrimSpace(*in.BaseURL)
	}
	if in.MaxConcurrency != nil {
		existing.MaxConcurrency = *in.MaxConcurrency
	}
	if in.TimeoutMS != nil {
		existing.TimeoutMS = *in.TimeoutMS
	}
	if in.Status != nil {
		st := strings.TrimSpace(*in.Status)
		if st != "active" && st != "disabled" {
			return nil, catalog.ErrInvalidInput("status", "供应商状态仅支持 active 或 disabled")
		}
		existing.Status = st
	}
	if err := catalog.ValidateProviderInput(existing.ProviderCode, existing.DisplayName, existing.Protocol, existing.BaseURL, existing.MaxConcurrency, existing.TimeoutMS); err != nil {
		return nil, err
	}
	existing.BaseURL, _ = catalog.ValidateHTTPURL("base_url", existing.BaseURL)
	if in.APIKey != nil {
		trimmed := strings.TrimSpace(*in.APIKey)
		if trimmed == "" {
			existing.EncryptedCredential = ""
		} else {
			if s.cipher == nil {
				return nil, catalog.NewError(503, "envelope_error", "服务端 KEK 尚未配置，无法更新供应商凭据")
			}
			enc, err := s.cipher.Encrypt("ai_provider:"+existing.ID, trimmed)
			if err != nil {
				return nil, catalog.NewError(500, "envelope_error", "加密供应商凭据失败")
			}
			existing.EncryptedCredential = enc
		}
	}
	existing.UpdatedAt = s.now()
	updated, err := s.store.UpdateProvider(ctx, *existing)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "catalog.provider.update", "ai_provider", updated.ID, map[string]any{"provider_code": updated.ProviderCode, "status": updated.Status})
	out := updated.Provider
	out.HasCredential = updated.EncryptedCredential != ""
	return &out, nil
}

func (s *Service) DeleteProvider(ctx context.Context, actor iam.SubjectContext, id string) error {
	if err := requireManageCatalog(actor); err != nil {
		return err
	}
	if err := s.store.DeleteProvider(ctx, id); err != nil {
		return err
	}
	s.recordAudit(ctx, actor, "catalog.provider.delete", "ai_provider", id, nil)
	return nil
}

func (s *Service) ProbeProvider(ctx context.Context, actor iam.SubjectContext, id string) (*catalog.Provider, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	rec, err := s.store.GetProvider(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.providerProber == nil {
		return nil, catalog.NewError(503, "provider_unavailable", "连通性探测器未启用")
	}
	apiKey := ""
	if rec.EncryptedCredential != "" {
		if s.cipher == nil {
			return nil, catalog.NewError(503, "envelope_error", "服务端 KEK 尚未配置，无法解密供应商凭据")
		}
		apiKey, err = s.cipher.Decrypt("ai_provider:"+rec.ID, rec.EncryptedCredential)
		if err != nil {
			return nil, catalog.NewError(500, "envelope_error", "解密供应商凭据失败")
		}
	}
	probeErr := s.providerProber.ProbeProvider(ctx, rec.Provider, apiKey)
	state := "healthy"
	if probeErr != nil {
		state = "unreachable"
	}
	now := s.now()
	_ = s.store.UpdateProviderProbe(ctx, rec.ID, now, state)
	rec.LastProbeAt = &now
	rec.LastProbeState = state
	rec.HasCredential = rec.EncryptedCredential != ""
	if probeErr != nil {
		return &rec.Provider, catalog.NewError(502, "provider_unavailable", "供应商连通性探测失败，请检查基地址与认证配置")
	}
	return &rec.Provider, nil
}

func (s *Service) DiscoverProviderModels(ctx context.Context, actor iam.SubjectContext, id string) ([]catalog.UpstreamModel, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	rec, err := s.store.GetProvider(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.providerProber == nil {
		return nil, catalog.NewError(503, "provider_unavailable", "上游模型探测器未启用")
	}
	apiKey := ""
	if rec.EncryptedCredential != "" {
		if s.cipher == nil {
			return nil, catalog.NewError(503, "envelope_error", "服务端 KEK 尚未配置，无法解密供应商凭据")
		}
		apiKey, err = s.cipher.Decrypt("ai_provider:"+rec.ID, rec.EncryptedCredential)
		if err != nil {
			return nil, catalog.NewError(500, "envelope_error", "解密供应商凭据失败")
		}
	}
	items, err := s.providerProber.DiscoverModels(ctx, rec.Provider, apiKey)
	if err != nil {
		return nil, catalog.NewError(502, "provider_unavailable", "拉取上游可用模型失败，请检查供应商基地址与认证配置")
	}
	if items == nil {
		items = []catalog.UpstreamModel{}
	}
	return items, nil
}

// SyncProviderModelsResult summarizes an automated upstream-to-catalog model sync run.
type SyncProviderModelsResult struct {
	ProviderID   string          `json:"provider_id"`
	ProviderName string          `json:"provider_name"`
	Total        int             `json:"total"`
	Created      int             `json:"created"`
	Updated      int             `json:"updated"`
	Skipped      int             `json:"skipped"`
	Models       []catalog.Model `json:"models"`
}

// SyncProviderModels queries a provider's upstream model list and imports missing models with inferred default capabilities.
func (s *Service) SyncProviderModels(ctx context.Context, actor iam.SubjectContext, id string) (*SyncProviderModelsResult, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	rec, err := s.store.GetProvider(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.providerProber == nil {
		return nil, catalog.NewError(503, "provider_unavailable", "上游模型探测器未启用")
	}
	apiKey := ""
	if rec.EncryptedCredential != "" {
		if s.cipher == nil {
			return nil, catalog.NewError(503, "envelope_error", "服务端 KEK 尚未配置，无法解密供应商凭据")
		}
		apiKey, err = s.cipher.Decrypt("ai_provider:"+rec.ID, rec.EncryptedCredential)
		if err != nil {
			return nil, catalog.NewError(500, "envelope_error", "解密供应商凭据失败")
		}
	}

	upstream, err := s.providerProber.DiscoverModels(ctx, rec.Provider, apiKey)
	if err != nil {
		return nil, catalog.NewError(502, "provider_unavailable", "拉取上游可用模型失败，请检查供应商基地址与认证配置")
	}

	now := s.now()
	_ = s.store.UpdateProviderProbe(ctx, rec.ID, now, "healthy")

	existingModels, err := s.store.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	existingByCode := make(map[string]catalog.Model, len(existingModels))
	for _, m := range existingModels {
		if m.ProviderID == rec.ID {
			existingByCode[m.ModelCode] = m
		}
	}

	createdModels := make([]catalog.Model, 0)
	updated := 0
	skipped := 0
	for _, item := range upstream {
		if existing, exists := existingByCode[item.ID]; exists {
			capModality, capSpec := inferDefaultCapability(rec.Protocol, item.ID)
			var matchedCap *catalog.ModelCapability
			for i := range existing.Capabilities {
				if existing.Capabilities[i].Modality == capModality {
					matchedCap = &existing.Capabilities[i]
					break
				}
			}
			if matchedCap != nil && reflect.DeepEqual(matchedCap.Spec, capSpec) {
				skipped++
				continue
			}
			capID := ""
			if matchedCap != nil {
				capID = matchedCap.ID
			} else if newCapID, capIDErr := s.newID("cap_"); capIDErr == nil {
				capID = newCapID
			}
			if capID != "" {
				if _, capErr := s.store.UpsertCapability(ctx, catalog.ModelCapability{
					ID:        capID,
					ModelID:   existing.ID,
					Modality:  capModality,
					Spec:      capSpec,
					Enabled:   true,
					CreatedAt: now,
					UpdatedAt: now,
				}); capErr == nil {
					updated++
					continue
				}
			}
			skipped++
			continue
		}
		modelID, idErr := s.newID("mdl_")
		if idErr != nil {
			return nil, idErr
		}
		displayName := strings.TrimSpace(item.DisplayName)
		if displayName == "" {
			displayName = item.ID
		}
		created, createErr := s.store.CreateModel(ctx, catalog.Model{
			ID:           modelID,
			ProviderID:   rec.ID,
			ModelCode:    item.ID,
			DisplayName:  displayName,
			Status:       "active",
			Capabilities: []catalog.ModelCapability{},
			CreatedAt:    now,
			UpdatedAt:    now,
		})
		if createErr != nil {
			var catErr *catalog.Error
			if errors.As(createErr, &catErr) && catErr.HTTPStatus == 409 {
				skipped++
				existingByCode[item.ID] = catalog.Model{ModelCode: item.ID}
				continue
			}
			return nil, createErr
		}
		existingByCode[item.ID] = *created

		capModality, capSpec := inferDefaultCapability(rec.Protocol, item.ID)
		if capID, capIDErr := s.newID("cap_"); capIDErr == nil {
			if capObj, capErr := s.store.UpsertCapability(ctx, catalog.ModelCapability{
				ID:        capID,
				ModelID:   created.ID,
				Modality:  capModality,
				Spec:      capSpec,
				Enabled:   true,
				CreatedAt: now,
				UpdatedAt: now,
			}); capErr == nil && capObj != nil {
				created.Capabilities = append(created.Capabilities, *capObj)
			}
		}
		createdModels = append(createdModels, *created)
	}

	result := &SyncProviderModelsResult{
		ProviderID:   rec.ID,
		ProviderName: rec.DisplayName,
		Total:        len(upstream),
		Created:      len(createdModels),
		Updated:      updated,
		Skipped:      skipped,
		Models:       createdModels,
	}
	s.recordAudit(ctx, actor, "catalog.provider.sync_models", "ai_provider", rec.ID, map[string]any{
		"total":   result.Total,
		"created": result.Created,
		"updated": result.Updated,
		"skipped": result.Skipped,
	})
	return result, nil
}

func inferDefaultCapability(proto catalog.Protocol, modelCode string) (catalog.Modality, catalog.CapabilitySpec) {
	lower := strings.ToLower(strings.TrimSpace(modelCode))
	containsAny := func(needles ...string) bool {
		for _, n := range needles {
			if strings.Contains(lower, n) {
				return true
			}
		}
		return false
	}

	switch {
	case containsAny("flashhead", "avatar-rtc", "avatar_rtc"):
		return catalog.ModalityAvatarRTC, catalog.CapabilitySpec{
			Modality:       catalog.ModalityAvatarRTC,
			MaxPromptChars: 4000,
		}
	case containsAny("lipsync", "musetalk", "echomimic", "sadtalker", "liveportrait"):
		return catalog.ModalityAvatarLipsync, catalog.CapabilitySpec{
			Modality:       catalog.ModalityAvatarLipsync,
			MaxPromptChars: 4000,
		}
	case containsAny("cutout", "rmbg", "rembg", "birefnet", "matting", "remove-bg", "remove_bg"):
		return catalog.ModalityImageCutout, catalog.CapabilitySpec{
			Modality:           catalog.ModalityImageCutout,
			AspectRatios:       []string{"1:1", "16:9", "9:16"},
			Resolutions:        []string{"1K", "2K"},
			MaxReferenceImages: 1,
			MaxPromptChars:     2000,
		}
	case lower == "wanx2.1-imageedit":
		return catalog.ModalityImageInpaint, catalog.CapabilitySpec{Modality: catalog.ModalityImageInpaint, MaxReferenceImages: 1, MaxPromptChars: 800, SupportsInpaintMask: true}
	case containsAny("inpaint", "flux-fill", "fill-dev", "fill-pro"):
		return catalog.ModalityImageInpaint, catalog.CapabilitySpec{
			Modality:            catalog.ModalityImageInpaint,
			AspectRatios:        []string{"1:1", "16:9", "9:16"},
			Resolutions:         []string{"1K", "2K"},
			MaxReferenceImages:  2,
			SupportsInpaintMask: true,
			MaxPromptChars:      4000,
		}
	case strings.HasPrefix(lower, "wan3.0-video"):
		durations := make([]int, 0, 29)
		for seconds := 2; seconds <= 30; seconds++ {
			durations = append(durations, seconds)
		}
		return catalog.ModalityVideoGeneration, catalog.CapabilitySpec{
			Modality: catalog.ModalityVideoGeneration, AspectRatios: []string{"21:9", "16:9", "4:3", "1:1", "3:4", "9:16"},
			Resolutions: []string{"480P", "720P", "1080P"}, Durations: durations,
			MaxReferenceImages: 10, SupportsFirstLastFrame: true, MaxPromptChars: 4000,
		}
	case strings.HasPrefix(lower, "happywan") || strings.HasPrefix(lower, "happyhorse"):
		return catalog.ModalityVideoGeneration, catalog.CapabilitySpec{
			Modality:               catalog.ModalityVideoGeneration,
			AspectRatios:           []string{"16:9", "9:16", "1:1"},
			Resolutions:            []string{"720P", "1080P"},
			Durations:              []int{5, 10},
			MaxReferenceImages:     4,
			SupportsFirstLastFrame: true,
			MaxPromptChars:         4000,
		}
	case proto == catalog.ProtocolAutoDLComfyUI && !containsAny("image", "flux", "sdxl", "qwen-image"):
		return catalog.ModalityVideoGeneration, catalog.CapabilitySpec{
			Modality:                 catalog.ModalityVideoGeneration,
			AspectRatios:             []string{"9:16", "16:9"},
			Resolutions:              []string{"768p竖", "768p横"},
			Durations:                []int{5, 10, 15},
			MaxReferenceImages:       9,
			SupportsMultiSubjectRef:  true,
			SupportsAudioDrivenVideo: true,
			MaxPromptChars:           15000,
		}
	case proto == catalog.ProtocolMinimaxVideo || proto == catalog.ProtocolKlingVideo ||
		containsAny("video", "sora", "veo", "kling", "minimax-video", "i2v", "t2v") ||
		(containsAny("wan2") && !containsAny("image")):
		return catalog.ModalityVideoGeneration, catalog.CapabilitySpec{
			Modality:       catalog.ModalityVideoGeneration,
			AspectRatios:   []string{"16:9", "9:16", "1:1"},
			Durations:      []int{5, 10},
			MaxPromptChars: 4000,
		}
	case strings.HasPrefix(lower, "qwen-image-3.0"):
		return catalog.ModalityImageGeneration, catalog.CapabilitySpec{
			Modality: catalog.ModalityImageGeneration, AspectRatios: []string{"1:1", "16:9", "9:16", "4:3", "3:4", "2:3"},
			Resolutions: []string{"1K", "2K"}, MaxReferenceImages: 4, SupportsInpaintMask: true, MaxPromptChars: 4000,
		}
	case proto == catalog.ProtocolComfyUIHTTP || proto == catalog.ProtocolArkVisual ||
		containsAny("image", "flux", "wanx", "dall-e", "imagen", "sdxl", "sd_", "seedream", "midjourney", "qwen-image", ".safetensors"):
		return catalog.ModalityImageGeneration, catalog.CapabilitySpec{
			Modality:            catalog.ModalityImageGeneration,
			AspectRatios:        []string{"1:1", "16:9", "9:16", "4:3", "3:4", "2:3"},
			Resolutions:         []string{"1K", "2K"},
			MaxReferenceImages:  4,
			SupportsInpaintMask: true,
			MaxPromptChars:      4000,
		}
	case containsAny("tts", "cosyvoice", "speech", "voice", "realtime"):
		return catalog.ModalityAudioTTS, catalog.CapabilitySpec{
			Modality:       catalog.ModalityAudioTTS,
			MaxPromptChars: 4000,
		}
	case containsAny("asr", "whisper", "paraformer", "transcribe"):
		return catalog.ModalityAudioASR, catalog.CapabilitySpec{
			Modality:       catalog.ModalityAudioASR,
			MaxPromptChars: 4000,
		}
	default:
		return catalog.ModalityTextChat, catalog.CapabilitySpec{
			Modality:            catalog.ModalityTextChat,
			SupportsStreaming:   true,
			SupportsToolCalling: true,
			MaxPromptChars:      32000,
		}
	}
}

// --- Compute Nodes ---

func (s *Service) ListComputeNodes(ctx context.Context, actor iam.SubjectContext) ([]catalog.ComputeNode, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	nodes, err := s.store.ListComputeNodes(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	for i := range nodes {
		nodes[i].Status = catalog.EffectiveNodeStatus(nodes[i], now, catalog.DefaultHeartbeatTimeout)
	}
	return nodes, nil
}

func (s *Service) CreateComputeNode(ctx context.Context, actor iam.SubjectContext, in CreateComputeNodeInput) (*catalog.ComputeNode, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	maxSlots := in.MaxSlots
	if maxSlots == 0 {
		maxSlots = 1
	}
	if err := catalog.ValidateComputeNodeInput(in.NodeCode, in.DisplayName, in.NodeType, in.EndpointURL, in.WebRTCURL, maxSlots); err != nil {
		return nil, err
	}
	endpointURL, _ := catalog.ValidateHTTPURL("endpoint_url", in.EndpointURL)
	webrtcURL := ""
	if strings.TrimSpace(in.WebRTCURL) != "" {
		webrtcURL, _ = catalog.ValidateHTTPURL("webrtc_url", in.WebRTCURL)
	}
	id, err := s.newID("node_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	engines := in.SupportedEngines
	if engines == nil {
		engines = []string{}
	}
	gpuInfo := in.GPUInfo
	if gpuInfo == nil {
		gpuInfo = map[string]any{}
	}
	return s.store.CreateComputeNode(ctx, catalog.ComputeNode{
		ID:               id,
		NodeCode:         strings.TrimSpace(in.NodeCode),
		DisplayName:      strings.TrimSpace(in.DisplayName),
		NodeType:         in.NodeType,
		EndpointURL:      endpointURL,
		WebRTCURL:        webrtcURL,
		GPUInfo:          gpuInfo,
		SupportedEngines: engines,
		MaxSlots:         maxSlots,
		ActiveLeases:     0,
		Status:           catalog.NodeStatusOffline,
		CreatedAt:        now,
		UpdatedAt:        now,
	})
}

func (s *Service) UpdateComputeNode(ctx context.Context, actor iam.SubjectContext, id string, in UpdateComputeNodeInput) (*catalog.ComputeNode, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	existing, err := s.store.GetComputeNode(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.DisplayName != nil {
		existing.DisplayName = strings.TrimSpace(*in.DisplayName)
	}
	if in.EndpointURL != nil {
		existing.EndpointURL = strings.TrimSpace(*in.EndpointURL)
	}
	if in.WebRTCURL != nil {
		existing.WebRTCURL = strings.TrimSpace(*in.WebRTCURL)
	}
	if in.SupportedEngines != nil {
		existing.SupportedEngines = *in.SupportedEngines
	}
	if in.MaxSlots != nil {
		existing.MaxSlots = *in.MaxSlots
	}
	if in.Status != nil {
		existing.Status = *in.Status
	}
	if err := catalog.ValidateComputeNodeInput(existing.NodeCode, existing.DisplayName, existing.NodeType, existing.EndpointURL, existing.WebRTCURL, existing.MaxSlots); err != nil {
		return nil, err
	}
	existing.EndpointURL, _ = catalog.ValidateHTTPURL("endpoint_url", existing.EndpointURL)
	if existing.WebRTCURL != "" {
		existing.WebRTCURL, _ = catalog.ValidateHTTPURL("webrtc_url", existing.WebRTCURL)
	}
	existing.UpdatedAt = s.now()
	return s.store.UpdateComputeNode(ctx, *existing)
}

func (s *Service) RecordNodeHeartbeat(ctx context.Context, actor iam.SubjectContext, id string, in HeartbeatInput) (*catalog.ComputeNode, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	st := catalog.NodeStatusOnline
	if strings.TrimSpace(in.Status) == string(catalog.NodeStatusDraining) {
		st = catalog.NodeStatusDraining
	} else if strings.TrimSpace(in.Status) == string(catalog.NodeStatusOffline) {
		st = catalog.NodeStatusOffline
	}
	return s.store.RecordNodeHeartbeat(ctx, id, in.GPUInfo, in.ActiveLeases, st, s.now())
}

func (s *Service) ProbeNode(ctx context.Context, actor iam.SubjectContext, id string) (*catalog.ComputeNode, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	node, err := s.store.GetComputeNode(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.nodeProber == nil {
		return nil, catalog.ErrComputeNodeUnavailable("算力节点探测器未启用")
	}
	gpuInfo, err := s.nodeProber.ProbeNode(ctx, *node)
	if err != nil {
		_, _ = s.store.RecordNodeHeartbeat(ctx, node.ID, nil, nil, catalog.NodeStatusOffline, s.now())
		return nil, catalog.ErrComputeNodeUnavailable("GPU 算力节点连通性探测失败")
	}
	return s.store.RecordNodeHeartbeat(ctx, node.ID, gpuInfo, nil, catalog.NodeStatusOnline, s.now())
}

// --- Models & Capabilities ---

func (s *Service) ListModels(ctx context.Context, actor iam.SubjectContext) ([]catalog.Model, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	return s.store.ListModels(ctx)
}

func (s *Service) CreateModel(ctx context.Context, actor iam.SubjectContext, in CreateModelInput) (*catalog.Model, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.ProviderID) == "" {
		return nil, catalog.ErrInvalidInput("provider_id", "必须选择所属供应商")
	}
	if _, err := s.store.GetProvider(ctx, in.ProviderID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.ModelCode) == "" {
		return nil, catalog.ErrInvalidInput("model_code", "模型标识码不能为空")
	}
	if strings.TrimSpace(in.DisplayName) == "" {
		return nil, catalog.ErrInvalidInput("display_name", "模型展示名称不能为空")
	}
	id, err := s.newID("mdl_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	return s.store.CreateModel(ctx, catalog.Model{
		ID:           id,
		ProviderID:   strings.TrimSpace(in.ProviderID),
		ModelCode:    strings.TrimSpace(in.ModelCode),
		DisplayName:  strings.TrimSpace(in.DisplayName),
		BrandIcon:    strings.TrimSpace(in.BrandIcon),
		Status:       "active",
		Capabilities: []catalog.ModelCapability{},
		CreatedAt:    now,
		UpdatedAt:    now,
	})
}

func (s *Service) UpdateModel(ctx context.Context, actor iam.SubjectContext, id string, in UpdateModelInput) (*catalog.Model, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	existing, err := s.store.GetModel(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.DisplayName != nil {
		existing.DisplayName = strings.TrimSpace(*in.DisplayName)
	}
	if in.BrandIcon != nil {
		existing.BrandIcon = strings.TrimSpace(*in.BrandIcon)
	}
	if in.Status != nil {
		st := strings.TrimSpace(*in.Status)
		if st != "active" && st != "disabled" {
			return nil, catalog.ErrInvalidInput("status", "模型状态仅支持 active 或 disabled")
		}
		existing.Status = st
	}
	if existing.DisplayName == "" {
		return nil, catalog.ErrInvalidInput("display_name", "模型展示名称不能为空")
	}
	existing.UpdatedAt = s.now()
	return s.store.UpdateModel(ctx, *existing)
}

func (s *Service) UpsertCapability(ctx context.Context, actor iam.SubjectContext, modelID string, in UpsertCapabilityInput) (*catalog.ModelCapability, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	if _, err := s.store.GetModel(ctx, modelID); err != nil {
		return nil, err
	}
	spec, err := catalog.ValidateCapabilitySpec(in.Modality, in.Spec)
	if err != nil {
		return nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	id, err := s.newID("cap_")
	if err != nil {
		return nil, err
	}
	now := s.now()
	return s.store.UpsertCapability(ctx, catalog.ModelCapability{
		ID:        id,
		ModelID:   modelID,
		Modality:  in.Modality,
		Spec:      spec,
		Enabled:   enabled,
		CreatedAt: now,
		UpdatedAt: now,
	})
}

// --- Slot Bindings ---

func (s *Service) ListSlotBindings(ctx context.Context, actor iam.SubjectContext, adminView bool) ([]ResolvedSlotView, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if adminView {
		if err := requireManageCatalog(actor); err != nil {
			return nil, err
		}
	}
	bindings, err := s.store.ListSlotBindings(ctx)
	if err != nil {
		return nil, err
	}
	models, err := s.store.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	providers, err := s.store.ListProviders(ctx)
	if err != nil {
		return nil, err
	}
	provByID := map[string]catalog.Provider{}
	for _, p := range providers {
		provByID[p.ID] = p.Provider
	}
	capByID := map[string]catalog.ModelCapability{}
	modelByCapID := map[string]catalog.Model{}
	for _, m := range models {
		for _, c := range m.Capabilities {
			capByID[c.ID] = c
			modelByCapID[c.ID] = m
		}
	}

	out := make([]ResolvedSlotView, 0, len(bindings))
	for _, b := range bindings {
		if !adminView && catalog.IsAvatarSlot(b.SlotCode) && !iam.CanAccessAvatar(actor.Access) {
			continue
		}
		if !adminView && canExecuteSlot(actor, b.SlotCode) != nil {
			continue
		}
		view := ResolvedSlotView{Binding: b, AsyncSupported: HasAsyncExecutor(b.SlotCode, b.Modality)}
		if b.PrimaryCapabilityID != nil {
			if c, ok := capByID[*b.PrimaryCapabilityID]; ok {
				cp := c
				view.Primary = &cp
				if m, mok := modelByCapID[c.ID]; mok {
					view.ModelCode = m.ModelCode
					if p, pok := provByID[m.ProviderID]; pok {
						view.ProviderCode = p.ProviderCode
					}
				}
			}
		}
		for _, cid := range b.CandidateCapabilityIDs {
			if c, ok := capByID[cid]; ok {
				view.Candidates = append(view.Candidates, c)
			}
		}
		if b.FallbackCapabilityID != nil {
			if c, ok := capByID[*b.FallbackCapabilityID]; ok {
				cp := c
				view.Fallback = &cp
			}
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Service) UpdateSlotBinding(ctx context.Context, actor iam.SubjectContext, slotCode string, in UpdateSlotBindingInput) (*catalog.SlotBinding, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	existing, err := s.store.GetSlotBinding(ctx, slotCode)
	if err != nil {
		return nil, err
	}
	checkCap := func(capID string) error {
		c, err := s.store.GetCapability(ctx, capID)
		if err != nil {
			return err
		}
		if c.Modality != existing.Modality {
			return catalog.ErrInvalidInput("primary_capability_id", "所选模型能力的模态与业务槽位不一致")
		}
		return nil
	}
	if in.PrimaryCapabilityID != nil && strings.TrimSpace(*in.PrimaryCapabilityID) != "" {
		v := strings.TrimSpace(*in.PrimaryCapabilityID)
		if err := checkCap(v); err != nil {
			return nil, err
		}
		existing.PrimaryCapabilityID = &v
	} else {
		existing.PrimaryCapabilityID = nil
	}

	candidates := make([]string, 0, len(in.CandidateCapabilityIDs))
	for _, cid := range in.CandidateCapabilityIDs {
		trimmed := strings.TrimSpace(cid)
		if trimmed == "" || slices.Contains(candidates, trimmed) {
			continue
		}
		if err := checkCap(trimmed); err != nil {
			return nil, err
		}
		candidates = append(candidates, trimmed)
	}
	existing.CandidateCapabilityIDs = candidates

	if in.FallbackCapabilityID != nil && strings.TrimSpace(*in.FallbackCapabilityID) != "" {
		v := strings.TrimSpace(*in.FallbackCapabilityID)
		if err := checkCap(v); err != nil {
			return nil, err
		}
		existing.FallbackCapabilityID = &v
	} else {
		existing.FallbackCapabilityID = nil
	}

	existing.UpdatedBy = actor.UserID
	existing.UpdatedAt = s.now()
	saved, err := s.store.UpdateSlotBinding(ctx, *existing)
	if err != nil {
		return nil, err
	}
	s.recordAudit(ctx, actor, "catalog.slot.update", "ai_slot_binding", saved.SlotCode, map[string]any{"primary_capability_id": saved.PrimaryCapabilityID})
	return saved, nil
}

// ResolveSlotExecution resolves the active provider, decrypted key, model, and capability for runtime execution.
func (s *Service) ResolveSlotExecution(ctx context.Context, slotCode string) (*ResolvedSlotExecution, error) {
	binding, err := s.store.GetSlotBinding(ctx, slotCode)
	if err != nil {
		return nil, err
	}
	if binding.PrimaryCapabilityID == nil || *binding.PrimaryCapabilityID == "" {
		return nil, catalog.ErrSlotUnbound(slotCode)
	}
	return s.resolveCapabilityExecution(ctx, slotCode, *binding.PrimaryCapabilityID)
}

// ResolveSlotFallback resolves the configured fallback capability for automatic failover when primary fails.
func (s *Service) ResolveSlotFallback(ctx context.Context, slotCode string) (*ResolvedSlotExecution, error) {
	binding, err := s.store.GetSlotBinding(ctx, slotCode)
	if err != nil {
		return nil, err
	}
	if binding.FallbackCapabilityID == nil || strings.TrimSpace(*binding.FallbackCapabilityID) == "" {
		return nil, nil
	}
	if binding.PrimaryCapabilityID != nil && *binding.PrimaryCapabilityID == *binding.FallbackCapabilityID {
		return nil, nil
	}
	return s.resolveCapabilityExecution(ctx, slotCode, strings.TrimSpace(*binding.FallbackCapabilityID))
}

// ResolveTaskExecution resolves execution details for a queued task, honoring an explicit capabilityID when present.
func (s *Service) ResolveTaskExecution(ctx context.Context, slotCode string, capabilityID *string) (*ResolvedSlotExecution, error) {
	if capabilityID != nil && strings.TrimSpace(*capabilityID) != "" {
		return s.resolveCapabilityExecution(ctx, slotCode, strings.TrimSpace(*capabilityID))
	}
	return s.ResolveSlotExecution(ctx, slotCode)
}

func (s *Service) resolveCapabilityExecution(ctx context.Context, slotCode, capabilityID string) (*ResolvedSlotExecution, error) {
	capObj, err := s.store.GetCapability(ctx, capabilityID)
	if err != nil {
		return nil, err
	}
	modelObj, err := s.store.GetModel(ctx, capObj.ModelID)
	if err != nil {
		return nil, err
	}
	provRec, err := s.store.GetProvider(ctx, modelObj.ProviderID)
	if err != nil {
		return nil, err
	}
	if provRec.Status != "active" {
		return nil, catalog.NewError(503, "provider_not_ready", "目标供应商当前已禁用")
	}
	apiKey := ""
	if provRec.EncryptedCredential != "" && s.cipher != nil {
		apiKey, err = s.cipher.Decrypt("ai_provider:"+provRec.ID, provRec.EncryptedCredential)
		if err != nil {
			return nil, catalog.NewError(500, "envelope_error", "解密供应商凭据失败")
		}
	}
	return &ResolvedSlotExecution{
		SlotCode:   slotCode,
		Provider:   provRec.Provider,
		APIKey:     apiKey,
		Model:      *modelObj,
		Capability: *capObj,
	}, nil
}

// --- Tasks (Single-Tx Enqueue + Lease Dispatch + Reclaim + Usage) ---

// ValidateTaskInput performs pre-flight authorization, slot resolution, and capability validation without writing any task.
func (s *Service) ValidateTaskInput(ctx context.Context, actor iam.SubjectContext, in SubmitTaskInput) (*catalog.ModelCapability, *string, catalog.TaskRequestParams, error) {
	if err := canExecuteSlot(actor, in.SlotCode); err != nil {
		return nil, nil, in.Params, err
	}
	if strings.TrimSpace(in.WorkspaceID) == "" {
		return nil, nil, in.Params, catalog.ErrInvalidInput("workspace_id", "必须提供所属工作空间 ID")
	}
	if err := s.checkWorkspaceAccess(ctx, actor, in.WorkspaceID); err != nil {
		return nil, nil, in.Params, err
	}

	binding, err := s.store.GetSlotBinding(ctx, in.SlotCode)
	if err != nil {
		return nil, nil, in.Params, err
	}
	targetCapID := ""
	if in.CapabilityID != nil && strings.TrimSpace(*in.CapabilityID) != "" {
		requested := strings.TrimSpace(*in.CapabilityID)
		allowed := (binding.PrimaryCapabilityID != nil && *binding.PrimaryCapabilityID == requested) ||
			slices.Contains(binding.CandidateCapabilityIDs, requested) ||
			(binding.FallbackCapabilityID != nil && *binding.FallbackCapabilityID == requested)
		if !allowed {
			return nil, nil, in.Params, catalog.ErrInvalidInput("capability_id", "指定模型能力未绑定到当前业务槽位")
		}
		targetCapID = requested
	} else if binding.PrimaryCapabilityID != nil && *binding.PrimaryCapabilityID != "" {
		targetCapID = *binding.PrimaryCapabilityID
	} else {
		return nil, nil, in.Params, catalog.ErrSlotUnbound(in.SlotCode)
	}

	capObj, err := s.store.GetCapability(ctx, targetCapID)
	if err != nil {
		return nil, nil, in.Params, err
	}
	if !capObj.Enabled {
		return nil, nil, in.Params, catalog.NewError(503, "provider_not_ready", "该模型能力当前已被停用")
	}
	if err := checkModelGrant(ctx, s.store, actor, capObj.ModelID); err != nil {
		return nil, nil, in.Params, err
	}

	effectiveSpec := capObj.Spec
	if in.SlotCode == "canvas.image_inpaint" {
		model, err := s.store.GetModel(ctx, capObj.ModelID)
		if err != nil {
			return nil, nil, in.Params, err
		}
		lowerModel := strings.ToLower(strings.TrimSpace(model.ModelCode))
		if lowerModel != "wanx2.1-imageedit" && !strings.HasPrefix(lowerModel, "qwen-image") && !strings.HasPrefix(lowerModel, "wan2.7-image") {
			return nil, nil, in.Params, catalog.ErrCapabilityViolation("requires_inpaint_mask", "当前绑定模型未接入蒙版编辑协议，请将 canvas.image_inpaint 绑定到 wanx2.1-imageedit、qwen-image 或 wan2.7-image 模型")
		}
		effectiveSpec.SupportsInpaintMask = true
		if effectiveSpec.MaxReferenceImages == 0 {
			effectiveSpec.MaxReferenceImages = 4
		}
	}
	if err := s.authorizeModelReferences(ctx, actor, in.WorkspaceID, in.Params.Extra); err != nil {
		return nil, nil, in.Params, err
	}
	params := in.Params
	if in.SlotCode == "drama.shot_video" && len(effectiveSpec.Durations) > 0 {
		var minimum int
		hasMin := false
		switch raw := params.Extra["min_duration_seconds"].(type) {
		case int:
			minimum, hasMin = raw, true
		case float64:
			minimum, hasMin = int(raw), true
		}
		if hasMin && params.DurationSeconds == minimum {
			picked := 0
			maxSupported := 0
			for _, duration := range effectiveSpec.Durations {
				if duration > maxSupported {
					maxSupported = duration
				}
				if duration >= minimum && (picked == 0 || duration < picked) {
					picked = duration
				}
			}
			if picked > 0 {
				params.DurationSeconds = picked
			} else if maxSupported > 0 {
				params.DurationSeconds = maxSupported
			}
		}
	}
	if canonicalRes, ok := catalog.CanonicalizeResolution(effectiveSpec, params.Resolution); ok {
		params.Resolution = canonicalRes
	}
	if err := catalog.ValidateRequestAgainstSpec(effectiveSpec, params); err != nil {
		return nil, nil, params, err
	}

	var pickedNodeID *string
	if capObj.Spec.RequiredEngine != "" {
		nodes, err := s.store.ListComputeNodes(ctx)
		if err != nil {
			return nil, nil, params, err
		}
		node, err := catalog.SelectHealthyNode(nodes, capObj.Spec.RequiredEngine, s.now())
		if err != nil {
			return nil, nil, params, err
		}
		pickedNodeID = &node.ID
	}
	return capObj, pickedNodeID, params, nil
}

// HasAsyncExecutor describes queue support only. Synchronous tools resolve bindings separately.
func HasAsyncExecutor(slot string, modality catalog.Modality) bool {
	switch slot {
	case "audio.asr_transcribe", "audio.tts_clone", "canvas.comfy_workflow", "workflow.execute":
		return true
	}
	if strings.Contains(strings.ToLower(slot), "prompt_enhance") {
		return true
	}
	switch modality {
	case catalog.ModalityImageGeneration, catalog.ModalityImageInpaint, catalog.ModalityImageCutout, catalog.ModalityVideoGeneration:
		return true
	}
	return false
}

func (s *Service) SubmitTask(ctx context.Context, actor iam.SubjectContext, in SubmitTaskInput) (*catalog.Task, bool, error) {
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		return nil, false, catalog.ErrInvalidInput("idempotency_key", "必须提供幂等键 Idempotency-Key")
	}
	capObj, pickedNodeID, params, err := s.ValidateTaskInput(ctx, actor, in)
	if err != nil {
		return nil, false, err
	}
	if !HasAsyncExecutor(in.SlotCode, capObj.Modality) {
		return nil, false, catalog.NewError(422, "slot_not_implemented", "该槽位尚未接入异步任务执行器")
	}

	id, err := s.newID("tsk_")
	if err != nil {
		return nil, false, err
	}
	payloadRaw, _ := json.Marshal(params)
	var payloadMap map[string]any
	_ = json.Unmarshal(payloadRaw, &payloadMap)
	if payloadMap == nil {
		payloadMap = map[string]any{}
	}

	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}

	return s.store.EnqueueTask(ctx, EnqueueTaskRecord{
		ID:             id,
		IdempotencyKey: strings.TrimSpace(in.IdempotencyKey),
		UserID:         actor.UserID,
		DeptID:         deptID,
		GroupID:        in.GroupID,
		WorkspaceID:    strings.TrimSpace(in.WorkspaceID),
		SlotCode:       in.SlotCode,
		CapabilityID:   capObj.ID,
		NodeID:         pickedNodeID,
		Priority:       in.Priority,
		Payload:        payloadMap,
		MaxAttempts:    3,
	})
}

var localTaskKinds = map[string]bool{
	"editor.render_mp4":     true,
	"audio.sfx_generate":    true,
	"canvas.comfy_workflow": true,
	"workflow.execute":      true,
}

// SubmitLocalTask queues a local execution task (such as editor.render_mp4) into ai_tasks without requiring a model slot binding.
func (s *Service) SubmitLocalTask(ctx context.Context, actor iam.SubjectContext, in SubmitLocalTaskInput) (*catalog.Task, bool, error) {
	if actor.UserID == "" {
		return nil, false, iam.NewError(401, "authentication_required", "需要登录后才能提交本地任务")
	}
	if !iam.HasPermission(actor.Access, "project:workspace:write") &&
		!iam.HasPermission(actor.Access, PermissionCatalogExecute) &&
		!iam.HasPermission(actor.Access, PermissionCatalogManage) {
		return nil, false, iam.NewError(403, "permission_denied", "当前角色未授权提交本地执行任务")
	}
	kind := strings.TrimSpace(in.Kind)
	if !localTaskKinds[kind] {
		return nil, false, catalog.ErrInvalidInput("kind", "不支持的本地执行任务类型")
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		return nil, false, catalog.ErrInvalidInput("idempotency_key", "必须提供幂等键 Idempotency-Key")
	}
	if strings.TrimSpace(in.WorkspaceID) == "" {
		return nil, false, catalog.ErrInvalidInput("workspace_id", "必须提供所属工作空间 ID")
	}

	id, err := s.newID("tsk_")
	if err != nil {
		return nil, false, err
	}
	payloadRaw, _ := json.Marshal(in.Params)
	var payloadMap map[string]any
	_ = json.Unmarshal(payloadRaw, &payloadMap)
	if payloadMap == nil {
		payloadMap = map[string]any{}
	}
	deptID := actor.PrimaryDeptID
	if deptID == "" {
		deptID = iam.PendingDepartmentID
	}
	return s.store.EnqueueTask(ctx, EnqueueTaskRecord{
		ID:             id,
		IdempotencyKey: strings.TrimSpace(in.IdempotencyKey),
		UserID:         actor.UserID,
		DeptID:         deptID,
		GroupID:        in.GroupID,
		WorkspaceID:    strings.TrimSpace(in.WorkspaceID),
		SlotCode:       kind,
		CapabilityID:   "",
		NodeID:         nil,
		Priority:       in.Priority,
		Payload:        payloadMap,
		MaxAttempts:    3,
	})
}

func (s *Service) ListTasks(ctx context.Context, actor iam.SubjectContext, adminAll bool, workspaceIDFilter, statusFilter string, limit int) ([]catalog.Task, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	userFilter := actor.UserID
	if adminAll {
		if err := requireManageCatalog(actor); err != nil {
			return nil, err
		}
		userFilter = ""
	}
	wsFilter := strings.TrimSpace(workspaceIDFilter)
	if wsFilter != "" {
		if err := s.checkWorkspaceAccess(ctx, actor, wsFilter); err != nil {
			return nil, err
		}
	}
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	return s.store.ListTasks(ctx, userFilter, wsFilter, strings.TrimSpace(statusFilter), limit)
}

// GetTaskForWorkspace fetches task state for callers that already authorized the workspace resource (canvas/drama reconciliation).
func (s *Service) GetTaskForWorkspace(ctx context.Context, actor iam.SubjectContext, workspaceID, taskID string) (*catalog.Task, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	if err := s.checkWorkspaceAccess(ctx, actor, workspaceID); err != nil {
		return nil, err
	}
	t, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if !actor.Access.IsSuperAdmin && !iam.HasPermission(actor.Access, PermissionCatalogManage) &&
		t.WorkspaceID != "" && workspaceID != "" && t.WorkspaceID != workspaceID {
		return nil, iam.NewError(403, "permission_denied", "任务不属于当前工作空间")
	}
	return t, nil
}

// AuthorizeOutputMedia verifies whether actor can read outputs/<workspaceID>/<taskID>.* media objects.
func (s *Service) AuthorizeOutputMedia(ctx context.Context, actor iam.SubjectContext, workspaceID, taskID string) error {
	if actor.UserID == "" {
		return iam.NewError(401, "authentication_required", "需要登录")
	}
	if actor.Access.IsSuperAdmin {
		return nil
	}
	if strings.Contains(strings.ToLower(workspaceID), "avatar") {
		return iam.NewError(403, "avatar_admin_required", "数字人媒体仅限超级管理员访问")
	}
	if taskID != "" {
		t, err := s.store.GetTask(ctx, taskID)
		if err == nil && t != nil {
			if catalog.IsAvatarSlot(t.SlotCode) {
				return iam.NewError(403, "avatar_admin_required", "数字人媒体仅限超级管理员访问")
			}
			if t.UserID == actor.UserID || iam.HasPermission(actor.Access, PermissionCatalogManage) {
				return nil
			}
			if t.WorkspaceID != "" {
				return s.checkWorkspaceAccess(ctx, actor, t.WorkspaceID)
			}
		}
	}
	if workspaceID != "" {
		return s.checkWorkspaceAccess(ctx, actor, workspaceID)
	}
	return nil
}

func (s *Service) GetTask(ctx context.Context, actor iam.SubjectContext, taskID string) (*catalog.Task, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	t, err := s.store.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if t.UserID != actor.UserID && !iam.HasPermission(actor.Access, PermissionCatalogManage) {
		return nil, iam.NewError(403, "permission_denied", "无权查看其他成员的异步任务")
	}
	return t, nil
}

func (s *Service) CancelTask(ctx context.Context, actor iam.SubjectContext, taskID string) (*catalog.Task, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	return s.store.CancelTask(ctx, taskID, actor.UserID, iam.HasPermission(actor.Access, PermissionCatalogManage))
}

func (s *Service) RetryTask(ctx context.Context, actor iam.SubjectContext, taskID string) (*catalog.Task, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	return s.store.RetryTask(ctx, taskID, actor.UserID, iam.HasPermission(actor.Access, PermissionCatalogManage))
}

func (s *Service) DeleteTask(ctx context.Context, actor iam.SubjectContext, taskID string) (*catalog.Task, error) {
	if actor.UserID == "" {
		return nil, iam.NewError(401, "authentication_required", "需要登录")
	}
	return s.store.DeleteTask(ctx, taskID, actor.UserID, iam.HasPermission(actor.Access, PermissionCatalogManage))
}

func (s *Service) ClaimNextTask(ctx context.Context) (*catalog.Task, error) {
	tok, err := s.newID("lease_")
	if err != nil {
		return nil, err
	}
	return s.store.ClaimNextTask(ctx, tok, defaultLeaseTTL, s.now())
}

func (s *Service) RenewTaskLease(ctx context.Context, taskID, leaseToken string) error {
	return s.store.RenewTaskLease(ctx, taskID, leaseToken, defaultLeaseTTL, s.now())
}

func (s *Service) CompleteTask(ctx context.Context, input CompleteTaskInput) error {
	if input.Usage.ID == "" {
		id, err := s.newID("usg_")
		if err != nil {
			return err
		}
		input.Usage.ID = id
	}
	return s.store.CompleteTask(ctx, input, s.now())
}

func (s *Service) ReclaimExpiredLeases(ctx context.Context, actor iam.SubjectContext) (int, error) {
	if err := requireManageCatalog(actor); err != nil {
		return 0, err
	}
	return s.store.ReclaimExpiredLeases(ctx, s.now())
}

func (s *Service) SummarizeUsage(ctx context.Context, actor iam.SubjectContext, deptIDFilter string) ([]catalog.UsageSummary, error) {
	if err := requireManageCatalog(actor); err != nil {
		return nil, err
	}
	return s.store.ListUsageSummaries(ctx, strings.TrimSpace(deptIDFilter))
}

func checkModelGrant(ctx context.Context, store Store, actor iam.SubjectContext, modelID string) error {
	if actor.Access.IsSuperAdmin {
		return nil
	}
	hasModelRules := false
	for _, g := range actor.Access.ResourceGrants {
		if g.ResourceType == iam.ResourceModel {
			hasModelRules = true
			break
		}
	}
	if !hasModelRules {
		return nil
	}
	if iam.CanAccessResource(actor.Access, iam.ResourceModel, modelID) {
		return nil
	}
	if m, err := store.GetModel(ctx, modelID); err == nil && m.ModelCode != "" {
		if iam.CanAccessResource(actor.Access, iam.ResourceModel, m.ModelCode) {
			return nil
		}
	}
	return iam.NewError(403, "permission_denied", "当前角色未被授权调用该模型")
}

// InferenceEndpoint resolves the compute node assigned when the task was queued.
func (s *Service) InferenceEndpoint(ctx context.Context, id string) (string, error) {
	node, err := s.store.GetComputeNode(ctx, id)
	if err != nil {
		return "", err
	}
	return node.EndpointURL, nil
}
