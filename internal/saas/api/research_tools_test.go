package api

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"quantsaas/internal/eventstudy"
	"quantsaas/internal/resonance"
	"quantsaas/internal/saas/auth"
	"quantsaas/internal/saas/config"
	"quantsaas/internal/saas/marketdata"
	saasstore "quantsaas/internal/saas/store"
	twdispsvc "quantsaas/internal/saas/twdisposition"
	twdisp "quantsaas/internal/twdisposition"
)

func TestNativeSQLiteResearchToolsEndToEnd(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "e2e.db")
	cfg := config.Default()
	cfg.AppRole = config.AppRoleDev
	cfg.Database.Driver = "sqlite"
	cfg.Database.DSN = dbPath
	cfg.JWT.Secret = "e2e-test-secret"

	db, err := saasstore.NewDB(cfg.Database)
	if err != nil {
		t.Fatalf("NewDB failed: %v", err)
	}
	sqlDB, _ := db.DB.DB()
	defer sqlDB.Close()

	if err := marketdata.SeedResearchInstruments(context.Background(), db.DB); err != nil {
		t.Fatalf("seed instruments failed: %v", err)
	}

	authSvc, err := auth.NewService(cfg.JWT)
	if err != nil {
		t.Fatalf("auth init failed: %v", err)
	}
	mdSvc := marketdata.NewService(db.DB, nil)
	twSvc := twdispsvc.NewService(db.DB, mdSvc)
	router := NewRouter(RouterDeps{
		Config:        cfg,
		DB:            db.DB,
		Redis:         nil,
		Auth:          authSvc,
		MarketData:    mdSvc,
		TWDisposition: twSvc,
	})

	// Seed 200 synthetic daily bars for BTCUSDT
	baseDay := time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC)
	klines := make([]saasstore.KLine, 200)
	price := 100.0
	for i := 0; i < 200; i++ {
		wave := 22*math.Sin(float64(i)/9.0) + 12*math.Cos(float64(i)/18.0)
		closeP := math.Max(25, 100+wave)
		openP := price
		if i == 0 {
			openP = closeP
		}
		hi := math.Max(openP, closeP) * 1.02
		lo := math.Min(openP, closeP) * 0.98
		klines[i] = saasstore.KLine{
			InstrumentID: "BTCUSDT",
			Source:       marketdata.DataSourceBinance,
			Symbol:       "BTCUSDT",
			Interval:     "1d",
			OpenTime:     baseDay.AddDate(0, 0, i).UnixMilli(),
			Open:         openP,
			High:         hi,
			Low:          lo,
			Close:        closeP,
			Volume:       1000,
		}
		price = closeP
	}
	if err := db.CreateInBatches(klines, 100).Error; err != nil {
		t.Fatalf("seed klines failed: %v", err)
	}

	// Register & get token
	regBody, _ := json.Marshal(map[string]string{
		"email":    "research@example.com",
		"password": "password1234",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regBody))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("register status=%d body=%s", rec.Code, rec.Body.String())
	}
	loginRec := httptest.NewRecorder()
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(regBody))
	loginReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status=%d body=%s", loginRec.Code, loginRec.Body.String())
	}
	var authResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &authResp); err != nil || authResp.Token == "" {
		t.Fatalf("failed to parse login token: %s", loginRec.Body.String())
	}

	doAuthJSON := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		r := httptest.NewRequest(method, path, &buf)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+authResp.Token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}

	// Unbounded legacy routes stay closed even for authenticated callers.
	// Exercise their original calculations only on this isolated SQLite fixture.
	for _, path := range []string{"/lab/event-study/analyze", "/lab/resonance/backtest", "/lab/tw-disposition/import-csv", "/lab/tw-disposition/backtest"} {
		if w := doAuthJSON(http.MethodPost, "/api/v1"+path, nil); w.Code != 403 {
			t.Fatal(path, w.Code)
		}
	}
	fixture := router.Group("/fixture", jwtMiddleware(authSvc))
	fixture.POST("/lab/event-study/analyze", NewEventStudyHandler(db.DB, mdSvc).Analyze)
	fixture.POST("/lab/resonance/backtest", NewResonanceHandler(mdSvc, nil).Backtest)
	disp := NewTWDispositionHandler(twSvc)
	fixture.POST("/lab/tw-disposition/import-csv", disp.ImportCSV)
	fixture.POST("/lab/tw-disposition/backtest", disp.Backtest)
	// 1) Event study API
	esW := doAuthJSON(http.MethodPost, "/fixture/lab/event-study/analyze", map[string]any{
		"instrument_id": "BTCUSDT", "start_time_ms": 1, "end_time_ms": 1577836799999,
		"interval": "1d",
		"trigger": eventstudy.TriggerCondition{
			Kind:         eventstudy.TriggerDrawdownFromHigh,
			WindowBars:   15,
			Direction:    eventstudy.DirectionDown,
			ThresholdPct: 15,
		},
		"outcome": eventstudy.OutcomeConfig{
			UpThresholdPct:   10,
			DownThresholdPct: 10,
			ReversalPct:      8,
		},
		"branches": []eventstudy.BranchRule{
			{WindowBars: 10, Direction: eventstudy.DirectionDown, ThresholdPct: 5},
			{WindowBars: 10, Direction: eventstudy.DirectionUp, ThresholdPct: 5},
		},
	})
	if esW.Code != http.StatusOK {
		t.Fatalf("event-study status=%d body=%s", esW.Code, esW.Body.String())
	}
	var esResp eventstudy.Response
	if err := json.Unmarshal(esW.Body.Bytes(), &esResp); err != nil || esResp.Current.SampleCount == 0 {
		t.Fatalf("unexpected event-study response: %s", esW.Body.String())
	}

	// 2) Resonance backtest API
	resParams := resonance.DefaultParams()
	resParams.StopLossPct = 8
	rsW := doAuthJSON(http.MethodPost, "/fixture/lab/resonance/backtest", map[string]any{
		"instrument_id": "BTCUSDT", "start_time_ms": 1, "end_time_ms": 1577836799999,
		"interval": "1d",
		"params":   resParams,
	})
	if rsW.Code != http.StatusOK {
		t.Fatalf("resonance status=%d body=%s", rsW.Code, rsW.Body.String())
	}
	var rsResp struct {
		resonance.BacktestResult
		Prefix []resonance.ChartBar `json:"warmup_bars"`
	}
	if err := json.Unmarshal(rsW.Body.Bytes(), &rsResp); err != nil {
		t.Fatal(err)
	}
	// The chart keeps all 200 input days. Only the post-warmup suffix owns
	// performance points, signal offsets and rebased equity.
	if len(rsResp.Prefix) != resParams.SlowMA+5 || len(rsResp.Prefix)+len(rsResp.Bars) != len(klines) || len(rsResp.Bars) != len(rsResp.Equity) {
		t.Fatalf("input=%d warmup=%d scored=%d equity=%d", len(klines), len(rsResp.Prefix), len(rsResp.Bars), len(rsResp.Equity))
	}
	for i, bar := range append(rsResp.Prefix, rsResp.Bars...) {
		if bar.TimeMs != klines[i].OpenTime {
			t.Fatalf("chart discontinuity at %d", i)
		}
	}
	for i, pt := range rsResp.Equity {
		if pt.TimeMs != rsResp.Bars[i].TimeMs {
			t.Fatalf("scored time mismatch at %d", i)
		}
	}
	if rsResp.Equity[0].Equity != 1 || rsResp.Equity[0].BuyHoldEquity != 1 {
		t.Fatal("not rebased at first scored close")
	}
	for _, signal := range rsResp.Signals {
		if signal.Index < 0 || signal.Index >= len(rsResp.Bars) || signal.TimeMs != rsResp.Bars[signal.Index].TimeMs {
			t.Fatal("signal no longer matches chart")
		}
	}

	// 3) Taiwan disposition CSV import + seed stock klines + backtest
	csvData := "編號,公布日期,證券代號,證券名稱,累計,處置條件,處置起迄時間,處置措施,處置內容\n" +
		"1,104/11/23,2330,台積電,1,連續三次達注意標準,104/11/24～104/11/30,每2分鐘撮合一次,預收款券\n"
	impW := doAuthJSON(http.MethodPost, "/fixture/lab/tw-disposition/import-csv", map[string]any{
		"market":             "TWSE",
		"csv_content":        csvData,
		"common_stocks_only": true,
	})
	if impW.Code != http.StatusOK {
		t.Fatalf("tw-disposition import status=%d body=%s", impW.Code, impW.Body.String())
	}

	// Seed 2330.TW daily bars covering 2015-11-23..2015-12-03
	twDays := []struct {
		d    string
		o, c float64
	}{
		{"2015-11-23", 100, 102},
		{"2015-11-24", 100, 103},
		{"2015-11-25", 103, 105},
		{"2015-11-26", 105, 108},
		{"2015-11-27", 108, 110},
		{"2015-11-30", 110, 112},
		{"2015-12-01", 114, 118},
	}
	twLoc := time.FixedZone("Asia/Taipei", 8*3600)
	twBars := make([]saasstore.KLine, len(twDays))
	for i, d := range twDays {
		tm, _ := time.ParseInLocation("2006-01-02", d.d, twLoc)
		twBars[i] = saasstore.KLine{
			InstrumentID: "2330.TW",
			Source:       marketdata.DataSourceYahoo,
			Symbol:       "2330.TW",
			Interval:     "1d",
			OpenTime:     tm.UnixMilli(),
			Open:         d.o,
			High:         math.Max(d.o, d.c) * 1.01,
			Low:          math.Min(d.o, d.c) * 0.99,
			Close:        d.c,
			Volume:       5000,
		}
	}
	if err := db.Create(&twBars).Error; err != nil {
		t.Fatalf("seed 2330.TW failed: %v", err)
	}

	if w := doAuthJSON(http.MethodGet, "/api/v1/lab/tw-disposition/events", nil); w.Code != 403 {
		t.Fatal("legacy list", w.Code)
	}
	fixture.GET("/lab/tw-disposition/events", disp.ListEvents)
	listW := doAuthJSON(http.MethodGet, "/fixture/lab/tw-disposition/events", nil)
	if listW.Code != http.StatusOK {
		t.Fatalf("list events status=%d body=%s", listW.Code, listW.Body.String())
	}

	btW := doAuthJSON(http.MethodPost, "/fixture/lab/tw-disposition/backtest", map[string]any{
		"filter": twdisp.FilterConfig{Market: "all", Regime: "all"},
		"strategy": twdisp.StrategyConfig{
			Side:      twdisp.SideLong,
			EntryRule: twdisp.EntryStartOpen,
			ExitRule:  twdisp.ExitReleaseClose,
			FeeRate:   0,
			TaxRate:   0,
		},
		"auto_fetch_klines": false,
	})
	if btW.Code != http.StatusOK {
		t.Fatalf("tw-disposition backtest status=%d body=%s", btW.Code, btW.Body.String())
	}
	var btResp twdispsvc.BacktestResponse
	if err := json.Unmarshal(btW.Body.Bytes(), &btResp); err != nil || btResp.Result.Summary.ExecutedTrades != 1 {
		t.Fatalf("unexpected tw-disposition backtest: %s", btW.Body.String())
	}
	if math.Abs(btResp.Result.Trades[0].ReturnPct-18.0) > 0.05 {
		t.Fatalf("ReturnPct = %.2f, want 18.00", btResp.Result.Trades[0].ReturnPct)
	}
}
