package httpapi

import (
	"errors"
	"net/http"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/avatarapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/avatar"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type avatarPlaceholderResponse struct {
	Items       []any  `json:"items"`
	PhaseStatus string `json:"phase_status"`
}

func requireAvatarAccess(w http.ResponseWriter, r *http.Request, iamSvc *iamapp.Service) (iam.SubjectContext, bool) {
	if !requireIAMService(w, iamSvc) {
		return iam.SubjectContext{}, false
	}
	if err := iamSvc.CheckAvatarAccess(sessionFromContext(r.Context())); err != nil {
		writeIAMError(w, err)
		return iam.SubjectContext{}, false
	}
	subj, _, ok := subjectFromRequest(r)
	if !ok {
		WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
		return iam.SubjectContext{}, false
	}
	return subj, true
}

func writeAvatarError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var aErr *avatar.Error
	if errors.As(err, &aErr) {
		status := aErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, aErr.Code, aErr.Message, aErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	writeDomainStorageError(w, err, "数字人演播厅存储或数据库写入失败")
}

func handleAvatarGuard(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireAvatarAccess(w, r, svc); !ok {
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "数字人演播厅占位接口仅支持 GET 查询")
			return
		}
		WriteJSON(w, http.StatusOK, avatarPlaceholderResponse{
			Items:       []any{},
			PhaseStatus: "placeholder",
		})
	}
}

func handleListAvatarProfiles(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			WriteJSON(w, http.StatusOK, avatarPlaceholderResponse{Items: []any{}, PhaseStatus: "placeholder"})
			return
		}
		items, err := svc.ListProfiles(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateAvatarProfile(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "数字人服务未启用")
			return
		}
		var body avatarapp.CreateProfileInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateProfile(r.Context(), subj, body)
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleListAvatarJobs(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			WriteJSON(w, http.StatusOK, avatarPlaceholderResponse{Items: []any{}, PhaseStatus: "placeholder"})
			return
		}
		items, err := svc.ListJobs(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateAvatarJob(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "数字人服务未启用")
			return
		}
		var body avatarapp.CreateScienceJobInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateScienceVideoJob(r.Context(), subj, body)
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleAvatarWebRTCSignal(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "数字人演播厅占位接口仅支持 GET 查询")
			return
		}
		var body avatar.WebRTCSignalRequest
		if !DecodeJSON(w, r, &body) {
			return
		}
		res, err := svc.NegotiateWebRTC(r.Context(), subj, body)
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleListAvatarLiveSessions(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			WriteJSON(w, http.StatusOK, avatarPlaceholderResponse{Items: []any{}, PhaseStatus: "placeholder"})
			return
		}
		items, err := svc.ListLiveSessions(r.Context(), subj, r.URL.Query().Get("workspace_id"))
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleStartAvatarLiveSession(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "数字人服务未启用")
			return
		}
		var body avatarapp.StartLiveSessionInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.StartLiveSession(r.Context(), subj, body)
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleEnqueueAvatarLiveDanmaku(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "数字人服务未启用")
			return
		}
		var body avatarapp.EnqueueDanmakuInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.EnqueueLiveDanmaku(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleSwitchAvatarLiveState(iamSvc *iamapp.Service, svc *avatarapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subj, ok := requireAvatarAccess(w, r, iamSvc)
		if !ok {
			return
		}
		if svc == nil {
			w.Header().Set("Allow", http.MethodGet)
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "数字人服务未启用")
			return
		}
		var body avatarapp.SwitchLiveStateInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.SwitchLiveState(r.Context(), subj, r.PathValue("id"), body.State)
		if err != nil {
			writeAvatarError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}
