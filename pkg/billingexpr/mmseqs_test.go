package billingexpr

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMMseqsExpressionScope(t *testing.T) {
	expression := `total_residue_count <= 100 ? tier("low", total_residue_count / 100) : tier("high", total_residue_count / 100 * 2)`
	batch := TokenParams{SequenceCount: 2, ResidueCount: 75, TotalResidueCount: 150}
	counts := []int{100, 50}
	cost, tier, err := RunMMseqsExpr(expression, batch, counts)
	require.NoError(t, err)
	assert.Equal(t, 3.0, cost)
	assert.Equal(t, "high", tier)

	cost, tier, err = RunMMseqsExpr(MMseqsPerQueryPrefix+expression, batch, counts)
	require.NoError(t, err)
	assert.Equal(t, 1.5, cost)
	assert.Equal(t, "low, low", tier)

	_, _, err = RunMMseqsExpr(MMseqsPerQueryPrefix+`total_residue_count - 75`, batch, counts)
	require.Error(t, err)
}
