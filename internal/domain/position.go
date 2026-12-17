package domain

// Position is a company-scoped job title. Rank orders positions from the most
// senior (lower value) to the least senior.
type Position struct {
	ID        int
	CompanyID int
	Name      string
	Rank      int
	Employees int
}

// PositionRankMin and PositionRankMax bound the editable position rank.
const (
	PositionRankMin     = 1
	PositionRankMax     = 9999
	PositionRankDefault = 100
)

// ValidPositionRank reports whether rank is within the editable range.
func ValidPositionRank(rank int) bool {
	return rank >= PositionRankMin && rank <= PositionRankMax
}
