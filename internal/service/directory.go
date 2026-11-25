package service

import (
	"context"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

type DirectoryService struct {
	store repository.Store
}

func NewDirectory(store repository.Store) *DirectoryService {
	return &DirectoryService{store: store}
}

func (s *DirectoryService) List(
	ctx context.Context,
	companyID int,
	query string,
) ([]domain.DirectoryEntry, []domain.Department, int, int, error) {
	return s.store.Directory(ctx, companyID, query)
}

func (s *DirectoryService) Employee(
	ctx context.Context,
	companyID, userID int,
) (domain.DirectoryEntry, error) {
	return s.store.EmployeeByUser(ctx, companyID, userID)
}

func (s *DirectoryService) Update(
	ctx context.Context,
	userID, companyID, employeeID int,
	update repository.ContactUpdate,
) (domain.DirectoryEntry, error) {
	return s.store.UpdateOwnContacts(
		ctx,
		userID,
		companyID,
		employeeID,
		update,
	)
}
