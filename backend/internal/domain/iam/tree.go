package iam

import "strings"

// BuildAncestorsPath computes the canonical materialized path for a department node
// using leading and trailing slashes so prefix LIKE queries never match sibling prefixes
// (e.g., "/dept_a/" does not match "/dept_aa/").
func BuildAncestorsPath(parentPath, id string) string {
	cleanID := strings.Trim(strings.TrimSpace(id), "/")
	if cleanID == "" {
		return "/"
	}
	parent := strings.TrimSpace(parentPath)
	if parent == "" || parent == "/" {
		return "/" + cleanID + "/"
	}
	if !strings.HasPrefix(parent, "/") {
		parent = "/" + parent
	}
	if !strings.HasSuffix(parent, "/") {
		parent += "/"
	}
	return parent + cleanID + "/"
}

// ComputeAncestorsPath is an alias for BuildAncestorsPath.
func ComputeAncestorsPath(parentPath, id string) string {
	return BuildAncestorsPath(parentPath, id)
}

// IsDescendantOrSelf returns true if candidatePath is equal to or nested beneath ancestorPath.
func IsDescendantOrSelf(ancestorPath, candidatePath string) bool {
	if ancestorPath == "" || candidatePath == "" {
		return false
	}
	if !strings.HasSuffix(ancestorPath, "/") {
		ancestorPath += "/"
	}
	if !strings.HasSuffix(candidatePath, "/") {
		candidatePath += "/"
	}
	return strings.HasPrefix(candidatePath, ancestorPath)
}

// WouldCreateCycle checks whether moving a department at currentPath under a target parent
// at newParentPath would introduce a cycle (moving into itself or one of its descendants).
func WouldCreateCycle(currentPath, newParentPath string) bool {
	return IsDescendantOrSelf(currentPath, newParentPath)
}

// WouldCreateDeptCycle is an alias for WouldCreateCycle.
func WouldCreateDeptCycle(currentPath, newParentPath string) bool {
	return WouldCreateCycle(currentPath, newParentPath)
}

func normalizeTreePath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	core := strings.Trim(trimmed, "/")
	if core == "" {
		return "/"
	}
	return "/" + core + "/"
}

// ReparentSubtreePath rewrites candidatePath when the subtree rooted at oldPrefix is moved to newPrefix.
func ReparentSubtreePath(oldPrefix, newPrefix, candidatePath string) string {
	normOld := normalizeTreePath(oldPrefix)
	normNew := normalizeTreePath(newPrefix)
	normCandidate := normalizeTreePath(candidatePath)
	if normOld == "" || normOld == "/" || normNew == "" || normCandidate == "" {
		return candidatePath
	}
	if !strings.HasPrefix(normCandidate, normOld) {
		return candidatePath
	}
	suffix := strings.TrimPrefix(normCandidate, normOld)
	return normNew + suffix
}
