package legacy

import (
	c "quantsaas/internal/researchcore"
	old "quantsaas/internal/resonance"
)

// ImportFutures normalizes the signal source only, mirroring ExtractFuturesConviction.
// The contract engine owns margin, sizing and its separate execution warm-up.
func ImportFutures(raw old.Params) (c.Plan, error) {
	raw.LongLeverage = 1
	raw.ShortLeverage = 1
	raw.AnnualDragPct = 0
	raw.DividendYieldPct = 0
	return Import(raw)
}
