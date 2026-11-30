package service

import (
	"context"

	"corporate-workspace/internal/repository"
)

func (s *InvitationService) Preview(ctx context.Context, token string) (repository.InvitationInfo, error) {
	return s.store.PeekInvitation(ctx, HashInvitationToken(token), s.now().UTC())
}

// Accept sets the first password, activates the account and returns who may sign in.
func (s *InvitationService) Accept(
	ctx context.Context,
	token, password string,
) (userID, companyID int, err error) {
	hash, err := hashSelfPassword(password)
	if err != nil {
		return 0, 0, err
	}

	return s.store.AcceptInvitation(ctx, HashInvitationToken(token), hash, s.now().UTC())
}
