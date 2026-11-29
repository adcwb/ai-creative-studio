package agentic

import (
	"errors"
	"testing"
)

func TestParseSkillMarkdown(t *testing.T) {
	doc, err := ParseSkillMarkdown(`---
name: 分镜拆解
slug: storyboard-breakdown
category: drama
studio_domain: drama
description: 将剧本拆解为十要素分镜
tools: [read_story_bible, batch_update_storyboard]
---

# 指令
1. 先阅读故事圣经。`)
	if err != nil {
		t.Fatalf("expected valid SKILL.md, got %v", err)
	}
	if doc.Name != "分镜拆解" || len(doc.Tools) != 2 || doc.Tools[1] != "batch_update_storyboard" {
		t.Fatalf("unexpected parsed doc: %#v", doc)
	}

	if _, err := ParseSkillMarkdown("# missing frontmatter"); err == nil {
		t.Fatal("expected parse error for missing frontmatter")
	}
}

func TestValidateMCPServerInput_StdioHardAllowlist(t *testing.T) {
	if err := ValidateMCPServerInput("comfy-mcp", "ComfyUI MCP", MCPStdio, "", "studio-mcp-comfy", 5000); err != nil {
		t.Fatalf("expected allowlisted stdio command to pass, got %v", err)
	}

	for _, badCmd := range []string{"/bin/sh", "bash -c id", "powershell", "python", "../evil"} {
		err := ValidateMCPServerInput("evil-mcp", "Evil", MCPStdio, "", badCmd, 5000)
		var agErr *Error
		if !errors.As(err, &agErr) || agErr.Code != "mcp_stdio_disallowed" {
			t.Fatalf("expected mcp_stdio_disallowed for %q, got %v", badCmd, err)
		}
	}
}
