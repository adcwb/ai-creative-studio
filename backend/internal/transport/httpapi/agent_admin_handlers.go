package httpapi

import (
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/agentapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/connectorapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/app/douyinapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/agentic"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/connector"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/douyin"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

func requireAgentService(w http.ResponseWriter, svc *agentapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "database_unavailable", "Agent、Skills 与 MCP 服务尚未就绪")
	return false
}

func writeAgentError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var agErr *agentic.Error
	if errors.As(err, &agErr) {
		status := agErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, agErr.Code, agErr.Message, agErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	WriteError(w, http.StatusInternalServerError, "storage_error", "Agent 服务内部处理失败")
}

func handleListSkills(svc *agentapp.Service, adminView bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListSkills(r.Context(), subj, adminView)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		if items == nil {
			items = []agentic.Skill{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateSkill(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.CreateSkillInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateSkill(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handlePublishSkillVersion(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.PublishSkillVersionInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.PublishSkillVersion(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, updated)
	}
}

func handleListSkillVersions(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListSkillVersions(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAgentError(w, err)
			return
		}
		if items == nil {
			items = []agentic.SkillVersion{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleDryRunSkill(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			Prompt string         `json:"prompt"`
			Inputs map[string]any `json:"inputs_json"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		run, err := svc.DryRunSkill(r.Context(), subj, r.PathValue("id"), body.Prompt, body.Inputs)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, run)
	}
}

func handleListMCPServers(svc *agentapp.Service, adminView bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, roleCodes, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListMCPServers(r.Context(), subj, adminView, roleCodes)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		if items == nil {
			items = []agentic.MCPServer{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateMCPServer(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.CreateMCPServerInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		created, err := svc.CreateMCPServer(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, created)
	}
}

func handleUpdateMCPServer(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.UpdateMCPServerInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.UpdateMCPServer(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, updated)
	}
}

func handleDeleteMCPServer(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		id := r.PathValue("id")
		if err := svc.DeleteMCPServer(r.Context(), subj, id); err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
	}
}

func handleProbeMCPServer(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		srv, err := svc.ProbeMCPServer(r.Context(), subj, r.PathValue("id"))
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, srv)
	}
}

func requireDouyinService(w http.ResponseWriter, svc *douyinapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "service_unavailable", "抖音 CLI 集成服务尚未初始化")
	return false
}

func writeDouyinError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var dErr *douyin.Error
	if errors.As(err, &dErr) {
		status := dErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, dErr.Code, dErr.Message, dErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	WriteError(w, http.StatusInternalServerError, "storage_error", "抖音集成服务处理失败")
}

func parseIntQuery(r *http.Request, key string, fallback int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func parseInt64Query(r *http.Request, key string, fallback int64) int64 {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}
	return v
}

func handleDouyinAdminStatus(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		report, err := svc.GetAdminStatus(r.Context(), subj)
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, report)
	}
}

func handleDouyinAdminInstall(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		report, err := svc.InstallCLI(r.Context(), subj)
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, report)
	}
}

func handleDouyinUserStatus(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		report, err := svc.GetUserStatus(r.Context(), subj)
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, report)
	}
}

func handleDouyinAuthBegin(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			Force bool `json:"force"`
		}
		if r.ContentLength > 0 {
			if !DecodeJSON(w, r, &body) {
				return
			}
		}
		res, err := svc.BeginAuth(r.Context(), subj, body.Force)
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleDouyinAuthComplete(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		res, err := svc.CompleteAuth(r.Context(), subj)
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleDouyinAuthLogout(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.Logout(r.Context(), subj); err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"logged_out": true})
	}
}

func handleDouyinListVideos(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		res, err := svc.ListVideos(r.Context(), subj, parseIntQuery(r, "count", 10), parseInt64Query(r, "cursor", 0))
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleDouyinListFavorites(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		res, err := svc.ListFavorites(r.Context(), subj, parseIntQuery(r, "count", 10), parseInt64Query(r, "cursor", 0))
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleDouyinExtractVideoText(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			ItemID string `json:"item_id"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		res, err := svc.ExtractVideoText(r.Context(), subj, body.ItemID)
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleDouyinPublishPrep(svc *douyinapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireDouyinService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body douyin.PublishPrepInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		res, err := svc.PreparePublish(r.Context(), subj, body)
		if err != nil {
			writeDouyinError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func requireConnectorService(w http.ResponseWriter, svc *connectorapp.Service) bool {
	if svc != nil {
		return true
	}
	WriteError(w, http.StatusServiceUnavailable, "service_unavailable", "统一连接器服务尚未初始化")
	return false
}

func writeConnectorError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var cErr *connector.Error
	if errors.As(err, &cErr) {
		status := cErr.HTTPStatus
		if status < 400 || status > 599 {
			status = http.StatusBadRequest
		}
		WriteFieldError(w, status, cErr.Code, cErr.Message, cErr.Field)
		return
	}
	var iamErr *iam.Error
	if errors.As(err, &iamErr) {
		writeIAMError(w, err)
		return
	}
	WriteError(w, http.StatusInternalServerError, "storage_error", "连接器服务处理失败")
}

func handleListAdminConnectors(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListAdminConnectors(r.Context(), subj)
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleInstallConnector(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		res, err := svc.InstallConnector(r.Context(), subj, r.PathValue("code"))
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleUpdateConnectorConfig(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body connector.UpdateConfigInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		res, err := svc.UpdateConnectorConfig(r.Context(), subj, r.PathValue("code"), body)
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleListUserConnectors(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListUserConnectors(r.Context(), subj)
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleConnectorAuthBegin(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body connector.AuthBeginInput
		if r.ContentLength > 0 {
			if !DecodeJSON(w, r, &body) {
				return
			}
		}
		if body.RedirectOrigin == "" && r.Host != "" {
			scheme := "http"
			if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") || r.TLS != nil {
				scheme = "https"
			}
			body.RedirectOrigin = scheme + "://" + r.Host
		}
		res, err := svc.BeginAuth(r.Context(), subj, r.PathValue("code"), body)
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleConnectorAuthComplete(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		res, err := svc.CompleteAuth(r.Context(), subj, r.PathValue("code"))
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleConnectorAuthLogout(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.Logout(r.Context(), subj, r.PathValue("code")); err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"logged_out": true})
	}
}

func handleConnectorListResources(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		q := connector.ResourceQuery{
			Kind:   r.URL.Query().Get("kind"),
			Query:  r.URL.Query().Get("query"),
			Count:  parseIntQuery(r, "count", 10),
			Cursor: r.URL.Query().Get("cursor"),
		}
		res, err := svc.ListResources(r.Context(), subj, r.PathValue("code"), q)
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleConnectorReadResource(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		}
		if !DecodeJSON(w, r, &body) {
			return
		}
		res, err := svc.ReadResource(r.Context(), subj, r.PathValue("code"), body.ID, body.Kind)
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func handleConnectorPublishPrep(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireConnectorService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body connector.PublishPrepInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		res, err := svc.PreparePublish(r.Context(), subj, r.PathValue("code"), body)
		if err != nil {
			writeConnectorError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

func writeOAuthCallbackHTML(w http.ResponseWriter, status int, ok bool, title, message, accountLabel string) {
	badgeBg := "#132920"
	badgeColor := "#a7f3d0"
	badgeText := "授权成功"
	if !ok {
		badgeBg = "#351618"
		badgeColor = "#fecaca"
		badgeText = "授权未完成"
	}
	acctHTML := ""
	if strings.TrimSpace(accountLabel) != "" {
		acctHTML = fmt.Sprintf(`<p class="acct">账号：%s</p>`, html.EscapeString(accountLabel))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>%s</title>
  <style>
    body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0e1013;color:#f3f4f2;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;padding:24px;}
    .card{max-width:420px;width:100%%;background:#16191e;border:1px solid rgba(255,255,255,.1);border-radius:14px;padding:24px;box-sizing:border-box;text-align:center;}
    .badge{display:inline-block;padding:4px 12px;border-radius:999px;font-size:12px;font-weight:600;background:%s;color:%s;margin-bottom:14px;}
    h1{font-size:18px;margin:0 0 10px;font-weight:600;}
    p{margin:0 0 12px;font-size:14px;line-height:1.6;color:#b2b8c2;}
    .acct{color:#f3f4f2;font-weight:500;}
    button{margin-top:8px;padding:9px 18px;border-radius:8px;border:1px solid rgba(255,255,255,.16);background:#244b3b;color:#f3f4f2;font-size:13px;cursor:pointer;}
  </style>
</head>
<body>
  <div class="card">
    <span class="badge">%s</span>
    <h1>%s</h1>
    %s
    <p>%s</p>
    <button type="button" onclick="window.close()">关闭页面</button>
  </div>
</body>
</html>`,
		html.EscapeString(title),
		badgeBg,
		badgeColor,
		html.EscapeString(badgeText),
		html.EscapeString(title),
		acctHTML,
		html.EscapeString(message),
	)
}

func handleConnectorOAuthCallback(svc *connectorapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svc == nil {
			writeOAuthCallbackHTML(w, http.StatusServiceUnavailable, false, "连接器服务暂不可用", "统一连接器服务尚未初始化，请稍后重试。", "")
			return
		}
		if providerErr := strings.TrimSpace(r.URL.Query().Get("error")); providerErr != "" {
			desc := strings.TrimSpace(r.URL.Query().Get("error_description"))
			if desc == "" {
				desc = providerErr
			}
			writeOAuthCallbackHTML(w, http.StatusBadRequest, false, "平台授权已取消或失败", desc, "")
			return
		}
		code := r.PathValue("code")
		authCode := r.URL.Query().Get("code")
		state := r.URL.Query().Get("state")
		res, err := svc.HandleOAuthCallback(r.Context(), code, authCode, state)
		if err != nil {
			status := http.StatusBadRequest
			var cErr *connector.Error
			if errors.As(err, &cErr) && cErr.HTTPStatus >= 400 && cErr.HTTPStatus <= 599 {
				status = cErr.HTTPStatus
			}
			writeOAuthCallbackHTML(w, status, false, "扫码授权未完成", err.Error(), "")
			return
		}
		writeOAuthCallbackHTML(w, http.StatusOK, true, "连接器授权完成", res.Message, res.AccountLabel)
	}
}

// --- Editable Agent Profiles ---

func handleListAgentProfiles(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		items, err := svc.ListAgentProfiles(r.Context(), subj)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateAgentProfile(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.UpsertAgentProfileInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		item, err := svc.CreateAgentProfile(r.Context(), subj, body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, item)
	}
}

func handleUpdateAgentProfile(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		var body agentapp.UpsertAgentProfileInput
		if !DecodeJSON(w, r, &body) {
			return
		}
		item, err := svc.UpdateAgentProfile(r.Context(), subj, r.PathValue("id"), body)
		if err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, item)
	}
}

func handleDeleteAgentProfile(svc *agentapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireAgentService(w, svc) {
			return
		}
		subj, _, ok := subjectFromRequest(r)
		if !ok {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "需要登录")
			return
		}
		if err := svc.DeleteAgentProfile(r.Context(), subj, r.PathValue("id")); err != nil {
			writeAgentError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": r.PathValue("id")})
	}
}
