package resonance

import (
	"math"
	"math/rand"

	"quantsaas/internal/parameterresearch"
)

// GenerateSobolCandidates uses the project's Joe-Kuo Sobol low-discrepancy sequence
// (internal/parameterresearch.SobolPoint) with a deterministic Cranley-Patterson shift
// to uniformly cover the high-dimensional resonance parameter space without random clumping.
func GenerateSobolCandidates(cfg SearchConfig, count int, seed int64, seen map[string]struct{}) []Params {
	if count <= 0 {
		return nil
	}
	cfg, err := NormalizeSearchConfig(cfg)
	if err != nil {
		return nil
	}
	b := cfg.BaseParams
	sp := cfg.Space
	r := sp.Ranges

	tradeModes := nonEmptyStrings(sp.TradeModes, b.TradeMode)
	allowShorts := nonEmptyBools(sp.AllowShorts, b.AllowShort)
	regimeFilters := nonEmptyBools(sp.RegimeFilters, b.RegimeFilter)
	slopeFilters := nonEmptyStrings(sp.SlopeFilters, b.SlopeFilter)
	longExitRules := nonEmptyStrings(sp.LongExitRules, b.LongExitRule)
	shortCoverRules := nonEmptyStrings(sp.ShortCoverRules, b.ShortCoverRule)
	leftMinScores := nonEmptyInts(sp.LeftMinScores, b.LeftMinScore)
	rightMinScores := nonEmptyInts(sp.RightMinScores, b.RightMinScore)
	leftCooldowns := nonEmptyInts(sp.LeftCooldownBars, b.LeftCooldownBars)
	fastMAs := nonEmptyInts(sp.FastMAs, b.FastMA)
	midMAs := nonEmptyInts(sp.MidMAs, b.MidMA)
	slowMAs := nonEmptyInts(sp.SlowMAs, b.SlowMA)
	rsiPeriods := nonEmptyInts(sp.RSIPeriods, b.RSIPeriod)
	rsiOversolds := nonEmptyFloats(sp.RSIOversolds, b.RSIOversold)
	rsiOverboughts := nonEmptyFloats(sp.RSIOverboughts, b.RSIOverbought)
	macdFasts := nonEmptyInts(sp.MACDFasts, b.MACDFast)
	macdSlows := nonEmptyInts(sp.MACDSlows, b.MACDSlow)
	macdSignals := nonEmptyInts(sp.MACDSignals, b.MACDSignal)
	kdjPeriods := nonEmptyInts(sp.KDJPeriods, b.KDJPeriod)
	kdjLows := nonEmptyFloats(sp.KDJLows, b.KDJLow)
	kdjHighs := nonEmptyFloats(sp.KDJHighs, b.KDJHigh)
	bollPeriods := nonEmptyInts(sp.BOLLPeriods, b.BOLLPeriod)
	bollStdDevs := nonEmptyFloats(sp.BOLLStdDevs, b.BOLLStdDev)
	biasPcts := nonEmptyFloats(sp.BiasThresholdPcts, b.BiasThresholdPct)
	weightMAs := nonEmptyInts(sp.WeightMAs, b.WeightMA)
	weightRSIs := nonEmptyInts(sp.WeightRSIs, b.WeightRSI)
	weightMACDs := nonEmptyInts(sp.WeightMACDs, b.WeightMACD)
	weightKDJs := nonEmptyInts(sp.WeightKDJs, b.WeightKDJ)
	weightBOLLs := nonEmptyInts(sp.WeightBOLLs, b.WeightBOLL)
	weightDivs := nonEmptyInts(sp.WeightDivergences, b.WeightDivergence)
	divLookbacks := nonEmptyInts(sp.DivergenceLookbacks, b.DivergenceLookback)
	stopLosses := nonEmptyFloats(sp.StopLossPcts, b.StopLossPct)
	trailingStops := nonEmptyFloats(sp.TrailingStopPcts, b.TrailingStopPct)
	atrPeriods := nonEmptyInts(sp.ATRPeriods, b.ATRPeriod)
	atrMults := nonEmptyFloats(sp.ATRStopMults, b.ATRStopMult)
	takeProfits := nonEmptyFloats(sp.TakeProfitPcts, b.TakeProfitPct)
	longLevs := nonEmptyFloats(sp.LongLeverages, b.LongLeverage)
	shortLevs := nonEmptyFloats(sp.ShortLeverages, b.ShortLeverage)

	const sobolDims = 20
	rng := rand.New(rand.NewSource(seed))
	shifts := make([]float64, sobolDims)
	for d := 0; d < sobolDims; d++ {
		shifts[d] = rng.Float64()
	}

	pickInt := func(u float64, ir *IntRange, fallback []int) int {
		if ir != nil {
			lo, hi := ir.Min, ir.Max
			if lo > hi {
				lo, hi = hi, lo
			}
			step := ir.Step
			if step <= 0 {
				step = 1
			}
			steps := (hi-lo)/step + 1
			if steps <= 1 {
				return lo
			}
			idx := int(math.Floor(u * float64(steps)))
			if idx >= steps {
				idx = steps - 1
			}
			return lo + idx*step
		}
		idx := int(math.Floor(u * float64(len(fallback))))
		if idx >= len(fallback) {
			idx = len(fallback) - 1
		}
		return fallback[idx]
	}

	pickFloat := func(u float64, fr *FloatRange, fallback []float64) float64 {
		if fr != nil {
			if fr.Min <= 0 && fr.Max <= 0 {
				return 0
			}
			if fr.AllowZero && u < 0.25 {
				return 0
			}
			uAdj := u
			if fr.AllowZero {
				uAdj = (u - 0.25) / 0.75
			}
			lo, hi := fr.Min, fr.Max
			if lo > hi {
				lo, hi = hi, lo
			}
			step := fr.Step
			if step <= 0 {
				step = 1
			}
			steps := int(math.Floor((hi-lo)/step+1e-9)) + 1
			if steps <= 1 {
				return math.Round(lo*100) / 100
			}
			idx := int(math.Floor(uAdj * float64(steps)))
			if idx >= steps {
				idx = steps - 1
			}
			return math.Round((lo+float64(idx)*step)*100) / 100
		}
		idx := int(math.Floor(u * float64(len(fallback))))
		if idx >= len(fallback) {
			idx = len(fallback) - 1
		}
		return fallback[idx]
	}

	pickStr := func(u float64, list []string) string {
		idx := int(math.Floor(u * float64(len(list))))
		if idx >= len(list) {
			idx = len(list) - 1
		}
		return list[idx]
	}

	if seen == nil {
		seen = make(map[string]struct{}, count)
	}
	out := make([]Params, 0, count)

	// Only include baseline #0 after enforcing the user's SearchSpace constraints (weights, modes, disabled stops)
	if normBase, err := NormalizeAndValidate(enforceSpaceConstraints(b, sp)); err == nil {
		if normBase.WeightMA+normBase.WeightRSI+normBase.WeightMACD+normBase.WeightKDJ+normBase.WeightBOLL+normBase.WeightDivergence > 0 {
			k := paramKey(normBase)
			if _, dup := seen[k]; !dup {
				seen[k] = struct{}{}
				out = append(out, normBase)
			}
		}
	}

	maxIter := uint64(count * 16)
	if maxIter < 2000 {
		maxIter = 2000
	}
	for sIdx := uint64(1); sIdx <= maxIter && len(out) < count; sIdx++ {
		rawPt, err := parameterresearch.SobolPoint(sIdx, sobolDims)
		if err != nil {
			break
		}
		u := make([]float64, sobolDims)
		for d := 0; d < sobolDims; d++ {
			v := rawPt[d] + shifts[d]
			if v >= 1.0 {
				v -= 1.0
			}
			u[d] = v
		}

		p := b
		p.FastMA = pickInt(u[0], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.FastMA }), fastMAs)
		p.MidMA = pickInt(u[1], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MidMA }), midMAs)
		p.SlowMA = pickInt(u[2], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.SlowMA }), slowMAs)
		if p.FastMA >= p.MidMA || p.MidMA >= p.SlowMA {
			continue
		}
		p.LeftMinScore = pickInt(u[3], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.LeftMinScore }), leftMinScores)
		p.RightMinScore = pickInt(u[4], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.RightMinScore }), rightMinScores)
		p.LeftCooldownBars = pickInt(u[5], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.LeftCooldownBars }), leftCooldowns)
		p.RSIPeriod = pickInt(u[6], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.RSIPeriod }), rsiPeriods)
		p.RSIOversold = pickFloat(u[7], getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.RSIOversold }), rsiOversolds)
		p.RSIOverbought = pickFloat(u[8], getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.RSIOverbought }), rsiOverboughts)
		if p.RSIOversold >= p.RSIOverbought {
			continue
		}
		p.MACDFast = pickInt(u[9], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDFast }), macdFasts)
		p.MACDSlow = pickInt(u[10], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDSlow }), macdSlows)
		if p.MACDFast >= p.MACDSlow {
			continue
		}
		p.MACDSignal = pickInt(u[11], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDSignal }), macdSignals)
		p.KDJPeriod = pickInt(u[12], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.KDJPeriod }), kdjPeriods)
		p.BOLLPeriod = pickInt(u[13], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.BOLLPeriod }), bollPeriods)
		p.BOLLStdDev = pickFloat(u[14], getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.BOLLStdDev }), bollStdDevs)
		p.BiasThresholdPct = pickFloat(u[15], getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.BiasThresholdPct }), biasPcts)
		p.DivergenceLookback = pickInt(u[16], getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.DivergenceLookback }), divLookbacks)
		p.SlopeFilter = pickStr(u[17], slopeFilters)
		p.LongExitRule = pickStr(u[18], longExitRules)
		p.ShortCoverRule = pickStr(u[19], shortCoverRules)

		// Remaining discrete / risk dimensions
		p.TradeMode = tradeModes[rng.Intn(len(tradeModes))]
		p.AllowShort = allowShorts[rng.Intn(len(allowShorts))]
		p.RegimeFilter = regimeFilters[rng.Intn(len(regimeFilters))]
		p.ExitConfirmBars = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.ExitConfirmBars }), []int{b.ExitConfirmBars})
		p.SlopeLookback = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.SlopeLookback }), []int{b.SlopeLookback})
		p.KDJLow = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.KDJLow }), kdjLows)
		p.KDJHigh = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.KDJHigh }), kdjHighs)
		if p.KDJLow >= p.KDJHigh {
			continue
		}
		p.WeightMA = weightMAs[rng.Intn(len(weightMAs))]
		p.WeightRSI = weightRSIs[rng.Intn(len(weightRSIs))]
		p.WeightMACD = weightMACDs[rng.Intn(len(weightMACDs))]
		p.WeightKDJ = weightKDJs[rng.Intn(len(weightKDJs))]
		p.WeightBOLL = weightBOLLs[rng.Intn(len(weightBOLLs))]
		p.WeightDivergence = weightDivs[rng.Intn(len(weightDivs))]
		if p.WeightMA+p.WeightRSI+p.WeightMACD+p.WeightKDJ+p.WeightBOLL+p.WeightDivergence == 0 {
			continue
		}
		p.StopLossPct = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.StopLossPct }), stopLosses)
		p.TrailingStopPct = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.TrailingStopPct }), trailingStops)
		p.ATRPeriod = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.ATRPeriod }), atrPeriods)
		p.ATRStopMult = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.ATRStopMult }), atrMults)
		p.TakeProfitPct = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.TakeProfitPct }), takeProfits)
		p.IBSThreshold = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.IBSThreshold }), []float64{b.IBSThreshold})
		p.VolPeriod = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.VolPeriod }), []int{b.VolPeriod})
		p.CalmVolCapPct = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.CalmVolCapPct }), []float64{b.CalmVolCapPct})
		p.BearReboundRSI2 = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.BearReboundRSI2 }), []float64{b.BearReboundRSI2})
		p.LongLeverage = longLevs[rng.Intn(len(longLevs))]
		p.ShortLeverage = shortLevs[rng.Intn(len(shortLevs))]
		p = enforceSpaceConstraints(p, sp)

		norm, err := NormalizeAndValidate(p)
		if err != nil {
			continue
		}
		k := paramKey(norm)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, norm)
	}
	return out
}

// GAPlan chooses balanced population size and generation count for a total evaluation budget.
func GAPlan(maxSamples int) (popSize int, generations int) {
	if maxSamples < 20 {
		return maxSamples, 1
	}
	if maxSamples <= 120 {
		popSize = 25
	} else if maxSamples <= 600 {
		popSize = 50
	} else if maxSamples <= 1600 {
		popSize = 100
	} else if maxSamples <= 5000 {
		popSize = 200
	} else {
		popSize = 250
	}
	generations = maxSamples / popSize
	if generations < 2 {
		generations = 2
		popSize = maxSamples / generations
	}
	return popSize, generations
}

// BreedNextGeneration produces the next GA generation from the evaluated pool using:
// - Tournament selection (k=3) biased toward qualified high-score individuals
// - Uniform crossover across all 24+ indicator, slope, exit-rule, and risk dimensions
// - Adaptive mutation rate decaying across generations, strictly respecting SearchRanges and disabled stops
// - 10% fresh random immigrants for population diversity
func BreedNextGeneration(
	pool []CandidateResult,
	cfg SearchConfig,
	count int,
	genIdx int,
	totalGens int,
	seed int64,
	seen map[string]struct{},
) []Params {
	if count <= 0 {
		return nil
	}
	cfg, err := NormalizeSearchConfig(cfg)
	if err != nil {
		return nil
	}
	rng := rand.New(rand.NewSource(seed))
	if seen == nil {
		seen = make(map[string]struct{}, count)
	}

	ranked := RankCandidates(pool, len(pool))
	if len(ranked) < 2 {
		// Not enough parents yet; fall back to fresh random sampling
		randCfg := cfg
		randCfg.Method = SearchMethodRandom
		randCfg.MaxSamples = count
		randCfg.Seed = seed
		cands, _ := GenerateCandidates(randCfg)
		out := make([]Params, 0, len(cands))
		for _, p := range cands {
			k := paramKey(p)
			if _, dup := seen[k]; dup {
				continue
			}
			seen[k] = struct{}{}
			out = append(out, p)
		}
		return out
	}

	// Prefer feasible (Qualified) parents strictly once enough exist, so GA never gets pulled
	// back into high-drawdown infeasible regions. Otherwise breed from lowest-violation models.
	qualifiedCount := 0
	for _, c := range ranked {
		if c.Qualified {
			qualifiedCount++
		} else {
			break // ranked is sorted Qualified-first
		}
	}
	var breedPool []CandidateResult
	if qualifiedCount >= 4 {
		limit := qualifiedCount
		if limit > 120 {
			limit = 120
		}
		breedPool = ranked[:limit]
	} else {
		breedLimit := len(ranked) / 2
		if breedLimit < 10 {
			breedLimit = len(ranked)
		}
		if breedLimit > 120 {
			breedLimit = 120
		}
		breedPool = ranked[:breedLimit]
	}

	// Adaptive mutation rate: 0.35 early -> 0.14 late
	progress := 0.0
	if totalGens > 1 {
		progress = float64(genIdx) / float64(totalGens-1)
		if progress > 1 {
			progress = 1
		}
	}
	mutRate := 0.35 - 0.21*progress

	out := make([]Params, 0, count)
	immigrantTarget := count / 10
	if immigrantTarget < 2 && count >= 10 {
		immigrantTarget = 2
	}

	// 1) Breed (count - immigrantTarget) offspring via tournament selection + crossover + adaptive mutation
	breedTarget := count - immigrantTarget
	maxAttempts := breedTarget * 16
	if maxAttempts < 1000 {
		maxAttempts = 1000
	}

	tournamentPick := func() Params {
		bestIdx := rng.Intn(len(breedPool))
		for k := 0; k < 2; k++ {
			candIdx := rng.Intn(len(breedPool))
			if candIdx < bestIdx { // breedPool is already sorted best-first
				bestIdx = candIdx
			}
		}
		return breedPool[bestIdx].Params
	}

	for attempt := 0; attempt < maxAttempts && len(out) < breedTarget; attempt++ {
		pa := tournamentPick()
		pb := tournamentPick()
		child := crossoverParams(rng, pa, pb)
		child = mutateParams(rng, child, cfg, mutRate)
		child = enforceSpaceConstraints(child, cfg.Space)
		if child.FastMA >= child.MidMA || child.MidMA >= child.SlowMA || child.MACDFast >= child.MACDSlow {
			continue
		}
		if child.WeightMA+child.WeightRSI+child.WeightMACD+child.WeightKDJ+child.WeightBOLL+child.WeightDivergence == 0 {
			continue
		}
		norm, err := NormalizeAndValidate(child)
		if err != nil {
			continue
		}
		k := paramKey(norm)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, norm)
	}

	// 2) Inject fresh Sobol quasi-random immigrants (and top-up if crossover hit duplicates)
	remaining := count - len(out)
	if remaining > 0 {
		fresh := GenerateSobolCandidates(cfg, remaining, seed+7919, seen)
		out = append(out, fresh...)
	}

	return out
}

func crossoverParams(rng *rand.Rand, a, b Params) Params {
	c := a
	if rng.Intn(2) == 1 {
		c.TradeMode = b.TradeMode
	}
	if rng.Intn(2) == 1 {
		c.AllowShort = b.AllowShort
	}
	if rng.Intn(2) == 1 {
		c.RegimeFilter = b.RegimeFilter
	}
	if rng.Intn(2) == 1 {
		c.ExitConfirmBars = b.ExitConfirmBars
	}
	if rng.Intn(2) == 1 {
		c.SlopeFilter = b.SlopeFilter
		c.SlopeLookback = b.SlopeLookback
	}
	if rng.Intn(2) == 1 {
		c.LongExitRule = b.LongExitRule
	}
	if rng.Intn(2) == 1 {
		c.ShortCoverRule = b.ShortCoverRule
	}
	if rng.Intn(2) == 1 {
		c.FastMA = b.FastMA
	}
	if rng.Intn(2) == 1 {
		c.MidMA = b.MidMA
	}
	if rng.Intn(2) == 1 {
		c.SlowMA = b.SlowMA
	}
	if rng.Intn(2) == 1 {
		c.RSIPeriod = b.RSIPeriod
		c.RSIOversold = b.RSIOversold
		c.RSIOverbought = b.RSIOverbought
	}
	if rng.Intn(2) == 1 {
		c.MACDFast = b.MACDFast
		c.MACDSlow = b.MACDSlow
		c.MACDSignal = b.MACDSignal
	}
	if rng.Intn(2) == 1 {
		c.KDJPeriod = b.KDJPeriod
		c.KDJLow = b.KDJLow
		c.KDJHigh = b.KDJHigh
	}
	if rng.Intn(2) == 1 {
		c.BOLLPeriod = b.BOLLPeriod
		c.BOLLStdDev = b.BOLLStdDev
	}
	if rng.Intn(2) == 1 {
		c.BiasThresholdPct = b.BiasThresholdPct
	}
	if rng.Intn(2) == 1 {
		c.LeftMinScore = b.LeftMinScore
	}
	if rng.Intn(2) == 1 {
		c.RightMinScore = b.RightMinScore
	}
	if rng.Intn(2) == 1 {
		c.LeftCooldownBars = b.LeftCooldownBars
	}
	if rng.Intn(2) == 1 {
		c.WeightMA = b.WeightMA
	}
	if rng.Intn(2) == 1 {
		c.WeightRSI = b.WeightRSI
	}
	if rng.Intn(2) == 1 {
		c.WeightMACD = b.WeightMACD
	}
	if rng.Intn(2) == 1 {
		c.WeightKDJ = b.WeightKDJ
	}
	if rng.Intn(2) == 1 {
		c.WeightBOLL = b.WeightBOLL
	}
	if rng.Intn(2) == 1 {
		c.WeightDivergence = b.WeightDivergence
	}
	if rng.Intn(2) == 1 {
		c.DivergenceLookback = b.DivergenceLookback
	}
	if rng.Intn(2) == 1 {
		c.StopLossPct = b.StopLossPct
	}
	if rng.Intn(2) == 1 {
		c.TrailingStopPct = b.TrailingStopPct
	}
	if rng.Intn(2) == 1 {
		c.ATRPeriod = b.ATRPeriod
		c.ATRStopMult = b.ATRStopMult
	}
	if rng.Intn(2) == 1 {
		c.TakeProfitPct = b.TakeProfitPct
	}
	if rng.Intn(2) == 1 {
		c.IBSThreshold = b.IBSThreshold
	}
	if rng.Intn(2) == 1 {
		c.VolPeriod = b.VolPeriod
	}
	if rng.Intn(2) == 1 {
		c.CalmVolCapPct = b.CalmVolCapPct
	}
	if rng.Intn(2) == 1 {
		c.BearReboundRSI2 = b.BearReboundRSI2
	}
	return c
}

func mutateParams(rng *rand.Rand, p Params, cfg SearchConfig, mutRate float64) Params {
	sp := cfg.Space
	r := sp.Ranges

	mutInt := func(cur int, ir *IntRange, fallback []int, defMin, defMax int) int {
		if rng.Float64() >= mutRate {
			return cur
		}
		if ir != nil {
			lo, hi := ir.Min, ir.Max
			if lo > hi {
				lo, hi = hi, lo
			}
			if lo == hi {
				return lo
			}
			span := hi - lo
			deltaMax := span / 4
			if deltaMax < 1 {
				deltaMax = 1
			}
			nv := cur + rng.Intn(deltaMax*2+1) - deltaMax
			if nv < lo {
				nv = lo
			}
			if nv > hi {
				nv = hi
			}
			return nv
		}
		if len(fallback) > 1 {
			return fallback[rng.Intn(len(fallback))]
		}
		nv := cur + rng.Intn(5) - 2
		if nv < defMin {
			nv = defMin
		}
		if nv > defMax {
			nv = defMax
		}
		return nv
	}

	mutFloat := func(cur float64, fr *FloatRange, fallback []float64, step float64) float64 {
		if fr != nil && fr.Max <= 0 && fr.Min <= 0 {
			return 0 // strictly disabled by user
		}
		if rng.Float64() >= mutRate {
			return cur
		}
		if fr != nil {
			if fr.AllowZero && rng.Float64() < 0.20 {
				return 0
			}
			lo, hi := fr.Min, fr.Max
			if lo > hi {
				lo, hi = hi, lo
			}
			if lo == hi {
				return math.Round(lo*100) / 100
			}
			st := fr.Step
			if st <= 0 {
				st = step
			}
			spanSteps := int(math.Floor((hi-lo)/st)) / 4
			if spanSteps < 1 {
				spanSteps = 1
			}
			nv := cur + float64(rng.Intn(spanSteps*2+1)-spanSteps)*st
			if nv < lo {
				nv = lo
			}
			if nv > hi {
				nv = hi
			}
			return math.Round(nv*100) / 100
		}
		if len(fallback) > 1 {
			return fallback[rng.Intn(len(fallback))]
		}
		return cur
	}

	if len(sp.TradeModes) > 1 && rng.Float64() < mutRate*0.5 {
		p.TradeMode = sp.TradeModes[rng.Intn(len(sp.TradeModes))]
	}
	if len(sp.AllowShorts) > 1 && rng.Float64() < mutRate*0.5 {
		p.AllowShort = sp.AllowShorts[rng.Intn(len(sp.AllowShorts))]
	}
	if len(sp.RegimeFilters) > 1 && rng.Float64() < mutRate*0.5 {
		p.RegimeFilter = sp.RegimeFilters[rng.Intn(len(sp.RegimeFilters))]
	}
	p.ExitConfirmBars = mutInt(p.ExitConfirmBars, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.ExitConfirmBars }), nil, 1, 4)
	if len(sp.SlopeFilters) > 1 && rng.Float64() < mutRate {
		p.SlopeFilter = sp.SlopeFilters[rng.Intn(len(sp.SlopeFilters))]
	}
	if len(sp.LongExitRules) > 1 && rng.Float64() < mutRate {
		p.LongExitRule = sp.LongExitRules[rng.Intn(len(sp.LongExitRules))]
	}
	if len(sp.ShortCoverRules) > 1 && rng.Float64() < mutRate {
		p.ShortCoverRule = sp.ShortCoverRules[rng.Intn(len(sp.ShortCoverRules))]
	}

	p.SlopeLookback = mutInt(p.SlopeLookback, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.SlopeLookback }), nil, 1, 15)
	p.FastMA = mutInt(p.FastMA, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.FastMA }), sp.FastMAs, 2, 30)
	p.MidMA = mutInt(p.MidMA, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MidMA }), sp.MidMAs, p.FastMA+1, 80)
	p.SlowMA = mutInt(p.SlowMA, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.SlowMA }), sp.SlowMAs, p.MidMA+1, 250)
	p.LeftMinScore = mutInt(p.LeftMinScore, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.LeftMinScore }), sp.LeftMinScores, 1, 8)
	p.RightMinScore = mutInt(p.RightMinScore, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.RightMinScore }), sp.RightMinScores, 1, 8)
	p.LeftCooldownBars = mutInt(p.LeftCooldownBars, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.LeftCooldownBars }), sp.LeftCooldownBars, 1, 20)
	p.RSIPeriod = mutInt(p.RSIPeriod, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.RSIPeriod }), sp.RSIPeriods, 4, 30)
	p.RSIOversold = mutFloat(p.RSIOversold, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.RSIOversold }), sp.RSIOversolds, 1)
	p.RSIOverbought = mutFloat(p.RSIOverbought, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.RSIOverbought }), sp.RSIOverboughts, 1)
	p.MACDFast = mutInt(p.MACDFast, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDFast }), sp.MACDFasts, 4, 24)
	p.MACDSlow = mutInt(p.MACDSlow, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDSlow }), sp.MACDSlows, p.MACDFast+2, 50)
	p.MACDSignal = mutInt(p.MACDSignal, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDSignal }), sp.MACDSignals, 3, 18)
	p.KDJPeriod = mutInt(p.KDJPeriod, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.KDJPeriod }), sp.KDJPeriods, 4, 24)
	p.KDJLow = mutFloat(p.KDJLow, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.KDJLow }), sp.KDJLows, 1)
	p.KDJHigh = mutFloat(p.KDJHigh, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.KDJHigh }), sp.KDJHighs, 1)
	p.BOLLPeriod = mutInt(p.BOLLPeriod, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.BOLLPeriod }), sp.BOLLPeriods, 8, 45)
	p.BOLLStdDev = mutFloat(p.BOLLStdDev, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.BOLLStdDev }), sp.BOLLStdDevs, 0.1)
	p.BiasThresholdPct = mutFloat(p.BiasThresholdPct, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.BiasThresholdPct }), sp.BiasThresholdPcts, 0.5)
	p.DivergenceLookback = mutInt(p.DivergenceLookback, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.DivergenceLookback }), sp.DivergenceLookbacks, 6, 60)

	if len(sp.WeightMAs) > 1 && rng.Float64() < mutRate {
		p.WeightMA = sp.WeightMAs[rng.Intn(len(sp.WeightMAs))]
	}
	if len(sp.WeightRSIs) > 1 && rng.Float64() < mutRate {
		p.WeightRSI = sp.WeightRSIs[rng.Intn(len(sp.WeightRSIs))]
	}
	if len(sp.WeightMACDs) > 1 && rng.Float64() < mutRate {
		p.WeightMACD = sp.WeightMACDs[rng.Intn(len(sp.WeightMACDs))]
	}
	if len(sp.WeightKDJs) > 1 && rng.Float64() < mutRate {
		p.WeightKDJ = sp.WeightKDJs[rng.Intn(len(sp.WeightKDJs))]
	}
	if len(sp.WeightBOLLs) > 1 && rng.Float64() < mutRate {
		p.WeightBOLL = sp.WeightBOLLs[rng.Intn(len(sp.WeightBOLLs))]
	}
	if len(sp.WeightDivergences) > 1 && rng.Float64() < mutRate {
		p.WeightDivergence = sp.WeightDivergences[rng.Intn(len(sp.WeightDivergences))]
	}

	p.StopLossPct = mutFloat(p.StopLossPct, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.StopLossPct }), sp.StopLossPcts, 1)
	p.TrailingStopPct = mutFloat(p.TrailingStopPct, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.TrailingStopPct }), sp.TrailingStopPcts, 1)
	p.ATRPeriod = mutInt(p.ATRPeriod, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.ATRPeriod }), sp.ATRPeriods, 5, 35)
	p.ATRStopMult = mutFloat(p.ATRStopMult, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.ATRStopMult }), sp.ATRStopMults, 0.5)
	p.TakeProfitPct = mutFloat(p.TakeProfitPct, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.TakeProfitPct }), sp.TakeProfitPcts, 5)
	p.IBSThreshold = mutFloat(p.IBSThreshold, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.IBSThreshold }), nil, 0.05)
	p.VolPeriod = mutInt(p.VolPeriod, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.VolPeriod }), nil, 5, 30)
	p.CalmVolCapPct = mutFloat(p.CalmVolCapPct, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.CalmVolCapPct }), nil, 1.0)
	p.BearReboundRSI2 = mutFloat(p.BearReboundRSI2, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.BearReboundRSI2 }), nil, 1.0)
	return p
}
