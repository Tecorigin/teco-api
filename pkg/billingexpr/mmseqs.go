package billingexpr

import (
	"fmt"
	"math"
	"strings"
)

const MMseqsPerQueryPrefix = "per_query:"

func RunMMseqsExpr(expression string, batch TokenParams, queryResidueCounts []int) (float64, string, error) {
	body, perQuery := strings.CutPrefix(expression, MMseqsPerQueryPrefix)
	if !perQuery {
		cost, trace, err := RunExpr(expression, batch)
		return cost, trace.MatchedTier, err
	}
	if strings.TrimSpace(body) == "" {
		return 0, "", fmt.Errorf("missing per-query price expression")
	}
	var total float64
	var tiers []string
	for _, count := range queryResidueCounts {
		residues := float64(count)
		cost, trace, err := RunExpr(body, TokenParams{
			SequenceCount: 1, ResidueCount: residues, TotalResidueCount: residues,
		})
		if err != nil {
			return 0, "", err
		}
		if cost < 0 || math.IsNaN(cost) || math.IsInf(cost, 0) {
			return 0, "", fmt.Errorf("invalid per-query price")
		}
		total += cost
		tiers = append(tiers, trace.MatchedTier)
	}
	if math.IsInf(total, 0) {
		return 0, "", fmt.Errorf("invalid sum of query prices")
	}
	return total, strings.Trim(strings.Join(tiers, ", "), ", "), nil
}
