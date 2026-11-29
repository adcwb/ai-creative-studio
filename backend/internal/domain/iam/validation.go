package iam

import "strings"

// NormalizeEmail validates and canonicalizes an email address using pure Go string checks.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if len(email) < 3 || len(email) > 254 {
		return "", NewFieldError(400, "invalid_input", "请输入有效的企业邮箱地址", "email")
	}
	for i := 0; i < len(email); i++ {
		b := email[i]
		if b <= 0x20 || b == 0x7f {
			return "", NewFieldError(400, "invalid_input", "邮箱地址不能包含空白或控制字符", "email")
		}
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 || at != strings.LastIndexByte(email, '@') {
		return "", NewFieldError(400, "invalid_input", "请输入有效的企业邮箱地址", "email")
	}
	local := email[:at]
	domain := email[at+1:]
	if len(local) == 0 || len(local) > 64 || strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return "", NewFieldError(400, "invalid_input", "邮箱用户名格式无效", "email")
	}
	for i := 0; i < len(local); i++ {
		if !isValidLocalChar(local[i]) {
			return "", NewFieldError(400, "invalid_input", "邮箱用户名包含不支持的字符", "email")
		}
	}
	if !isValidDomain(domain) {
		return "", NewFieldError(400, "invalid_input", "邮箱域名格式无效", "email")
	}
	return email, nil
}

func isValidLocalChar(b byte) bool {
	if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') {
		return true
	}
	switch b {
	case '.', '_', '-', '+', '!':
		return true
	default:
		return false
	}
}

func isValidDomain(domain string) bool {
	if len(domain) < 3 || len(domain) > 253 || !strings.Contains(domain, ".") {
		return false
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}
	for i, lbl := range labels {
		if len(lbl) == 0 || len(lbl) > 63 || lbl[0] == '-' || lbl[len(lbl)-1] == '-' {
			return false
		}
		for j := 0; j < len(lbl); j++ {
			b := lbl[j]
			if !((b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-') {
				return false
			}
		}
		if i == len(labels)-1 && len(lbl) < 2 {
			return false
		}
	}
	return true
}

// CheckEmailDomainAllowed verifies that a normalized email's domain is in allowedDomains when non-empty.
func CheckEmailDomainAllowed(email string, allowedDomains []string) error {
	var cleaned []string
	for _, d := range allowedDomains {
		trimmed := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(d), "@"))
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return nil
	}
	at := strings.LastIndexByte(email, '@')
	if at < 0 || at == len(email)-1 {
		return NewFieldError(400, "invalid_input", "请输入有效的企业邮箱地址", "email")
	}
	domain := strings.ToLower(strings.TrimSpace(email[at+1:]))
	for _, allowed := range cleaned {
		if domain == allowed {
			return nil
		}
	}
	return NewFieldError(403, "registration_domain_denied", "仅允许授权企业邮箱域名自助注册", "email")
}

// ValidateEmailDomain is an alias for CheckEmailDomainAllowed.
func ValidateEmailDomain(email string, allowedDomains []string) error {
	return CheckEmailDomainAllowed(email, allowedDomains)
}

// ValidatePassword enforces the 12..128 byte independent password requirement.
func ValidatePassword(password string) error {
	if len(password) < 12 || len(password) > 128 {
		return NewFieldError(400, "invalid_input", "密码至少12字节，最多128字节", "password")
	}
	if strings.ContainsRune(password, '\x00') || strings.TrimSpace(password) == "" {
		return NewFieldError(400, "invalid_input", "密码不能全部为空白或包含空字符", "password")
	}
	return nil
}

// ValidateDisplayName validates and trims a user's display name (1..80 runes).
func ValidateDisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	runeLen := len([]rune(name))
	if runeLen < 1 || runeLen > 80 {
		return "", NewFieldError(400, "invalid_input", "姓名/昵称长度须在 1 到 80 个字符之间", "display_name")
	}
	if strings.ContainsAny(name, "\x00\r\n") {
		return "", NewFieldError(400, "invalid_input", "姓名/昵称包含无效控制字符", "display_name")
	}
	return name, nil
}

// ValidateEmployeeNo validates an optional employee number (<=64 chars, no whitespace/control chars).
func ValidateEmployeeNo(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*raw)
	if v == "" {
		return nil, nil
	}
	if len(v) > 64 || strings.ContainsAny(v, "\x00\r\n\t ") {
		return nil, NewFieldError(400, "invalid_input", "工号长度不能超过 64 且不能包含空白字符", "employee_no")
	}
	return &v, nil
}

// ValidateDeptName validates a department name (1..80 runes).
func ValidateDeptName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	runeLen := len([]rune(name))
	if runeLen < 1 || runeLen > 80 {
		return "", NewFieldError(400, "invalid_input", "部门名称长度须在 1 到 80 个字符之间", "name")
	}
	if strings.ContainsAny(name, "\x00\r\n") {
		return "", NewFieldError(400, "invalid_input", "部门名称包含无效控制字符", "name")
	}
	return name, nil
}

// ValidateCode validates an identifier code (group/role code, 1..64 ASCII [a-zA-Z0-9_-]).
func ValidateCode(raw, field string) (string, error) {
	code := strings.TrimSpace(raw)
	if len(code) < 1 || len(code) > 64 {
		return "", NewFieldError(400, "invalid_input", "编码长度须在 1 到 64 个字符之间", field)
	}
	for i := 0; i < len(code); i++ {
		b := code[i]
		ok := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
		if !ok {
			return "", NewFieldError(400, "invalid_input", "编码仅支持字母、数字、下划线和连字符", field)
		}
	}
	return code, nil
}

// ValidateDataScope ensures scope is within 1..5.
func ValidateDataScope(scope DataScope) error {
	if scope < ScopeSelf || scope > ScopeAllPublic {
		return NewFieldError(400, "invalid_data_scope", "数据范围级别必须在 1 到 5 之间", "data_scope")
	}
	return nil
}

// ValidateGroupMemberRole validates a group member role string.
func ValidateGroupMemberRole(role GroupMemberRole) error {
	switch role {
	case GroupMemberOwner, GroupMemberLead, GroupMemberMember:
		return nil
	default:
		return NewFieldError(400, "invalid_input", "项目组成员角色必须为 owner、lead 或 member", "member_role")
	}
}

// ValidateUserStatus validates user status transitions.
func ValidateUserStatus(status UserStatus) error {
	switch status {
	case UserStatusPendingAssignment, UserStatusActive, UserStatusDisabled, UserStatusLocked:
		return nil
	default:
		return NewFieldError(400, "invalid_input", "无效的用户状态", "status")
	}
}

// ValidateDeptStatus validates department status values.
func ValidateDeptStatus(status DeptStatus) error {
	switch status {
	case DeptStatusActive, DeptStatusDisabled:
		return nil
	default:
		return NewFieldError(400, "invalid_input", "无效的部门状态", "status")
	}
}
