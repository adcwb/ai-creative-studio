package httpapi

import (
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/adcwb/ai-creative-studio/backend/internal/app/iamapp"
	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

type createDepartmentBody struct {
	ParentID     *string `json:"parent_id"`
	Name         string  `json:"name"`
	LeaderUserID *string `json:"leader_user_id"`
	SortOrder    int     `json:"sort_order"`
}

type updateDepartmentBody struct {
	ParentID     iamapp.OptionalString `json:"parent_id"`
	Name         *string               `json:"name"`
	LeaderUserID iamapp.OptionalString `json:"leader_user_id"`
	SortOrder    *int                  `json:"sort_order"`
	Status       *iam.DeptStatus       `json:"status"`
}

type updateUserAssignmentBody struct {
	PrimaryDeptID iamapp.OptionalString `json:"primary_dept_id"`
	RoleIDs       *[]string             `json:"role_ids"`
	GroupIDs      *[]string             `json:"group_ids"`
	Status        *iam.UserStatus       `json:"status"`
	DisplayName   *string               `json:"display_name"`
	EmployeeNo    iamapp.OptionalString `json:"employee_no"`
}

type createGroupBody struct {
	Name        string   `json:"name"`
	Code        string   `json:"code"`
	Description string   `json:"description"`
	OwnerUserID *string  `json:"owner_user_id"`
	RoleIDs     []string `json:"role_ids"`
}

type updateGroupBody struct {
	Name        *string               `json:"name"`
	Description *string               `json:"description"`
	OwnerUserID iamapp.OptionalString `json:"owner_user_id"`
	Archived    *bool                 `json:"archived"`
	RoleIDs     *[]string             `json:"role_ids"`
}

type replaceGroupMembersBody struct {
	Members []iam.GroupMemberAssignment `json:"members"`
}

type createRoleBody struct {
	Code           string                  `json:"code"`
	Name           string                  `json:"name"`
	Description    string                  `json:"description"`
	DataScope      iam.DataScope           `json:"data_scope"`
	Permissions    []string                `json:"permissions"`
	ResourceGrants []iam.RoleResourceGrant `json:"resource_grants"`
}

type updateRoleBody struct {
	Name           *string                  `json:"name"`
	Description    *string                  `json:"description"`
	DataScope      *iam.DataScope           `json:"data_scope"`
	Permissions    *[]string                `json:"permissions"`
	ResourceGrants *[]iam.RoleResourceGrant `json:"resource_grants"`
}

func handleListDepartments(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var filter iamapp.ListDepartmentsFilter
		if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
			s := iam.DeptStatus(st)
			filter.Status = &s
		}
		if inc := strings.TrimSpace(r.URL.Query().Get("include_disabled")); inc == "true" || inc == "1" {
			filter.IncludeDisabled = true
		}
		items, err := svc.ListDepartments(r.Context(), sessionFromContext(r.Context()), filter)
		if err != nil {
			writeIAMError(w, err)
			return
		}
		if items == nil {
			items = []iam.Department{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateDepartment(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body createDepartmentBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		dept, err := svc.CreateDepartment(r.Context(), sessionFromContext(r.Context()), iamapp.CreateDepartmentInput{
			ParentID:     body.ParentID,
			Name:         body.Name,
			LeaderUserID: body.LeaderUserID,
			SortOrder:    body.SortOrder,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, dept)
	}
}

func handleUpdateDepartment(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body updateDepartmentBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		dept, err := svc.UpdateDepartment(r.Context(), sessionFromContext(r.Context()), r.PathValue("id"), iamapp.UpdateDepartmentInput{
			ParentID:     body.ParentID,
			Name:         body.Name,
			LeaderUserID: body.LeaderUserID,
			SortOrder:    body.SortOrder,
			Status:       body.Status,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, dept)
	}
}

func handleDeleteDepartment(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		id := r.PathValue("id")
		if err := svc.DeleteDepartment(r.Context(), sessionFromContext(r.Context()), id, extractRequestMeta(w, r, trustedProxies)); err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
	}
}

func handleListUsers(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		filter := iamapp.ListUsersFilter{
			DeptID: r.URL.Query().Get("dept_id"),
			Query:  r.URL.Query().Get("q"),
		}
		if st := strings.TrimSpace(r.URL.Query().Get("status")); st != "" {
			s := iam.UserStatus(st)
			filter.Status = &s
		}
		items, total, err := svc.ListUsers(r.Context(), sessionFromContext(r.Context()), filter)
		if err != nil {
			writeIAMError(w, err)
			return
		}
		if items == nil {
			items = []iamapp.UserSummary{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
	}
}

func handleUpdateUserAssignment(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body updateUserAssignmentBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		user, err := svc.UpdateUserAssignment(r.Context(), sessionFromContext(r.Context()), r.PathValue("id"), iamapp.UpdateUserAssignmentInput{
			PrimaryDeptID: body.PrimaryDeptID,
			RoleIDs:       body.RoleIDs,
			GroupIDs:      body.GroupIDs,
			Status:        body.Status,
			DisplayName:   body.DisplayName,
			EmployeeNo:    body.EmployeeNo,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, user)
	}
}

func handleListGroups(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var filter iamapp.ListGroupsFilter
		if inc := strings.TrimSpace(r.URL.Query().Get("include_archived")); inc == "true" || inc == "1" {
			filter.IncludeArchived = true
		}
		items, err := svc.ListGroups(r.Context(), sessionFromContext(r.Context()), filter)
		if err != nil {
			writeIAMError(w, err)
			return
		}
		if items == nil {
			items = []iam.Group{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateGroup(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body createGroupBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		grp, err := svc.CreateGroup(r.Context(), sessionFromContext(r.Context()), iamapp.CreateGroupInput{
			Name:        body.Name,
			Code:        body.Code,
			Description: body.Description,
			OwnerUserID: body.OwnerUserID,
			RoleIDs:     body.RoleIDs,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, grp)
	}
}

func handleUpdateGroup(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body updateGroupBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		grp, err := svc.UpdateGroup(r.Context(), sessionFromContext(r.Context()), r.PathValue("id"), iamapp.UpdateGroupInput{
			Name:        body.Name,
			Description: body.Description,
			OwnerUserID: body.OwnerUserID,
			Archived:    body.Archived,
			RoleIDs:     body.RoleIDs,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, grp)
	}
}

func handleListGroupMembers(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		groupID := r.PathValue("id")
		members, err := svc.ListGroupMembers(r.Context(), sessionFromContext(r.Context()), groupID)
		if err != nil {
			writeIAMError(w, err)
			return
		}
		if members == nil {
			members = []iam.GroupMember{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{
			"group_id": groupID,
			"members":  members,
		})
	}
}

func handleSetGroupMembers(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body replaceGroupMembersBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		groupID := r.PathValue("id")
		members, err := svc.SetGroupMembers(r.Context(), sessionFromContext(r.Context()), groupID, body.Members, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		if members == nil {
			members = []iam.GroupMember{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{
			"group_id": groupID,
			"members":  members,
		})
	}
}

func handleListRoles(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		items, err := svc.ListRoles(r.Context(), sessionFromContext(r.Context()))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		if items == nil {
			items = []iam.Role{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleCreateRole(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body createRoleBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		role, err := svc.CreateRole(r.Context(), sessionFromContext(r.Context()), iamapp.CreateRoleInput{
			Code:           body.Code,
			Name:           body.Name,
			Description:    body.Description,
			DataScope:      body.DataScope,
			Permissions:    body.Permissions,
			ResourceGrants: body.ResourceGrants,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusCreated, role)
	}
}

func handleUpdateRole(svc *iamapp.Service, trustedProxies []*net.IPNet) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		var body updateRoleBody
		if !DecodeJSON(w, r, &body) {
			return
		}
		role, err := svc.UpdateRole(r.Context(), sessionFromContext(r.Context()), r.PathValue("id"), iamapp.UpdateRoleInput{
			Name:           body.Name,
			Description:    body.Description,
			DataScope:      body.DataScope,
			Permissions:    body.Permissions,
			ResourceGrants: body.ResourceGrants,
		}, extractRequestMeta(w, r, trustedProxies))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, role)
	}
}

func handleListPermissions(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		resp, err := svc.ListPermissions(r.Context(), sessionFromContext(r.Context()))
		if err != nil {
			writeIAMError(w, err)
			return
		}
		WriteJSON(w, http.StatusOK, resp)
	}
}

func handleListAuditLogs(svc *iamapp.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireIAMService(w, svc) {
			return
		}
		filter := iamapp.ListAuditLogsFilter{
			Action:      r.URL.Query().Get("action"),
			ActorUserID: r.URL.Query().Get("actor_user_id"),
		}
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 200 {
				WriteFieldError(w, http.StatusBadRequest, "invalid_input", "limit 必须为 1 到 200 之间的整数", "limit")
				return
			}
			filter.Limit = n
		}
		if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				WriteFieldError(w, http.StatusBadRequest, "invalid_input", "offset 必须为非负整数", "offset")
				return
			}
			filter.Offset = n
		}
		items, total, err := svc.ListAuditLogs(r.Context(), sessionFromContext(r.Context()), filter)
		if err != nil {
			writeIAMError(w, err)
			return
		}
		if items == nil {
			items = []iam.AuditLogEntry{}
		}
		WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
	}
}
