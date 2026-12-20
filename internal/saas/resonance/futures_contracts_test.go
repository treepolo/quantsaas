package resonance

import "testing"

func TestResolveFuturesContracts(t *testing.T) {
	cases := []struct {
		raw       string
		wantSym   string
		wantDB    string
		wantCurr  string
		wantMult  float64
		wantIsTX  bool
		wantGen   bool
	}{
		{"TMF", "TMF", "TX_DAY", "TWD", 10, true, false},
		{"MTX", "MTX", "TX_DAY", "TWD", 50, true, false},
		{"TX", "TX", "TX_DAY", "TWD", 200, true, false},
		{"NYF_0050", "NYF_0050", "0050.TW", "TWD", 10000, false, false},
		{"SRF_0050", "SRF_0050", "0050.TW", "TWD", 1000, false, false},
		{"1OZ_GOLD", "1OZ_GOLD", "GC=F", "USD", 1, false, false},
		{"MGC_GOLD", "MGC_GOLD", "GC=F", "USD", 10, false, false},
		{"GC_GOLD", "GC_GOLD", "GC=F", "USD", 100, false, false},
		{"SIL_SILVER", "SIL_SILVER", "SI=F", "USD", 1000, false, false},
		{"MNQ_NDX", "MNQ_NDX", "^NDX", "USD", 2, false, false},
		{"MES_SPX", "MES_SPX", "^GSPC", "USD", 5, false, false},
		{"sym:BTCUSDT", "BTCUSDT", "BTCUSDT", "USD", 1, false, true},
		{"SYM:00635U.TW", "00635U.TW", "00635U.TW", "USD", 1, false, true},
	}

	for _, tc := range cases {
		spec, dbSym, isTX, isGen, err := resolveFuturesContract(tc.raw, 0, "")
		if err != nil {
			t.Fatalf("%s unexpected err: %v", tc.raw, err)
		}
		if dbSym != tc.wantDB || isTX != tc.wantIsTX || isGen != tc.wantGen {
			t.Fatalf("%s mismatch: db=%s isTX=%v isGen=%v", tc.raw, dbSym, isTX, isGen)
		}
		if spec.Symbol != tc.wantSym || spec.Currency != tc.wantCurr || spec.Multiplier != tc.wantMult {
			t.Fatalf("%s spec mismatch: got %+v", tc.raw, spec)
		}
	}

	if _, _, _, _, err := resolveFuturesContract("INVALID_FOO", 0, ""); err == nil {
		t.Fatalf("expected error for unsupported contract")
	}
}
