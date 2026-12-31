// Package universefeed retrieves provider observations, not trade eligibility.
// A symbol may identify an ETF or warrant. Never infer stock type from its length.
package universefeed

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

type Quote struct {
	Volume                              int64
	Date, Market, Symbol, Source, Basis string
	Open, High, Low, Close              float64
	AvailableMS                         int64
}
type Gap struct{ Date, Symbol, Reason string }

var ErrNoQuotes = errors.New("行情零列，無法確認覆蓋")

type Batch struct {
	Corporate   *Corporate
	Quotes      []Quote
	Gaps        []Gap
	RetrievedMS int64
}
type Request struct {
	Source, Date, End, Symbol string
	OTC                       bool
}
type Client struct {
	HTTP                               *http.Client
	MassiveKey, AlpacaID, AlpacaSecret string
}

func day(s string) bool { _, err := time.Parse(time.DateOnly, s); return err == nil }
func (r Request) Validate() error {
	if !day(r.Date) {
		return errors.New("需要交易日 YYYY-MM-DD")
	}
	switch r.Source {
	case "twse", "tpex", "massive":
		if r.Symbol != "" || r.End != "" {
			return errors.New("整批來源需單一交易日")
		}
	case "finmind-us", "finmind-tw", "alpaca":
		if !day(r.End) || r.End < r.Date || strings.TrimSpace(r.Symbol) == "" {
			return errors.New("逐股來源需要代號及起迄日")
		}
	default:
		return errors.New("未知行情來源")
	}
	if r.Source != "massive" && r.OTC {
		return errors.New("OTC 選項只供 Massive")
	}
	return nil
}
func ReleaseTime(date string) (time.Time, error) {
	loc, e := time.LoadLocation("America/New_York")
	if e != nil {
		return time.Time{}, e
	}
	return time.ParseInLocation("2006-01-02 15:04", date+" 20:15", loc)
}
func (r Request) market() string {
	switch r.Source {
	case "twse", "tpex", "finmind-tw":
		return "TW"
	}
	return "US"
}
func (c Client) Fetch(r Request, now time.Time) (Batch, error) {
	var b Batch
	if e := r.Validate(); e != nil {
		return b, e
	}
	var endpoint string
	h := http.Header{}
	args := url.Values{}
	switch r.Source {
	case "twse":
		endpoint = "https://openapi.twse.com.tw/v1/exchangeReport/STOCK_DAY_ALL"
	case "tpex":
		endpoint = "https://www.tpex.org.tw/openapi/v1/tpex_mainboard_daily_close_quotes"
	case "massive":
		t, e := ReleaseTime(r.Date)
		if e != nil || now.Before(t) {
			return b, errors.New("尚未到免費行情開放時刻")
		}
		if c.MassiveKey == "" {
			return b, errors.New("缺少 MASSIVE_API_KEY")
		}
		endpoint = "https://api.massive.com/v2/aggs/grouped/locale/us/market/stocks/" + r.Date
		h.Set("Authorization", "Bearer "+c.MassiveKey)
		args.Set("adjusted", "false")
		args.Set("include_otc", strconv.FormatBool(r.OTC))
	case "finmind-us", "finmind-tw":
		endpoint = "https://api.finmindtrade.com/api/v4/data"
		dataset := "USStockPrice"
		if r.market() == "TW" {
			dataset = "TaiwanStockPrice"
		}
		args.Set("dataset", dataset)
		args.Set("data_id", r.Symbol)
		args.Set("start_date", r.Date)
		args.Set("end_date", r.End)
	case "alpaca":
		if c.AlpacaID == "" || c.AlpacaSecret == "" {
			return b, errors.New("缺少 Alpaca 授權")
		}
		endpoint = "https://data.alpaca.markets/v2/stocks/bars"
		h.Set("APCA-API-KEY-ID", c.AlpacaID)
		h.Set("APCA-API-SECRET-KEY", c.AlpacaSecret)
		args = url.Values{"symbols": {r.Symbol}, "timeframe": {"1Day"}, "feed": {"sip"}, "start": {r.Date}, "end": {r.End}, "adjustment": {"raw"}, "limit": {"10000"}}
	}
	req, e := http.NewRequest("GET", endpoint+"?"+args.Encode(), nil)
	if e != nil {
		return b, e
	}
	req.Header = h
	client := http.Client{Timeout: 45 * time.Second}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if r.Source == "alpaca" {
		return pages(&client, req, r)
	}
	res, e := client.Do(req)
	if e != nil {
		return b, fmt.Errorf("%s 連線失敗", r.Source)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return b, fmt.Errorf("%s HTTP %d", r.Source, res.StatusCode)
	}
	return Decode(r, res.Body, time.Now())
}

type record map[string]any

func field(row record, keys ...string) string {
	for _, key := range keys {
		if x, ok := row[key]; ok && x != nil {
			return strings.TrimSpace(fmt.Sprint(x))
		}
	}
	return ""
}
func price(s string) float64 {
	v, e := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	if e != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0
	}
	return v
}
func Decode(r Request, body io.Reader, retrieved time.Time) (Batch, error) {
	b := Batch{RetrievedMS: retrieved.UnixMilli()}
	if e := r.Validate(); e != nil {
		return b, e
	}
	dec := json.NewDecoder(body)
	dec.UseNumber()
	var rows []record
	basis := "raw"
	var e error
	switch r.Source {
	case "twse", "tpex":
		e = dec.Decode(&rows)
	case "finmind-tw", "finmind-us":
		var env struct {
			Status int
			Data   []record
		}
		e = dec.Decode(&env)
		if env.Status != 200 {
			return b, errors.New("FinMind 未回傳成功狀態")
		}
		rows = env.Data
		if r.Source == "finmind-us" {
			basis = "split-adjusted"
		}
	case "massive":
		var env struct {
			Adjusted *bool
			Results  []record
			Status   string
			Count    int `json:"resultsCount"`
		}
		e = dec.Decode(&env)
		if env.Adjusted == nil || *env.Adjusted || env.Status != "OK" || env.Count != len(env.Results) {
			return b, errors.New("美股批次不完整或價格口徑不符")
		}
		rows = env.Results
	case "alpaca":
		var env struct {
			Bars map[string][]record
			Next string `json:"next_page_token"`
		}
		e = dec.Decode(&env)
		if env.Next != "" {
			return b, errors.New("尚有下一頁，禁止發布不完整資料")
		}
		rows = env.Bars[r.Symbol]
	}
	if e != nil || dec.Decode(new(any)) != io.EOF {
		return b, errors.New("無法解析完整行情回應")
	}
	if len(rows) == 0 {
		return b, ErrNoQuotes
	}
	seen := map[string]bool{}
	east, _ := time.LoadLocation("America/New_York")
	for _, row := range rows {
		d := field(row, "Date", "date")
		s := field(row, "Symbol", "Code", "SecuritiesCompanyCode", "T", "stock_id")
		switch r.Source {
		case "twse", "tpex":
			if len(d) == 7 {
				n, _ := strconv.Atoi(d[:3])
				d = fmt.Sprintf("%04d-%s-%s", n+1911, d[3:5], d[5:])
			}
		case "massive":
			t, _ := strconv.ParseInt(field(row, "t"), 10, 64)
			d = time.UnixMilli(t).In(east).Format(time.DateOnly)
		case "alpaca":
			t, _ := time.Parse(time.RFC3339Nano, field(row, "t"))
			d = t.In(east).Format(time.DateOnly)
			s = r.Symbol
		}
		if s == "" || !day(d) || d < r.Date || (r.End == "" && d != r.Date) || (r.End != "" && d > r.End) || (r.Symbol != "" && s != r.Symbol) {
			return Batch{}, fmt.Errorf("交易日或代號不符 %s %s", d, s)
		}
		if seen[d+s] {
			return Batch{}, fmt.Errorf("重複日線 %s %s", d, s)
		}
		seen[d+s] = true
		q := Quote{Market: r.market(), Date: d, Source: r.Source, Basis: basis, Symbol: s, AvailableMS: b.RetrievedMS,
			Open: price(field(row, "Open", "open", "OpeningPrice", "o")), High: price(field(row, "High", "max", "HighestPrice", "h")), Low: price(field(row, "Low", "min", "LowestPrice", "l")), Close: price(field(row, "Close", "close", "ClosingPrice", "c"))}
		vol := price(field(row, "TradeVolume", "TradingShares", "TradingVolume", "Trading_Volume", "volume", "Volume", "v", "成交股數"))
		if vol > 0 && vol < math.MaxInt64 && math.Trunc(vol) == vol {
			q.Volume = int64(vol)
		}
		if q.Low <= 0 || q.High < q.Low || q.Open < q.Low || q.Close < q.Low || q.Open > q.High || q.Close > q.High {
			b.Gaps = append(b.Gaps, Gap{d, s, "開高低收缺值或超出區間"})
			continue
		}
		b.Quotes = append(b.Quotes, q)
	}
	if len(b.Quotes) == 0 {
		return b, ErrNoQuotes
	}
	return b, nil
}
