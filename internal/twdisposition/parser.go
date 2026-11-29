package twdisposition

import (
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	MarketTWSE = "TWSE"
	MarketTPEx = "TPEx"

	RegimeLegacy  = "legacy_pre_202608"
	RegimeNew2026 = "new_202608"

	NewRegimeEffectiveDate = "2026-08-10"

	CountTagFirst  = "first"
	CountTagRepeat = "repeat"

	PreCollectFull      = "full_precollect"
	PreCollectThreshold = "threshold_10_30"
	PreCollectOther     = "other"
)

type DispositionEvent struct {
	ID                   uint   `json:"id,omitempty"`
	Market               string `json:"market"`
	StockCode            string `json:"stock_code"`
	StockName            string `json:"stock_name"`
	YahooSymbol          string `json:"yahoo_symbol"`
	AnnounceDate         string `json:"announce_date"` // YYYY-MM-DD
	StartDate            string `json:"start_date"`    // YYYY-MM-DD
	EndDate              string `json:"end_date"`      // YYYY-MM-DD
	DispositionDays      int    `json:"disposition_days"`
	MatchIntervalMinutes int    `json:"match_interval_minutes"` // 2, 5, 20, 45, 0=unknown
	PreCollectType       string `json:"pre_collect_type"`
	IsDayTradeRelated    bool   `json:"is_day_trade_related"`
	CumulativeCount      int    `json:"cumulative_count"`
	CountTag             string `json:"count_tag"` // first | repeat
	Regime               string `json:"regime"`    // legacy_pre_202608 | new_202608
	MeasureText          string `json:"measure_text"`
	ReasonText           string `json:"reason_text"`
}

var (
	reROCDateSlash   = regexp.MustCompile(`(\d{2,3})[/\.\-](\d{1,2})[/\.\-](\d{1,2})`)
	reROCDateCJK     = regexp.MustCompile(`(\d{2,3})\s*年\s*(\d{1,2})\s*月\s*(\d{1,2})\s*日`)
	reADDate         = regexp.MustCompile(`(20\d{2})[/\.\-](\d{1,2})[/\.\-](\d{1,2})`)
	reMatchMinutes   = regexp.MustCompile(`(?:每|約每?)\s*(\d{1,2})\s*分鐘`)
	reMatchMinutesEN = regexp.MustCompile(`every\s+(\d{1,2}|two|five|twenty)\s+minutes?`)
	reDaysCount      = regexp.MustCompile(`(\d{1,2})\s*個營業日`)
)

// ParseTaiwanDate converts ROC (e.g. "115/11/24", "115年11月24日") or Gregorian
// date strings into ISO "YYYY-MM-DD".
func ParseTaiwanDate(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if m := reADDate.FindStringSubmatch(s); len(m) == 4 {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		if isValidYMD(y, mo, d) {
			return fmt.Sprintf("%04d-%02d-%02d", y, mo, d), true
		}
	}
	if m := reROCDateCJK.FindStringSubmatch(s); len(m) == 4 {
		ry, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		y := ry + 1911
		if isValidYMD(y, mo, d) {
			return fmt.Sprintf("%04d-%02d-%02d", y, mo, d), true
		}
	}
	if m := reROCDateSlash.FindStringSubmatch(s); len(m) == 4 {
		ry, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		y := ry + 1911
		if isValidYMD(y, mo, d) {
			return fmt.Sprintf("%04d-%02d-%02d", y, mo, d), true
		}
	}
	return "", false
}

func isValidYMD(y, mo, d int) bool {
	if y < 1995 || y > 2100 || mo < 1 || mo > 12 || d < 1 || d > 31 {
		return false
	}
	t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
	return t.Year() == y && int(t.Month()) == mo && t.Day() == d
}

// ParsePeriodRange extracts start and end ISO dates from strings such as
// "115/11/24～115/11/30" or "自115年11月24日起5個營業日(115年11月24日至115年11月30日)".
func ParsePeriodRange(raw string) (startISO string, endISO string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", false
	}
	// Collect all date tokens in order
	matches := make([]string, 0, 4)
	for _, token := range reADDate.FindAllString(s, -1) {
		if iso, valid := ParseTaiwanDate(token); valid {
			matches = append(matches, iso)
		}
	}
	if len(matches) < 2 {
		for _, token := range reROCDateSlash.FindAllString(s, -1) {
			if iso, valid := ParseTaiwanDate(token); valid {
				matches = append(matches, iso)
			}
		}
	}
	if len(matches) < 2 {
		for _, token := range reROCDateCJK.FindAllString(s, -1) {
			if iso, valid := ParseTaiwanDate(token); valid {
				matches = append(matches, iso)
			}
		}
	}
	if len(matches) < 2 {
		return "", "", false
	}
	// Deduplicate adjacent identical dates (e.g. "自115年11月24日起...(115年11月24日至115年11月30日)")
	startISO = matches[0]
	endISO = matches[len(matches)-1]
	if endISO < startISO {
		startISO, endISO = endISO, startISO
	}
	return startISO, endISO, true
}

func YahooSymbolFor(market string, stockCode string) string {
	code := strings.TrimSpace(strings.ToUpper(stockCode))
	if strings.HasSuffix(code, ".TW") || strings.HasSuffix(code, ".TWO") {
		return code
	}
	if strings.EqualFold(market, MarketTPEx) {
		return code + ".TWO"
	}
	return code + ".TW"
}

func IsCommonStockCode(code string) bool {
	c := strings.TrimSpace(code)
	if len(c) != 4 {
		return false
	}
	for i := 0; i < len(c); i++ {
		if c[i] < '0' || c[i] > '9' {
			return false
		}
	}
	// Exclude ETFs (00xx) and warrants (03xxxx-08xxxx already len 6)
	if strings.HasPrefix(c, "00") {
		return false
	}
	return true
}

// EnrichEvent normalizes derived fields (YahooSymbol, MatchIntervalMinutes,
// PreCollectType, IsDayTradeRelated, CountTag, Regime, DispositionDays).
func EnrichEvent(ev DispositionEvent) DispositionEvent {
	ev.StockCode = strings.TrimSpace(ev.StockCode)
	ev.StockName = strings.TrimSpace(ev.StockName)
	if strings.EqualFold(ev.Market, MarketTPEx) {
		ev.Market = MarketTPEx
	} else {
		ev.Market = MarketTWSE
	}
	ev.YahooSymbol = YahooSymbolFor(ev.Market, ev.StockCode)

	combined := ev.MeasureText + " " + ev.ReasonText
	if ev.MatchIntervalMinutes <= 0 {
		ev.MatchIntervalMinutes = parseMatchIntervalMinutes(combined)
	}
	if ev.PreCollectType == "" {
		ev.PreCollectType = parsePreCollectType(combined)
	}
	if !ev.IsDayTradeRelated {
		ev.IsDayTradeRelated = strings.Contains(combined, "當日沖銷") ||
			strings.Contains(combined, "當沖") ||
			strings.Contains(strings.ToLower(combined), "day trading")
	}
	if ev.DispositionDays <= 0 {
		if m := reDaysCount.FindStringSubmatch(combined); len(m) == 2 {
			if d, err := strconv.Atoi(m[1]); err == nil && d > 0 {
				ev.DispositionDays = d
			}
		}
	}
	if ev.DispositionDays <= 0 && ev.StartDate != "" && ev.EndDate != "" {
		ev.DispositionDays = estimateWeekdaysInclusive(ev.StartDate, ev.EndDate)
	}
	if ev.StartDate >= NewRegimeEffectiveDate {
		ev.Regime = RegimeNew2026
	} else {
		ev.Regime = RegimeLegacy
	}
	if ev.CountTag == "" {
		if ev.CumulativeCount >= 2 ||
			ev.MatchIntervalMinutes >= 20 ||
			strings.Contains(combined, "再次") ||
			strings.Contains(combined, "三十個營業日內曾發布") ||
			strings.Contains(combined, "30個營業日內曾發布") {
			ev.CountTag = CountTagRepeat
		} else {
			ev.CountTag = CountTagFirst
		}
	}
	return ev
}

func parseMatchIntervalMinutes(text string) int {
	if m := reMatchMinutes.FindStringSubmatch(text); len(m) == 2 {
		if mins, err := strconv.Atoi(m[1]); err == nil && mins > 0 {
			return mins
		}
	}
	if m := reMatchMinutesEN.FindStringSubmatch(strings.ToLower(text)); len(m) == 2 {
		switch m[1] {
		case "two":
			return 2
		case "five":
			return 5
		case "twenty":
			return 20
		default:
			if mins, err := strconv.Atoi(m[1]); err == nil && mins > 0 {
				return mins
			}
		}
	}
	return 0
}

func parsePreCollectType(text string) string {
	if strings.Contains(text, "單筆達10交易單位") || strings.Contains(text, "單筆達十交易單位") || strings.Contains(text, "多筆累積達30") {
		return PreCollectThreshold
	}
	if strings.Contains(text, "全部之買進價金") || strings.Contains(text, "預收全部") || strings.Contains(text, "收足款券") {
		return PreCollectFull
	}
	return PreCollectOther
}

func estimateWeekdaysInclusive(startISO, endISO string) int {
	s, err1 := time.Parse("2006-01-02", startISO)
	e, err2 := time.Parse("2006-01-02", endISO)
	if err1 != nil || err2 != nil || e.Before(s) {
		return 0
	}
	days := 0
	for cur := s; !cur.After(e); cur = cur.AddDate(0, 0, 1) {
		wd := cur.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			days++
		}
	}
	return days
}

// ParseOfficialCSV parses CSV exported from TWSE or TPEx disposition pages
// (header row auto-detected by column keywords).
func ParseOfficialCSV(market string, rawCSV string, commonStocksOnly bool) ([]DispositionEvent, error) {
	cleaned := strings.TrimPrefix(rawCSV, "\uFEFF")
	r := csv.NewReader(strings.NewReader(cleaned))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	var (
		colAnnounce = -1
		colCode     = -1
		colName     = -1
		colCount    = -1
		colReason   = -1
		colPeriod   = -1
		colMeasure  = -1
		colDetail   = -1
		headerFound = false
	)

	events := make([]DispositionEvent, 0, 64)
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		if !headerFound {
			for idx, cell := range rec {
				c := strings.TrimSpace(cell)
				switch {
				case strings.Contains(c, "公布日期") || strings.Contains(c, "公告日期"):
					colAnnounce = idx
				case strings.Contains(c, "證券代號") || strings.Contains(c, "股票代號"):
					colCode = idx
				case strings.Contains(c, "證券名稱") || strings.Contains(c, "股票名稱"):
					colName = idx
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
			if colCode >= 0 && colPeriod >= 0 {
				headerFound = true
			}
			continue
		}

		get := func(idx int) string {
			if idx >= 0 && idx < len(rec) {
				return strings.TrimSpace(rec[idx])
			}
			return ""
		}

		code := get(colCode)
		if code == "" {
			continue
		}
		if commonStocksOnly && !IsCommonStockCode(code) {
			continue
		}
		startISO, endISO, ok := ParsePeriodRange(get(colPeriod))
		if !ok {
			continue
		}
		announceISO, _ := ParseTaiwanDate(get(colAnnounce))
		if announceISO == "" {
			announceISO = startISO
		}
		cnt, _ := strconv.Atoi(strings.TrimSpace(get(colCount)))
		measure := strings.TrimSpace(get(colMeasure) + " " + get(colDetail))
		ev := EnrichEvent(DispositionEvent{
			Market:          market,
			StockCode:       code,
			StockName:       get(colName),
			AnnounceDate:    announceISO,
			StartDate:       startISO,
			EndDate:         endISO,
			CumulativeCount: cnt,
			MeasureText:     measure,
			ReasonText:      get(colReason),
		})
		events = append(events, ev)
	}

	if !headerFound {
		return nil, fmt.Errorf("找不到處置公告表頭（需包含「證券代號」與「處置起迄時間／處置期間」欄位）")
	}
	return events, nil
}
