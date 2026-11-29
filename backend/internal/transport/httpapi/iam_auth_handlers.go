package httpapi

import (
	"net"
	"net/http"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type registerRequestBody struct {
	Email       string  `json:"email"`
	Password    string  `json:"password"`
	DisplayName string  `json:"display_name"`
	EmployeeNo  *string `json:"employee_no"`
}

type loginRequestBody struct {
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
}

func handleGetSession(svc *iamapp.Service, _ bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		payload, err := svc.GetSession(r.Context(), readSessionCookie(r))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, payload)
	}
}

func handleRegister(svc *iamapp.Service, secureCookie bool, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body registerRequestBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		payload, rawToken, sess, err := svc.Register(r.Context(), iamapp.RegisterInput{
			Email:       body.Email,
			Password:    body.Password,
			DisplayName: body.DisplayName,
			EmployeeNo:  body.EmployeeNo,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		SetSessionCookie(w, rawToken, secureCookie, sess.ExpiresAt)
		WriteJSON(w, http.StatusCreated, payload)
	}
}

func handleLogin(svc *iamapp.Service, secureCookie bool, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body loginRequestBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		payload, rawToken, sess, err := svc.Login(r.Context(), iamapp.LoginInput{
			Identifier: body.Identifier,
			Password:   body.Password,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		SetSessionCookie(w, rawToken, secureCookie, sess.ExpiresAt)
		WriteJSON(w, http.StatusOK, payload)
	}
}

func handleLogout(svc *iamapp.Service, secureCookie bool, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		actor := sessionFromContext(r.Context())
		if actor == nil {
			WriteError(w, http.StatusUnauthorized, "authentication_required", "请先登录后再退出")
			return
		}
		if err := svc.Logout(r.Context(), actor, extractRequestMeta(w, r, trustedProxies)); err != nil {
			writeIAMError(w, err)
			return
		}
		ClearSessionCookie(w, secureCookie)
		WriteJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
	}
}

func handleListWorkspaces(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		items, err := svc.ListWorkspaces(r.Context(), sessionFromContext(r.Context()))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		if items == nil {
			items = []iam.Workspace{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}
