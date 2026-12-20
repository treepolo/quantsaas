package resonance

import "math"

// hasAnyExtendedFactor checks whether an EngineUnitSpec uses any extended oscillator/band/structure factor.
func hasAnyExtendedFactor(eng EngineUnitSpec) bool {
	return eng.RSIPeriod.IsActive() ||
		eng.MACDFast.IsActive() || eng.MACDSlow.IsActive() ||
		eng.KDJPeriod.IsActive() ||
		eng.BOLLPeriod.IsActive() ||
		eng.BiasThresholdPct.IsActive() ||
		eng.DivergenceLookback.IsActive() ||
		(eng.SlopeFilter != "" && eng.SlopeFilter != SlopeNone) || eng.SlopeLookback.IsActive()
}

// updateAndEvalExtendedFactors updates extended indicator states on es and returns
// (hasExt, extLongOK, extShortOK, coreShortOK).
func updateAndEvalExtendedFactors(
	i int,
	rawBar Bar,
	prevClose float64,
	slowVal float64,
	slowReady bool,
	eng EngineUnitSpec,
	es *EngineUnitSnapshot,
) (bool, bool, bool) {
	c := rawBar.Close
	hasExt := false
	extLongOK := true
	extShortOK := true

	// 1. RSI (Wilder)
	rsiPer := eng.RSIPeriod.IntVal(0)
	if rsiPer > 0 || eng.DivergenceLookback.IsActive() {
		per := rsiPer
		if per <= 0 {
			per = 14
		}
		if i == 1 {
			diff := c - prevClose
			if diff > 0 {
				es.RSIGain = diff / float64(per)
				es.RSILoss = 0
			} else {
				es.RSIGain = 0
				es.RSILoss = -diff / float64(per)
			}
			es.RSIVal = 50
		} else if i > 1 {
			diff := c - prevClose
			g, l := 0.0, 0.0
			if diff > 0 {
				g = diff
			} else {
				l = -diff
			}
			es.RSIGain = (es.RSIGain*float64(per-1) + g) / float64(per)
			es.RSILoss = (es.RSILoss*float64(per-1) + l) / float64(per)
			es.RSIVal = rsiFromAvg(es.RSIGain, es.RSILoss)
		}
		if rsiPer > 0 {
			hasExt = true
			os := eng.RSIOversold.FloatVal(30)
			ob := eng.RSIOverbought.FloatVal(70)
			if i == 0 {
				es.RSILong = false
				es.RSIShort = false
			} else {
				if es.RSIVal <= os {
					es.RSILong = true
				} else if es.RSIVal >= ob {
					es.RSILong = false
				}
				if es.RSIVal >= ob {
					es.RSIShort = true
				} else if es.RSIVal <= os {
					es.RSIShort = false
				}
			}
			if !es.RSILong {
				extLongOK = false
			}
			if !es.RSIShort {
				extShortOK = false
			}
		}
	}

	// 2. MACD
	if eng.MACDFast.IsActive() || eng.MACDSlow.IsActive() {
		hasExt = true
		f := eng.MACDFast.IntVal(12)
		s := eng.MACDSlow.IntVal(26)
		sig := eng.MACDSignal.IntVal(9)
		if s <= f {
			s = f + 6
		}
		if i == 0 {
			es.MACDFastEMA = c
			es.MACDSlowEMA = c
			es.MACDSigEMA = 0
		} else {
			af := 2.0 / float64(f+1)
			as := 2.0 / float64(s+1)
			asig := 2.0 / float64(sig+1)
			es.MACDFastEMA = af*c + (1-af)*es.MACDFastEMA
			es.MACDSlowEMA = as*c + (1-as)*es.MACDSlowEMA
			dif := es.MACDFastEMA - es.MACDSlowEMA
			es.MACDSigEMA = asig*dif + (1-asig)*es.MACDSigEMA
		}
		dif := es.MACDFastEMA - es.MACDSlowEMA
		if dif <= es.MACDSigEMA {
			extLongOK = false
		}
		if dif >= es.MACDSigEMA {
			extShortOK = false
		}
	}

	// 3. KDJ
	if eng.KDJPeriod.IsActive() {
		hasExt = true
		per := eng.KDJPeriod.IntVal(9)
		es.KDJHighBuf = append(es.KDJHighBuf, rawBar.High)
		es.KDJLowBuf = append(es.KDJLowBuf, rawBar.Low)
		if len(es.KDJHighBuf) > per {
			es.KDJHighBuf = es.KDJHighBuf[1:]
			es.KDJLowBuf = es.KDJLowBuf[1:]
		}
		hh, ll := rawBar.High, rawBar.Low
		for idx := range es.KDJHighBuf {
			if es.KDJHighBuf[idx] > hh {
				hh = es.KDJHighBuf[idx]
			}
			if es.KDJLowBuf[idx] < ll {
				ll = es.KDJLowBuf[idx]
			}
		}
		rsv := 50.0
		if hh > ll {
			rsv = (c - ll) / (hh - ll) * 100.0
		}
		if i == 0 {
			es.KDJK = 50
			es.KDJD = 50
		} else {
			es.KDJK = (2.0/3.0)*es.KDJK + (1.0/3.0)*rsv
			es.KDJD = (2.0/3.0)*es.KDJD + (1.0/3.0)*es.KDJK
		}
		lowThr := eng.KDJLow.FloatVal(20)
		highThr := eng.KDJHigh.FloatVal(80)
		if !(es.KDJK < lowThr || es.KDJK > es.KDJD) {
			extLongOK = false
		}
		if !(es.KDJK > highThr || es.KDJK < es.KDJD) {
			extShortOK = false
		}
	}

	// 4. BOLL
	if eng.BOLLPeriod.IsActive() {
		hasExt = true
		per := eng.BOLLPeriod.IntVal(20)
		sdMult := eng.BOLLStdDev.FloatVal(2.0)
		es.BollBuf = append(es.BollBuf, c)
		if len(es.BollBuf) > per {
			es.BollBuf = es.BollBuf[1:]
		}
		if len(es.BollBuf) >= per {
			sum := 0.0
			for _, v := range es.BollBuf {
				sum += v
			}
			mean := sum / float64(len(es.BollBuf))
			vsum := 0.0
			for _, v := range es.BollBuf {
				d := v - mean
				vsum += d * d
			}
			std := math.Sqrt(vsum / float64(len(es.BollBuf)))
			upper := mean + sdMult*std
			lower := mean - sdMult*std
			if c <= lower {
				es.BollLong = true
				es.BollShort = false
			} else if c >= upper {
				es.BollLong = false
				es.BollShort = true
			}
		}
		if !es.BollLong {
			extLongOK = false
		}
		if !es.BollShort {
			extShortOK = false
		}
	}

	// 5. BiasThresholdPct
	if eng.BiasThresholdPct.IsActive() {
		hasExt = true
		thr := eng.BiasThresholdPct.FloatVal(5.0)
		ref := es.MidEMA
		if slowReady && slowVal > 0 && !eng.MidMAPeriod.IsActive() {
			ref = slowVal
		}
		if ref > 0 {
			bias := (c - ref) / ref * 100.0
			if bias <= -thr {
				es.BiasLong = true
				es.BiasShort = false
			} else if bias >= thr {
				es.BiasLong = false
				es.BiasShort = true
			}
		}
		if !es.BiasLong {
			extLongOK = false
		}
		if !es.BiasShort {
			extShortOK = false
		}
	}

	// 6. DivergenceLookback
	if eng.DivergenceLookback.IsActive() {
		hasExt = true
		lb := eng.DivergenceLookback.IntVal(20)
		if len(es.DivCloseBuf) >= lb {
			minP, maxP := es.DivCloseBuf[0], es.DivCloseBuf[0]
			minR, maxR := es.DivRSIBuf[0], es.DivRSIBuf[0]
			for idx := range es.DivCloseBuf {
				if es.DivCloseBuf[idx] < minP {
					minP = es.DivCloseBuf[idx]
				}
				if es.DivCloseBuf[idx] > maxP {
					maxP = es.DivCloseBuf[idx]
				}
				if es.DivRSIBuf[idx] < minR {
					minR = es.DivRSIBuf[idx]
				}
				if es.DivRSIBuf[idx] > maxR {
					maxR = es.DivRSIBuf[idx]
				}
			}
			if c <= minP && es.RSIVal > minR+2.0 {
				es.DivLong = true
				es.DivShort = false
			} else if c >= maxP && es.RSIVal < maxR-2.0 {
				es.DivLong = false
				es.DivShort = true
			}
		}
		es.DivCloseBuf = append(es.DivCloseBuf, c)
		es.DivRSIBuf = append(es.DivRSIBuf, es.RSIVal)
		if len(es.DivCloseBuf) > lb {
			es.DivCloseBuf = es.DivCloseBuf[1:]
			es.DivRSIBuf = es.DivRSIBuf[1:]
		}
		if !es.DivLong {
			extLongOK = false
		}
		if !es.DivShort {
			extShortOK = false
		}
	}

	// 7. SlopeFilter / SlopeLookback
	if (eng.SlopeFilter != "" && eng.SlopeFilter != SlopeNone) || eng.SlopeLookback.IsActive() {
		hasExt = true
		lb := eng.SlopeLookback.IntVal(3)
		es.SlopeFastBuf = append(es.SlopeFastBuf, es.FastEMA)
		es.SlopeMidBuf = append(es.SlopeMidBuf, es.MidEMA)
		es.SlopeSlowBuf = append(es.SlopeSlowBuf, slowVal)
		if len(es.SlopeFastBuf) > lb+1 {
			es.SlopeFastBuf = es.SlopeFastBuf[1:]
			es.SlopeMidBuf = es.SlopeMidBuf[1:]
			es.SlopeSlowBuf = es.SlopeSlowBuf[1:]
		}
		if len(es.SlopeFastBuf) > lb {
			sf := eng.SlopeFilter
			if sf == "" || sf == SlopeNone {
				sf = SlopeSlow
			}
			upOK, dnOK := true, true
			check := func(cur, prev float64) {
				if cur <= prev {
					upOK = false
				}
				if cur >= prev {
					dnOK = false
				}
			}
			switch sf {
			case SlopeFast:
				check(es.FastEMA, es.SlopeFastBuf[0])
			case SlopeMid:
				check(es.MidEMA, es.SlopeMidBuf[0])
			case SlopeFastSlow:
				check(es.FastEMA, es.SlopeFastBuf[0])
				if slowReady {
					check(slowVal, es.SlopeSlowBuf[0])
				}
			default: // SlopeSlow
				if slowReady {
					check(slowVal, es.SlopeSlowBuf[0])
				}
			}
			if !upOK {
				extLongOK = false
			}
			if !dnOK {
				extShortOK = false
			}
		} else {
			extLongOK = false
			extShortOK = false
		}
	}

	return hasExt, extLongOK, extShortOK
}
