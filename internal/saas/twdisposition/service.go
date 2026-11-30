package twdisposition

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"quantsaas/internal/saas/marketdata"
	saasstore "quantsaas/internal/saas/store"
	core "quantsaas/internal/twdisposition"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct {
	db         *gorm.DB
	marketData *marketdata.Service
	httpClient *http.Client
}

func NewService(db *gorm.DB, md *marketdata.Service) *Service {
	svc := &Service{
		db:         db,
		marketData: md,
		httpClient: &http.Client{Timeout: 25 * time.Second},
	}
	svc.cleanupLegacyMetadata()
	return svc
}

func (s *Service) cleanupLegacyMetadata() {
	if s.db == nil {
		return
	}
	// Fix legacy "tw_stock" / "台股" market tags so Taiwan disposition stocks appear under "tw" (台股).
	_ = s.db.Model(&saasstore.ResearchInstrument{}).
		Where("market IN ?", []string{"tw_stock", "台股"}).
		Update("market", "tw").Error

	// Clean any dirty TPEx relative link paths from research_instruments and tw_disposition_events.
	var insts []saasstore.ResearchInstrument
	if err := s.db.Where("display_name LIKE ?", "%mainboard/%").Find(&insts).Error; err == nil {
		for _, inst := range insts {
			cleaned := cleanStockName(inst.DisplayName)
			if cleaned != inst.DisplayName && cleaned != "" {
				_ = s.db.Model(&inst).Update("display_name", cleaned).Error
			}
		}
	}
	var events []saasstore.TWDispositionEvent
	if err := s.db.Where("stock_name LIKE ?", "%mainboard/%").Find(&events).Error; err == nil {
		for _, ev := range events {
			cleaned := cleanStockName(ev.StockName)
			if cleaned != ev.StockName && cleaned != "" {
				_ = s.db.Model(&ev).Update("stock_name", cleaned).Error
			}
		}
	}
}

func cleanStockName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Strip HTML tags if present
	for {
		lt := strings.IndexByte(s, '<')
		if lt < 0 {
			break
		}
		gt := strings.IndexByte(s[lt:], '>')
		if gt < 0 {
			s = s[:lt]
			break
		}
		s = s[:lt] + s[lt+gt+1:]
	}
	// Strip TPEx relative path suffixes such as "(../../../mainboard/...)"
	if idx := strings.Index(s, "(../"); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.Index(s, "（../"); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.Index(s, "../../../"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

type SyncRequest struct {
	StartDate        string   `json:"start_date"` // YYYY-MM-DD
	EndDate          string   `json:"end_date"`   // YYYY-MM-DD
	Markets          []string `json:"markets"`    // ["TWSE", "TPEx"]
	CommonStocksOnly bool     `json:"common_stocks_only"`
}

type SyncResult struct {
	Fetched  int      `json:"fetched"`
	Upserted int      `json:"upserted"`
	Warnings []string `json:"warnings,omitempty"`
}

type ImportCSVRequest struct {
	Market           string `json:"market"`
	CSVContent       string `json:"csv_content"`
	CommonStocksOnly bool   `json:"common_stocks_only"`
}

type BacktestRequest struct {
	Filter              core.FilterConfig   `json:"filter"`
	Strategy            core.StrategyConfig `json:"strategy"`
	AutoFetchKLines     bool                `json:"auto_fetch_klines"`
	MaxFetchSymbols     int                 `json:"max_fetch_symbols"`
}

type BacktestResponse struct {
	Result        core.BacktestResult `json:"result"`
	FetchedStocks int                 `json:"fetched_stocks"`
	FetchWarnings []string            `json:"fetch_warnings,omitempty"`
}

type EventsOverview struct {
	TotalCount   int                      `json:"total_count"`
	TWSECount    int                      `json:"twse_count"`
	TPExCount    int                      `json:"tpex_count"`
	LegacyCount  int                      `json:"legacy_count"`
	New2026Count int                      `json:"new_2026_count"`
	EarliestDate string                   `json:"earliest_date,omitempty"`
	LatestDate   string                   `json:"latest_date,omitempty"`
	Items        []core.DispositionEvent  `json:"items"`
}

func (s *Service) ListEvents(ctx context.Context, filter core.FilterConfig, limit int) (EventsOverview, error) {
	var rows []saasstore.TWDispositionEvent
	if err := s.db.WithContext(ctx).Order("start_date DESC, stock_code ASC").Find(&rows).Error; err != nil {
		return EventsOverview{}, err
	}
	all := make([]core.DispositionEvent, 0, len(rows))
	overview := EventsOverview{}
	for _, r := range rows {
		ev := modelToCore(r)
		all = append(all, ev)
		if ev.Market == core.MarketTPEx {
			overview.TPExCount++
		} else {
			overview.TWSECount++
		}
		if ev.Regime == core.RegimeNew2026 {
			overview.New2026Count++
		} else {
			overview.LegacyCount++
		}
		if overview.EarliestDate == "" || ev.StartDate < overview.EarliestDate {
			overview.EarliestDate = ev.StartDate
		}
		if overview.LatestDate == "" || ev.StartDate > overview.LatestDate {
			overview.LatestDate = ev.StartDate
		}
	}
	overview.TotalCount = len(all)

	filtered := core.FilterEvents(all, filter)
	// Reverse to show latest first in list table
	for i, j := 0, len(filtered)-1; i < j; i, j = i+1, j-1 {
		filtered[i], filtered[j] = filtered[j], filtered[i]
	}
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[:limit]
	}
	overview.Items = filtered
	return overview, nil
}

func (s *Service) ImportCSV(ctx context.Context, req ImportCSVRequest) (SyncResult, error) {
	market := core.MarketTWSE
	if strings.EqualFold(strings.TrimSpace(req.Market), core.MarketTPEx) {
		market = core.MarketTPEx
	}
	events, err := core.ParseOfficialCSV(market, req.CSVContent, req.CommonStocksOnly)
	if err != nil {
		return SyncResult{}, err
	}
	upserted, err := s.upsertEvents(ctx, events)
	if err != nil {
		return SyncResult{}, err
	}
	return SyncResult{Fetched: len(events), Upserted: upserted}, nil
}

func (s *Service) SyncOfficial(ctx context.Context, req SyncRequest) (SyncResult, error) {
	now := time.Now().In(time.FixedZone("Asia/Taipei", 8*3600))
	startStr := strings.TrimSpace(req.StartDate)
	endStr := strings.TrimSpace(req.EndDate)
	if endStr == "" {
		endStr = now.Format("2006-01-02")
	}
	if startStr == "" {
		startStr = now.AddDate(0, -3, 0).Format("2006-01-02")
	}
	startTime, err := time.Parse("2006-01-02", startStr)
	if err != nil {
		return SyncResult{}, fmt.Errorf("無效的開始日期 %q (需為 YYYY-MM-DD)", startStr)
	}
	endTime, err := time.Parse("2006-01-02", endStr)
	if err != nil || endTime.Before(startTime) {
		return SyncResult{}, fmt.Errorf("無效的結束日期 %q", endStr)
	}

	markets := req.Markets
	if len(markets) == 0 {
		markets = []string{core.MarketTWSE, core.MarketTPEx}
	}

	allEvents := make([]core.DispositionEvent, 0, 128)
	warnings := make([]string, 0, 4)

	for _, m := range markets {
		if strings.EqualFold(m, core.MarketTWSE) {
			ev, warn := s.fetchTWSE(ctx, startTime, endTime, req.CommonStocksOnly)
			allEvents = append(allEvents, ev...)
			if warn != "" {
				warnings = append(warnings, warn)
			}
		} else if strings.EqualFold(m, core.MarketTPEx) {
			ev, warn := s.fetchTPEx(ctx, startTime, endTime, req.CommonStocksOnly)
			allEvents = append(allEvents, ev...)
			if warn != "" {
				warnings = append(warnings, warn)
			}
		}
	}

	upserted, err := s.upsertEvents(ctx, allEvents)
	if err != nil {
		return SyncResult{}, err
	}
	return SyncResult{
		Fetched:  len(allEvents),
		Upserted: upserted,
		Warnings: warnings,
	}, nil
}

func (s *Service) fetchTWSE(ctx context.Context, start, end time.Time, commonOnly bool) ([]core.DispositionEvent, string) {
	// Primary historical endpoint: https://www.twse.com.tw/rwd/zh/announcement/punish?startDate=YYYYMMDD&endDate=YYYYMMDD&response=json
	endpoints := []string{
		fmt.Sprintf("https://www.twse.com.tw/rwd/zh/announcement/punish?startDate=%s&endDate=%s&response=json", start.Format("20060102"), end.Format("20060102")),
		fmt.Sprintf("https://www.twse.com.tw/announcement/punish?startDate=%s&endDate=%s&response=json", start.Format("20060102"), end.Format("20060102")),
	}
	var lastErr error
	for _, ep := range endpoints {
		body, err := s.httpGetBytes(ctx, ep)
		if err != nil {
			lastErr = err
			continue
		}
		events, err := parseTWSEResponse(body, commonOnly)
		if err == nil {
			return events, ""
		}
		lastErr = err
	}
	// Fallback to TWSE OpenAPI latest list
	body, err := s.httpGetBytes(ctx, "https://openapi.twse.com.tw/v1/announcement/punish")
	if err == nil {
		if events, parseErr := parseTWSEOpenAPI(body, commonOnly); parseErr == nil {
			return events, fmt.Sprintf("TWSE 歷史查詢暫時無法使用（%v），已退回抓取 OpenAPI 近期處置清單（%d 筆）", lastErr, len(events))
		}
	}
	return nil, fmt.Sprintf("TWSE 上市處置資料抓取失敗：%v（可改由證交所網頁匯出 CSV 手動匯入）", lastErr)
}

func (s *Service) fetchTPEx(ctx context.Context, start, end time.Time, commonOnly bool) ([]core.DispositionEvent, string) {
	// TPEx web API expects ROC dates like 115/01/01
	rocStart := fmt.Sprintf("%d/%02d/%02d", start.Year()-1911, start.Month(), start.Day())
	rocEnd := fmt.Sprintf("%d/%02d/%02d", end.Year()-1911, end.Month(), end.Day())
	q := url.Values{}
	q.Set("response", "json")
	q.Set("startDate", rocStart)
	q.Set("endDate", rocEnd)
	endpoints := []string{
		"https://www.tpex.org.tw/www/zh-tw/bulletin/disposal?" + q.Encode(),
		"https://www.tpex.org.tw/web/bulletin/disposal_information/disposal_information_result.php?l=zh-tw&sd=" + url.QueryEscape(rocStart) + "&ed=" + url.QueryEscape(rocEnd),
	}
	var lastErr error
	for _, ep := range endpoints {
		body, err := s.httpGetBytes(ctx, ep)
		if err != nil {
			lastErr = err
			continue
		}
		events, err := parseTPExResponse(body, commonOnly)
		if err == nil {
			return events, ""
		}
		lastErr = err
	}
	// Fallback to TPEx OpenAPI latest
	body, err := s.httpGetBytes(ctx, "https://www.tpex.org.tw/openapi/v1/tpex_trading_warning_disposal")
	if err == nil {
		if events, parseErr := parseTPExOpenAPI(body, commonOnly); parseErr == nil {
			return events, fmt.Sprintf("TPEx 歷史查詢暫時無法使用（%v），已退回抓取 OpenAPI 近期處置清單（%d 筆）", lastErr, len(events))
		}
	}
	return nil, fmt.Sprintf("TPEx 上櫃處置資料抓取失敗：%v（可改由櫃買中心網頁匯出 CSV 手動匯入）", lastErr)
}

func (s *Service) httpGetBytes(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) QuantSaaS/1.0")
	req.Header.Set("Accept", "application/json,text/plain,*/*")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
}

func parseTWSEResponse(raw []byte, commonOnly bool) ([]core.DispositionEvent, error) {
	var payload struct {
		Stat   string     `json:"stat"`
		Fields []string   `json:"fields"`
		Data   [][]string `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	if len(payload.Data) == 0 && payload.Stat != "" && !strings.Contains(strings.ToUpper(payload.Stat), "OK") && !strings.Contains(payload.Stat, "沒有符合條件") {
		return nil, fmt.Errorf("twse stat: %s", payload.Stat)
	}
	return parseTabularRows(core.MarketTWSE, payload.Fields, payload.Data, commonOnly), nil
}

func parseTWSEOpenAPI(raw []byte, commonOnly bool) ([]core.DispositionEvent, error) {
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	events := make([]core.DispositionEvent, 0, len(rows))
	for _, r := range rows {
		code := firstMapStr(r, "Code", "證券代號")
		if code == "" || (commonOnly && !core.IsCommonStockCode(code)) {
			continue
		}
		period := firstMapStr(r, "DispositionPeriod", "處置起迄時間")
		startISO, endISO, ok := core.ParsePeriodRange(period)
		if !ok {
			continue
		}
		annISO, _ := core.ParseTaiwanDate(firstMapStr(r, "Date", "公布日期"))
		if annISO == "" {
			annISO = startISO
		}
		cnt, _ := strconv.Atoi(firstMapStr(r, "NumberOfAnnouncement", "累計"))
		events = append(events, core.EnrichEvent(core.DispositionEvent{
			Market:          core.MarketTWSE,
			StockCode:       code,
			StockName:       firstMapStr(r, "Name", "證券名稱"),
			AnnounceDate:    annISO,
			StartDate:       startISO,
			EndDate:         endISO,
			CumulativeCount: cnt,
			MeasureText:     firstMapStr(r, "DispositionMeasures", "處置措施") + " " + firstMapStr(r, "DispositionDetail", "處置內容"),
			ReasonText:      firstMapStr(r, "DispositionCondition", "處置條件"),
		}))
	}
	return events, nil
}

func parseTPExResponse(raw []byte, commonOnly bool) ([]core.DispositionEvent, error) {
	// Modern TPEx returns {"tables":[{"fields":[...],"data":[[...]]}]} or legacy {"aaData":[[...]]}
	var modern struct {
		Tables []struct {
			Fields []string `json:"fields"`
			Data   [][]any  `json:"data"`
		} `json:"tables"`
		AAData [][]any `json:"aaData"`
	}
	if err := json.Unmarshal(raw, &modern); err != nil {
		return nil, err
	}
	if len(modern.Tables) > 0 {
		out := make([]core.DispositionEvent, 0, 64)
		for _, tbl := range modern.Tables {
			strRows := anyMatrixToStrings(tbl.Data)
			out = append(out, parseTabularRows(core.MarketTPEx, tbl.Fields, strRows, commonOnly)...)
		}
		return out, nil
	}
	if len(modern.AAData) > 0 {
		defaultFields := []string{"公布日期", "證券代號", "證券名稱", "處置起迄時間", "處置措施", "處置內容", "處置條件"}
		return parseTabularRows(core.MarketTPEx, defaultFields, anyMatrixToStrings(modern.AAData), commonOnly), nil
	}
	return nil, fmt.Errorf("unexpected TPEx response structure")
}

func parseTPExOpenAPI(raw []byte, commonOnly bool) ([]core.DispositionEvent, error) {
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	events := make([]core.DispositionEvent, 0, len(rows))
	for _, r := range rows {
		code := firstMapStr(r, "SecuritiesCompanyCode", "Code", "證券代號")
		if code == "" || (commonOnly && !core.IsCommonStockCode(code)) {
			continue
		}
		period := firstMapStr(r, "DispositionPeriod", "處置起迄期間", "處置起迄時間")
		startISO, endISO, ok := core.ParsePeriodRange(period)
		if !ok {
			continue
		}
		annISO, _ := core.ParseTaiwanDate(firstMapStr(r, "Date", "公布日期"))
		if annISO == "" {
			annISO = startISO
		}
		events = append(events, core.EnrichEvent(core.DispositionEvent{
			Market:       core.MarketTPEx,
			StockCode:    code,
			StockName:    firstMapStr(r, "CompanyName", "Name", "證券名稱"),
			AnnounceDate: annISO,
			StartDate:    startISO,
			EndDate:      endISO,
			MeasureText:  firstMapStr(r, "DispositionMeasures", "處置措施") + " " + firstMapStr(r, "DispositionContent", "處置內容"),
			ReasonText:   firstMapStr(r, "DispositionReasons", "處置原因"),
		}))
	}
	return events, nil
}

func parseTabularRows(market string, fields []string, data [][]string, commonOnly bool) []core.DispositionEvent {
	colAnnounce, colCode, colName, colCount, colReason, colPeriod, colMeasure, colDetail := -1, -1, -1, -1, -1, -1, -1, -1
	for idx, f := range fields {
		c := strings.TrimSpace(f)
		switch {
		case strings.Contains(c, "公布日期") || strings.Contains(c, "公告日期"):
			colAnnounce = idx
		case strings.Contains(c, "證券代號") || strings.Contains(c, "股票代號") || strings.Contains(c, "代號"):
			if colCode < 0 {
				colCode = idx
			}
		case strings.Contains(c, "證券名稱") || strings.Contains(c, "股票名稱") || strings.Contains(c, "名稱"):
			if colName < 0 {
				colName = idx
			}
		case strings.Contains(c, "累計"):
			colCount = idx
		case strings.Contains(c, "處置條件") || strings.Contains(c, "處置原因"):
			colReason = idx
		case strings.Contains(c, "處置起迄") || strings.Contains(c, "處置期間"):
			colPeriod = idx
		case strings.Contains(c, "處置措施"):
			colMeasure = idx
		case strings.Contains(c, "處置內容"):
			colDetail = idx
		}
	}
	out := make([]core.DispositionEvent, 0, len(data))
	for _, row := range data {
		get := func(i int) string {
			if i >= 0 && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		code := get(colCode)
		if code == "" || (commonOnly && !core.IsCommonStockCode(code)) {
			continue
		}
		startISO, endISO, ok := core.ParsePeriodRange(get(colPeriod))
		if !ok {
			// Try scanning all columns for a period range
			for _, cell := range row {
				if s, e, matched := core.ParsePeriodRange(cell); matched {
					startISO, endISO, ok = s, e, true
					break
				}
			}
		}
		if !ok {
			continue
		}
		annISO, _ := core.ParseTaiwanDate(get(colAnnounce))
		if annISO == "" {
			annISO = startISO
		}
		cnt, _ := strconv.Atoi(get(colCount))
		out = append(out, core.EnrichEvent(core.DispositionEvent{
			Market:          market,
			StockCode:       code,
			StockName:       get(colName),
			AnnounceDate:    annISO,
			StartDate:       startISO,
			EndDate:         endISO,
			CumulativeCount: cnt,
			MeasureText:     strings.TrimSpace(get(colMeasure) + " " + get(colDetail)),
			ReasonText:      get(colReason),
		}))
	}
	return out
}

func (s *Service) Backtest(ctx context.Context, req BacktestRequest) (BacktestResponse, error) {
	var rows []saasstore.TWDispositionEvent
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return BacktestResponse{}, err
	}
	all := make([]core.DispositionEvent, 0, len(rows))
	for _, r := range rows {
		all = append(all, modelToCore(r))
	}
	filtered := core.FilterEvents(all, req.Filter)

	// Determine needed date window per YahooSymbol
	type window struct {
		symbol  string
		name    string
		startMs int64
		endMs   int64
	}
	windows := map[string]*window{}
	for _, ev := range filtered {
		st, err1 := time.Parse("2006-01-02", ev.StartDate)
		et, err2 := time.Parse("2006-01-02", ev.EndDate)
		if err1 != nil || err2 != nil {
			continue
		}
		padStart := st.AddDate(0, 0, -15).UnixMilli()
		padEnd := et.AddDate(0, 0, 35).UnixMilli()
		if w, ok := windows[ev.YahooSymbol]; ok {
			if padStart < w.startMs {
				w.startMs = padStart
			}
			if padEnd > w.endMs {
				w.endMs = padEnd
			}
		} else {
			windows[ev.YahooSymbol] = &window{
				symbol:  ev.YahooSymbol,
				name:    strings.TrimSpace(ev.StockCode + " " + ev.StockName),
				startMs: padStart,
				endMs:   padEnd,
			}
		}
	}

	barsBySymbol := make(map[string][]core.DailyBar, len(windows))
	fetchedStocks := 0
	fetchWarnings := make([]string, 0)
	maxFetch := req.MaxFetchSymbols
	if maxFetch <= 0 {
		maxFetch = 30
	}

	for sym, w := range windows {
		bars, err := s.loadSymbolDailyBars(ctx, sym, w.startMs, w.endMs)
		if err != nil {
			fetchWarnings = append(fetchWarnings, fmt.Sprintf("%s 讀取失敗: %v", sym, err))
			continue
		}
		needFetch := !barsCoverRange(bars, w.startMs, w.endMs)
		if needFetch && req.AutoFetchKLines && s.marketData != nil {
			if fetchedStocks >= maxFetch {
				if len(fetchWarnings) == 0 || !strings.Contains(fetchWarnings[len(fetchWarnings)-1], "單次自動補抓上限") {
					fetchWarnings = append(fetchWarnings, fmt.Sprintf("已達單次自動補抓上限 %d 檔；已先用現有行情計算，可再次點擊補抓剩餘標的", maxFetch))
				}
			} else {
				_, _ = s.marketData.UpsertInstrument(ctx, marketdata.UpsertInstrumentRequest{
					ID:                 sym,
					Symbol:             sym,
					DisplayName:        cleanStockName(w.name),
					DataSource:         marketdata.DataSourceYahoo,
					SupportedIntervals: []string{"1d"},
					Market:             "tw",
				})
				nowMs := time.Now().UnixMilli()
				fetchEnd := w.endMs
				if fetchEnd > nowMs {
					fetchEnd = nowMs
				}
				if _, impErr := s.marketData.Import(ctx, marketdata.ImportRequest{
					InstrumentID: sym,
					DataSource:   marketdata.DataSourceYahoo,
					Symbol:       sym,
					Interval:     "1d",
					StartTimeMs:  w.startMs,
					EndTimeMs:    fetchEnd,
				}); impErr != nil {
					fetchWarnings = append(fetchWarnings, fmt.Sprintf("%s Yahoo 補抓失敗: %v", sym, impErr))
				} else {
					fetchedStocks++
					bars, _ = s.loadSymbolDailyBars(ctx, sym, w.startMs, w.endMs)
				}
			}
		}
		if len(bars) > 0 {
			barsBySymbol[sym] = bars
		}
	}

	res, err := core.RunBacktest(filtered, barsBySymbol, req.Strategy)
	if err != nil {
		return BacktestResponse{}, err
	}
	return BacktestResponse{
		Result:        res,
		FetchedStocks: fetchedStocks,
		FetchWarnings: fetchWarnings,
	}, nil
}

func (s *Service) loadSymbolDailyBars(ctx context.Context, yahooSymbol string, startMs, endMs int64) ([]core.DailyBar, error) {
	var rows []saasstore.KLine
	err := s.db.WithContext(ctx).
		Where("symbol = ? AND interval = ? AND open_time >= ? AND open_time <= ?", yahooSymbol, "1d", startMs, endMs).
		Order("open_time ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]core.DailyBar, 0, len(rows))
	seenDate := map[string]bool{}
	for _, r := range rows {
		d := core.TaipeiDateFromMs(r.OpenTime)
		if seenDate[d] {
			continue
		}
		seenDate[d] = true
		out = append(out, core.DailyBar{
			Date:  d,
			Open:  r.Open,
			High:  r.High,
			Low:   r.Low,
			Close: r.Close,
		})
	}
	return out, nil
}

func barsCoverRange(bars []core.DailyBar, startMs, endMs int64) bool {
	if len(bars) < 5 {
		return false
	}
	wantStart := core.TaipeiDateFromMs(startMs + 10*86400*1000)
	nowMs := time.Now().UnixMilli()
	checkEnd := endMs
	if checkEnd > nowMs {
		checkEnd = nowMs
	}
	wantEnd := core.TaipeiDateFromMs(checkEnd - 10*86400*1000)
	return bars[0].Date <= wantStart && bars[len(bars)-1].Date >= wantEnd
}

func (s *Service) upsertEvents(ctx context.Context, events []core.DispositionEvent) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}
	models := make([]saasstore.TWDispositionEvent, 0, len(events))
	seen := map[string]bool{}
	for _, ev := range events {
		ev = core.EnrichEvent(ev)
		key := ev.Market + "|" + ev.StockCode + "|" + ev.AnnounceDate + "|" + ev.StartDate
		if seen[key] {
			continue
		}
		seen[key] = true
		models = append(models, saasstore.TWDispositionEvent{
			Market:               ev.Market,
			StockCode:            ev.StockCode,
			StockName:            cleanStockName(ev.StockName),
			YahooSymbol:          ev.YahooSymbol,
			AnnounceDate:         ev.AnnounceDate,
			StartDate:            ev.StartDate,
			EndDate:              ev.EndDate,
			DispositionDays:      ev.DispositionDays,
			MatchIntervalMinutes: ev.MatchIntervalMinutes,
			PreCollectType:       ev.PreCollectType,
			IsDayTradeRelated:    ev.IsDayTradeRelated,
			CumulativeCount:      ev.CumulativeCount,
			CountTag:             ev.CountTag,
			Regime:               ev.Regime,
			MeasureText:          ev.MeasureText,
			ReasonText:           ev.ReasonText,
		})
	}
	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "market"},
			{Name: "stock_code"},
			{Name: "announce_date"},
			{Name: "start_date"},
		},
		DoUpdates: clause.AssignmentColumns([]string{
			"stock_name", "yahoo_symbol", "end_date", "disposition_days",
			"match_interval_minutes", "pre_collect_type", "is_day_trade_related",
			"cumulative_count", "count_tag", "regime", "measure_text", "reason_text", "updated_at",
		}),
	}).CreateInBatches(models, 100).Error; err != nil {
		return 0, err
	}
	return len(models), nil
}

func modelToCore(m saasstore.TWDispositionEvent) core.DispositionEvent {
	return core.DispositionEvent{
		ID:                   m.ID,
		Market:               m.Market,
		StockCode:            m.StockCode,
		StockName:            m.StockName,
		YahooSymbol:          m.YahooSymbol,
		AnnounceDate:         m.AnnounceDate,
		StartDate:            m.StartDate,
		EndDate:              m.EndDate,
		DispositionDays:      m.DispositionDays,
		MatchIntervalMinutes: m.MatchIntervalMinutes,
		PreCollectType:       m.PreCollectType,
		IsDayTradeRelated:    m.IsDayTradeRelated,
		CumulativeCount:      m.CumulativeCount,
		CountTag:             m.CountTag,
		Regime:               m.Regime,
		MeasureText:          m.MeasureText,
		ReasonText:           m.ReasonText,
	}
}

func anyMatrixToStrings(mat [][]any) [][]string {
	out := make([][]string, 0, len(mat))
	for _, row := range mat {
		srow := make([]string, len(row))
		for i, v := range row {
			if v != nil {
				srow[i] = strings.TrimSpace(fmt.Sprint(v))
			}
		}
		out = append(out, srow)
	}
	return out
}

func firstMapStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprint(v))
			if s != "" {
				return s
			}
		}
	}
	return ""
}
