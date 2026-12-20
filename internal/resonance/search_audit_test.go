package resonance

import (
	"context"
	"math"
	"testing"
)

func TestTrainOnlyEvaluationZeroLookaheadAndReveal(t *testing.T) {
	barsA := makeSyntheticBars(600)
	barsB := make([]Bar, len(barsA))
	copy(barsB, barsA)

	cutoffIdx := 360
	cutoffMs := barsA[cutoffIdx-1].TimeMs

	// Corrupt all future blind-test bars (> cutoffMs) in barsB with an extreme -60% crash
	for i := cutoffIdx; i < len(barsB); i++ {
		barsB[i].Open *= 0.4
		barsB[i].High *= 0.4
		barsB[i].Low *= 0.4
		barsB[i].Close *= 0.4
	}

	splitA := SplitBarIndexByCutoff(barsA, cutoffMs, 0.7)
	splitB := SplitBarIndexByCutoff(barsB, cutoffMs, 0.7)
	if splitA != cutoffIdx || splitB != cutoffIdx {
		t.Fatalf("expected splitIdx=%d, got A=%d B=%d", cutoffIdx, splitA, splitB)
	}

	p := DefaultParams()
	resA, err := EvaluateCandidateMultiMarketTrainOnly([]MarketDataset{{Label: "M1", Bars: barsA, SplitIndex: splitA}}, p, ObjectiveCalmar, 1, 0)
	if err != nil {
		t.Fatalf("EvaluateCandidateMultiMarketTrainOnly A failed: %v", err)
	}
	resB, err := EvaluateCandidateMultiMarketTrainOnly([]MarketDataset{{Label: "M1", Bars: barsB, SplitIndex: splitB}}, p, ObjectiveCalmar, 1, 0)
	if err != nil {
		t.Fatalf("EvaluateCandidateMultiMarketTrainOnly B failed: %v", err)
	}

	if resA.Score != resB.Score || resA.Train.TotalReturnPct != resB.Train.TotalReturnPct || resA.Train.MaxDrawdownPct != resB.Train.MaxDrawdownPct {
		t.Fatalf("future bars leaked into TrainOnly evaluation: A=%+v B=%+v", resA, resB)
	}

	// RevealCandidateBlindTest preserves Rank & Score while computing Test metrics
	resA.Rank = 3
	revealed := RevealCandidateBlindTest([]MarketDataset{{Label: "M1", Bars: barsA, SplitIndex: splitA}}, resA, ObjectiveCalmar, 1, 0)
	if revealed.Rank != 3 || revealed.Score != resA.Score || revealed.Test == nil {
		t.Fatalf("RevealCandidateBlindTest failed to preserve rank/score or populate test: %+v", revealed)
	}
}

func TestRunStrategySearchWithAuditCustomBounds(t *testing.T) {
	bars := makeSyntheticBars(700)
	// Ensure StrategyTrainEndMs split falls cleanly or uses midpoint
	upside := DefaultParams()
	bear := DefaultParams()
	bear.AllowShort = true

	spec := StrategySearchSpec{
		Legs: []PortfolioLegSpec{
			{InstrumentID: "SYNTH", SymbolLabel: "SYNTH", Interval: "1d", WeightPct: 100, Params: upside},
		},
		Upside:        []PortfolioModelPoolItem{{Label: "Up", PriorWeight: 1, Params: upside}},
		Bear:          []PortfolioModelPoolItem{{Label: "Bear", PriorWeight: 1, Params: bear}},
		HavenSymbols:  []string{"HAVEN1"},
		RebalFeeRate:  0.0007,
		Trials:        36,
		Seed:          123456,
		TopN:          5,
		TrainCutoffMs: bars[len(bars)-1].TimeMs,
		FixedAxes:     map[string]float64{"lookback": 42},
		TraceMode:     "detailed",
	}
	haven := map[string][]Bar{"HAVEN1": makeSyntheticBars(700)}
	out, err := RunStrategySearchWithAudit(context.Background(), [][]Bar{bars}, haven, spec, nil)
	if err != nil {
		t.Fatalf("RunStrategySearchWithAudit failed: %v", err)
	}
	if len(out.Results) == 0 {
		t.Fatalf("expected non-empty strategy results")
	}
	if out.Results[0].Config.ModelAllocLookback != 42 {
		t.Fatalf("expected fixed lookback=42, got %d", out.Results[0].Config.ModelAllocLookback)
	}
	if len(out.Audit.RejectBreakdown) == 0 || len(out.GridCoverage) == 0 || len(out.Observations) == 0 || len(out.Trace) == 0 {
		t.Fatalf("expected complete audit/grid/observations/trace outputs, got audit=%d grid=%d obs=%d trace=%d",
			len(out.Audit.RejectBreakdown), len(out.GridCoverage), len(out.Observations), len(out.Trace))
	}
	if out.Audit.Seed != 123456 || out.Audit.AuditHash == "" {
		t.Fatalf("expected seed=123456 and non-empty AuditHash")
	}
}

func TestRunFuturesSearchReproducibleAndOptionBReject(t *testing.T) {
	stdBars := makeSyntheticBars(600)
	fBars := make([]FuturesBar, len(stdBars))
	for i, b := range stdBars {
		fBars[i] = FuturesBar{
			TimeMs: b.TimeMs,
			Open:   b.Open * 100,
			High:   b.High * 100,
			Low:    b.Low * 100,
			Close:  b.Close * 100,
		}
	}
	p := DefaultParams()
	conv, _, warmup := ExtractFuturesConviction(fBars, p)
	ds := FuturesTrainDataset{
		InstrumentID: "TX_DAY",
		Label:        "TMF (TX_DAY)",
		Spec:         SpecMicroTX(1_000_000, FuturesExecNextDayOpen),
		Bars:         fBars,
		Warmup:       warmup,
		BaseConv:     conv,
	}

	spec := FuturesSearchSpec{
		ContractType:   "TMF",
		ExecMode:       FuturesExecNextDayOpen,
		InitialCapital: 1_000_000,
		ModelMode:      "single",
		TrainCutoffMs:  fBars[len(fBars)-1].TimeMs,
		Trials:         40,
		Seed:           20260401,
		TopN:           5,
		TraceMode:      "detailed",
		Objective:      ObjectiveCalmar,
		MaxDDLimitPct:  45,
		RequireOptionB: true,
		MinTrades:      3,
		TargetVolRange: &FloatRange{Min: 20, Max: 40, Step: 5},
		MaxLongLevRange: &FloatRange{Min: 2.0, Max: 4.0, Step: 0.5},
	}

	out1, err := RunFuturesSearch(context.Background(), []FuturesTrainDataset{ds}, spec, nil)
	if err != nil {
		t.Fatalf("RunFuturesSearch run 1 failed: %v", err)
	}
	out2, err := RunFuturesSearch(context.Background(), []FuturesTrainDataset{ds}, spec, nil)
	if err != nil {
		t.Fatalf("RunFuturesSearch run 2 failed: %v", err)
	}
	if len(out1.Results) == 0 || math.Abs(out1.Results[0].Score-out2.Results[0].Score) > 1e-9 {
		t.Fatalf("expected deterministic identical top score with same seed, got %.4f vs %.4f", out1.Results[0].Score, out2.Results[0].Score)
	}
	if len(out1.GridCoverage) == 0 || len(out1.Observations) == 0 || len(out1.Trace) == 0 {
		t.Fatalf("expected non-empty futures audit/grid/obs/trace")
	}
}
