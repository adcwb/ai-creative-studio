package iamapp

import (
	"context"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
)

// ListWorkspaces returns personal, active non-pending department, and non-archived group workspaces visible to actor.
func (s *Service) ListWorkspaces(ctx context.Context, actor *ResolvedSession) ([]iam.Workspace, error) {
	if err := requireAuthenticated(actor); err != nil {
		return nil, err
	}
	items, err := s.repo.ListWorkspacesForUser(ctx, actor.User.ID)
	if err != nil {
		return nil, err
	}
	return nonNilWorkspaces(items), nil
}
