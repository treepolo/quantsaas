package marketdata

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/transform"
)

const taifexFutDataDownURL = "https://www.taifex.com.tw/cht/3/futDataDown"

// fetchTAIFEXTXKLines 從台灣期交所官方下載介面抓取台指期（TX）及 0050 ETF 期貨（NYF / SRF）近月連續日線。
// _DAY 僅取「一般」純日盤；_NIGHT 合併同交易日期之「盤後（夜盤）」與「一般（日盤）」為完整日夜盤 K 線。
func fetchTAIFEXTXKLines(ctx context.Context, httpClient *http.Client, symbol string, interval string, startTimeMs int64, endTimeMs int64) ([]BinanceKLine, error) {
	if normalizeInterval(interval) != "1d" {
		return nil, ErrUnsupportedInterval
	}
	commodityID := "TX"
	mergeNightAndDay := false
	switch strings.ToUpper(strings.TrimSpace(symbol)) {
	case "TX_DAY":
		commodityID = "TX"
		mergeNightAndDay = false
	case "TX_NIGHT":
		commodityID = "TX"
		mergeNightAndDay = true
	case "NYF_DAY":
		commodityID = "NYF"
		mergeNightAndDay = false
	case "NYF_NIGHT":
		commodityID = "NYF"
		mergeNightAndDay = true
	case "SRF_DAY":
		commodityID = "SRF"
		mergeNightAndDay = false
	case "SRF_NIGHT":
		commodityID = "SRF"
		mergeNightAndDay = true
	default:
		return nil, ErrUnsupportedInstrument
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 25 * time.Second}
	}
	if endTimeMs <= 0 {
		endTimeMs = time.Now().UTC().UnixMilli()
	}
	if startTimeMs <= 0 {
		startTimeMs = time.Now().UTC().AddDate(0, 0, -14).UnixMilli()
	}

	startDay := time.UnixMilli(startTimeMs).UTC().Truncate(24 * time.Hour)
	endDay := time.UnixMilli(endTimeMs).UTC().Truncate(24 * time.Hour)
	if endDay.Before(startDay) {
		return nil, nil
	}

	type dayCandidate struct {
		expiry string
		bar    BinanceKLine
	}
	byTime := make(map[int64]dayCandidate)

	// 期交所單次查詢上限為 30 天，統一以 25 天分段抓取
	chunkDays := 25
	for cur := startDay; !cur.After(endDay); {
		chunkEnd := cur.AddDate(0, 0, chunkDays)
		if chunkEnd.After(endDay) {
			chunkEnd = endDay
		}
		qURL := fmt.Sprintf(
			"%s?down_type=1&commodity_id=%s&queryStartDate=%s&queryEndDate=%s",
			taifexFutDataDownURL,
			commodityID,
			cur.Format("2006/01/02"),
			chunkEnd.Format("2006/01/02"),
		)
		var fetchErr error
		for attempt := 0; attempt < 2; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(600 * time.Millisecond):
				}
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, qURL, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", yahooUserAgent)
			resp, err := httpClient.Do(req)
			if err != nil {
				fetchErr = fmt.Errorf("taifex request failed: %w", err)
				continue
			}
			bodyBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
			resp.Body.Close()
			if readErr != nil {
				fetchErr = fmt.Errorf("taifex read failed: %w", readErr)
				continue
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				fetchErr = fmt.Errorf("taifex status %d", resp.StatusCode)
				continue
			}
			fetchErr = nil
			parsed, err := parseTAIFEXTXCSV(bodyBytes, commodityID, mergeNightAndDay)
			if err != nil {
				fetchErr = err
				continue
			}
			for ot, cand := range parsed {
				if ot < startDay.UnixMilli() || ot > endTimeMs {
					continue
				}
				if prev, exists := byTime[ot]; !exists || cand.expiry < prev.expiry {
					byTime[ot] = cand
				}
			}
			break
		}
		if fetchErr != nil {
			return nil, fetchErr
		}
		cur = chunkEnd.AddDate(0, 0, 1)
	}

	splitCutoffMs := time.Date(2025, 6, 18, 0, 0, 0, 0, time.UTC).UnixMilli()
	out := make([]BinanceKLine, 0, len(byTime))
	for _, cand := range byTime {
		bar := cand.bar
		// 0050 ETF 於 2025-06-18 執行 1 拆 4，期交所歷史原始價在該日前須同除 4 對齊還原股價
		if (commodityID == "NYF" || commodityID == "SRF") && bar.OpenTime < splitCutoffMs {
			bar.Open /= 4.0
			bar.High /= 4.0
			bar.Low /= 4.0
			bar.Close /= 4.0
		}
		out = append(out, bar)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OpenTime < out[j].OpenTime })
	return out, nil
}

func parseTAIFEXTXCSV(raw []byte, commodityID string, mergeNightAndDay bool) (map[int64]struct {
	expiry string
	bar    BinanceKLine
}, error) {
	decoded, _, err := transform.Bytes(traditionalchinese.Big5.NewDecoder(), raw)
	if err != nil {
		decoded = raw
	}
	trimmed := strings.TrimSpace(string(decoded))
	if trimmed == "" || strings.HasPrefix(trimmed, "<") {
		return map[int64]struct {
			expiry string
			bar    BinanceKLine
		}{}, nil
	}
	reader := csv.NewReader(strings.NewReader(trimmed))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	type sessionPair struct {
		day      *BinanceKLine
		night    *BinanceKLine
	}
	// grouped[ot][expiry] = sessionPair
	grouped := make(map[int64]map[string]*sessionPair)
	firstRow := true
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if firstRow {
			firstRow = false
			if len(rec) > 0 && strings.Contains(rec[0], "交易日期") {
				continue
			}
		}
		if len(rec) < 18 {
			continue
		}
		contract := strings.TrimSpace(rec[1])
		expiry := strings.TrimSpace(rec[2])
		session := strings.TrimSpace(rec[17])
		if contract != commodityID {
			continue
		}
		if !mergeNightAndDay && session != "一般" {
			continue
		}
		if mergeNightAndDay && session != "一般" && session != "盤後" {
			continue
		}
		if expiry == "" || strings.Contains(expiry, "/") || len(expiry) != 6 {
			continue
		}
		if _, err := strconv.Atoi(expiry); err != nil {
			continue
		}
		dt, err := time.Parse("2006/01/02", strings.TrimSpace(rec[0]))
		if err != nil {
			continue
		}
		openP, okO := parseTAIFEXFloat(rec[3])
		closeP, okC := parseTAIFEXFloat(rec[6])
		if !okO || !okC || openP <= 0 || closeP <= 0 {
			continue
		}
		highP, okH := parseTAIFEXFloat(rec[4])
		if !okH || highP <= 0 {
			highP = openP
			if closeP > highP {
				highP = closeP
			}
		}
		lowP, okL := parseTAIFEXFloat(rec[5])
		if !okL || lowP <= 0 {
			lowP = openP
			if closeP < lowP {
				lowP = closeP
			}
		}
		if highP < openP {
			highP = openP
		}
		if highP < closeP {
			highP = closeP
		}
		if lowP > openP {
			lowP = openP
		}
		if lowP > closeP {
			lowP = closeP
		}
		vol, _ := parseTAIFEXFloat(rec[9])
		ot := time.Date(dt.Year(), dt.Month(), dt.Day(), 0, 0, 0, 0, time.UTC).UnixMilli()
		bar := BinanceKLine{
			OpenTime: ot,
			Open:     openP,
			High:     highP,
			Low:      lowP,
			Close:    closeP,
			Volume:   vol,
		}
		if grouped[ot] == nil {
			grouped[ot] = make(map[string]*sessionPair)
		}
		pair := grouped[ot][expiry]
		if pair == nil {
			pair = &sessionPair{}
			grouped[ot][expiry] = pair
		}
		if session == "盤後" {
			pair.night = &bar
		} else {
			pair.day = &bar
		}
	}

	out := make(map[int64]struct {
		expiry string
		bar    BinanceKLine
	}, len(grouped))
	for ot, expMap := range grouped {
		bestExp := ""
		var bestPair *sessionPair
		for exp, pair := range expMap {
			if !mergeNightAndDay && pair.day == nil {
				continue
			}
			if bestExp == "" || exp < bestExp {
				bestExp = exp
				bestPair = pair
			}
		}
		if bestPair == nil {
			continue
		}
		var merged BinanceKLine
		if !mergeNightAndDay {
			merged = *bestPair.day
		} else if bestPair.night != nil && bestPair.day != nil {
			merged = BinanceKLine{
				OpenTime: ot,
				Open:     bestPair.night.Open,
				High:     maxFloat(bestPair.night.High, bestPair.day.High),
				Low:      minFloat(bestPair.night.Low, bestPair.day.Low),
				Close:    bestPair.day.Close,
				Volume:   bestPair.night.Volume + bestPair.day.Volume,
			}
		} else if bestPair.day != nil {
			merged = *bestPair.day
		} else {
			merged = *bestPair.night
		}
		out[ot] = struct {
			expiry string
			bar    BinanceKLine
		}{
			expiry: bestExp,
			bar:    merged,
		}
	}
	return out, nil
}

func maxFloat(a, b float64) float64 {
	if a >= b {
		return a
	}
	return b
}

func minFloat(a, b float64) float64 {
	if a <= b {
		return a
	}
	return b
}

func parseTAIFEXFloat(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" || s == "-" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
