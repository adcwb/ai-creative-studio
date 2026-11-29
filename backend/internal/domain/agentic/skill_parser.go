package agentic

import (
	"strconv"
	"strings"
)

func ValidateSlug(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if len(v) < 2 || len(v) > 64 {
		return "", NewFieldError(400, "invalid_input", "Skill slug 长度需在 2 至 64 个字符之间", "slug")
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return "", NewFieldError(400, "invalid_input", "Skill slug 仅允许小写字母、数字、连字符和下划线", "slug")
	}
	return v, nil
}

func ValidateSemver(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return "", NewFieldError(400, "invalid_input", "版本号必须符合 x.y.z 语义化格式", "semver")
	}
	for _, p := range parts {
		if p == "" {
			return "", NewFieldError(400, "invalid_input", "版本号各段不能为空", "semver")
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return "", NewFieldError(400, "invalid_input", "版本号必须由非负整数组成", "semver")
		}
	}
	return v, nil
}

// ParseSkillMarkdown validates and extracts YAML frontmatter and Markdown instructions from a SKILL.md document.
func ParseSkillMarkdown(raw string) (*ParsedSkillDoc, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	trimmed := strings.TrimSpace(normalized)
	if !strings.HasPrefix(trimmed, "---\n") {
		return nil, ErrSkillParse("skill_markdown", "SKILL.md 必须以 YAML Frontmatter (---) 开头")
	}
	rest := trimmed[4:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return nil, ErrSkillParse("skill_markdown", "SKILL.md 缺少结束的 --- 分隔符")
	}
	frontmatter := rest[:endIdx]
	body := strings.TrimSpace(rest[endIdx+4:])
	if body == "" {
		return nil, ErrSkillParse("skill_markdown", "SKILL.md 指令正文不能为空")
	}

	doc := &ParsedSkillDoc{
		Category:     "general",
		StudioDomain: "all",
		Body:         body,
	}
	var currentListKey string
	for _, line := range strings.Split(frontmatter, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "- ") && currentListKey == "tools" {
			item := strings.Trim(strings.TrimSpace(strings.TrimPrefix(t, "- ")), `"'`)
			if item != "" {
				doc.Tools = append(doc.Tools, item)
			}
			continue
		}
		colon := strings.IndexByte(t, ':')
		if colon <= 0 {
			return nil, ErrSkillParse("skill_markdown", "YAML Frontmatter 行格式无效: "+t)
		}
		key := strings.TrimSpace(t[:colon])
		val := strings.TrimSpace(t[colon+1:])
		currentListKey = key

		valClean := strings.Trim(val, `"'`)
		switch key {
		case "name":
			doc.Name = valClean
		case "slug":
			doc.Slug = valClean
		case "category":
			if valClean != "" {
				doc.Category = valClean
			}
		case "studio_domain":
			if valClean != "" {
				doc.StudioDomain = valClean
			}
		case "description":
			doc.Description = valClean
		case "tools":
			if val != "" {
				doc.Tools = parseInlineYAMLList(val)
			}
		}
	}

	if strings.TrimSpace(doc.Name) == "" {
		return nil, ErrSkillParse("skill_markdown", "SKILL.md Frontmatter 缺少必填字段 name")
	}
	if strings.TrimSpace(doc.Description) == "" {
		return nil, ErrSkillParse("skill_markdown", "SKILL.md Frontmatter 缺少必填字段 description")
	}
	if doc.Slug != "" {
		if _, err := ValidateSlug(doc.Slug); err != nil {
			return nil, err
		}
	}
	return doc, nil
}

func parseInlineYAMLList(raw string) []string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = s[1 : len(s)-1]
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		item := strings.Trim(strings.TrimSpace(part), `"'`)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}
