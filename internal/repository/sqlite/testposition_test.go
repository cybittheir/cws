package sqlite

import (
	"context"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func testPositionID(t *testing.T, s *Store, companyID int, name string) int {
	t.Helper()

	ctx := context.Background()

	positions, err := s.Positions(ctx, companyID)
	if err != nil {
		t.Fatalf("Positions() = %v, want nil", err)
	}

	for _, position := range positions {
		if strings.EqualFold(position.Name, name) {
			return position.ID
		}
	}

	positionID, err := s.CreatePosition(
		ctx, 0, companyID, name, domain.PositionRankDefault,
	)
	if err != nil {
		t.Fatalf("CreatePosition() = %v, want nil", err)
	}

	return positionID
}
