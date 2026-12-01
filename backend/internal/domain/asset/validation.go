package asset

import "strings"

func ScopeCodeFromLevel(level int) string {
	switch level {
	case 1:
		return "self"
	case 2:
		return "group"
	case 3, 4:
		return "dept"
	case 5:
		return "company"
	default:
		return "self"
	}
}

func ScopeLevelFromCode(code string, fallbackLevel int) int {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "self":
		return 1
	case "group":
		return 2
	case "dept":
		if fallbackLevel == 4 {
			return 4
		}
		return 3
	case "company":
		return 5
	default:
		if fallbackLevel >= 1 && fallbackLevel <= 5 {
			return fallbackLevel
		}
		return 1
	}
}

func ValidateAsset(a *Asset) error {
	if a == nil {
		return ErrValidation("asset", "资产不能为空")
	}
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" {
		return ErrValidation("name", "资产名称不能为空")
	}
	switch a.Kind {
	case KindCharacter, KindScene, KindProp, KindBrand, KindAudio, KindImage, KindVideo:
	default:
		return ErrValidation("kind", "资产类型必须为 character、scene、prop、brand、audio、image 或 video")
	}
	a.ScopeLevel = ScopeLevelFromCode(a.ScopeCode, a.ScopeLevel)
	if a.ScopeLevel < 1 || a.ScopeLevel > 5 {
		return ErrValidation("scope_level", "数据可见范围必须在 1 到 5 之间")
	}
	a.ScopeCode = ScopeCodeFromLevel(a.ScopeLevel)
	if a.LockedVersion <= 0 {
		a.LockedVersion = 1
	}
	return nil
}
