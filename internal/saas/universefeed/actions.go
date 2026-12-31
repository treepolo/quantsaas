package universefeed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Keep events in the work input/manifest. Replay must never contact a provider.
type Corporate struct {
	Revision                              int             `json:",omitempty"`
	Pending                               []PendingAction `json:",omitempty"`
	sessions                              []int64
	Audit                                 string   `json:",omitempty"`
	Notices                               []Notice `json:",omitempty"`
	Source, First, Last, AsOf, Instrument string
	Events                                []Distribution
}
type Distribution struct {
	// The official ex-rights ratio is for signal continuity only. No paid shares are purchased.
	PaidIssue       bool    `json:",omitempty"`
	SignalFactor    float64 `json:",omitempty"`
	OfficialDay     string  `json:",omitempty"`
	Incomplete      bool    `json:",omitempty"`
	Upper, Lower    float64
	Official        string `json:",omitempty"`
	Day             string
	Split, Dividend float64
}
type eventRecord struct {
	Date                           int64
	Numerator, Denominator, Amount float64
}
type chart struct {
	Meta      struct{ Symbol, Currency, InstrumentType string }
	Timestamp []int64
	Events    struct{ Splits, Dividends map[string]eventRecord }
}

func chartActions(ctx context.Context, key, first string, now time.Time) (Corporate, error) {
	market, symbol, ok := strings.Cut(key, "/")
	from, err := time.Parse(time.DateOnly, first)
	if !ok || err != nil || symbol == "" || strings.ContainsAny(symbol, "/?#") {
		return Corporate{}, errors.New("公司行動代號或日期錯誤")
	}
	suffixes := []string{""}
	currency := "USD"
	if market == "TW" {
		suffixes = []string{".TW", ".TWO"}
		currency = "TWD"
	} else if market != "US" {
		return Corporate{}, errors.New("未知市場")
	} else {
		symbol = strings.ReplaceAll(symbol, ".", "-")
	}
	since := from.AddDate(0, 0, -7)
	if first >= "2026-01-01" && since.Year() == 2025 {
		since = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	for _, suffix := range suffixes {
		ticker := symbol + suffix
		endpoint := fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s?period1=%d&period2=%d&interval=1d&events=div%%2Csplits", url.PathEscape(ticker), since.Unix(), now.Unix())
		req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
		if e != nil {
			return Corporate{}, e
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		res, e := (&http.Client{Timeout: 12 * time.Second}).Do(req)
		if e != nil {
			return Corporate{}, e
		}
		if res.StatusCode == 404 {
			res.Body.Close()
			continue
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return Corporate{}, fmt.Errorf("權息來源 HTTP %d", res.StatusCode)
		}
		var env struct{ Chart struct{ Result []chart } }
		e = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&env)
		res.Body.Close()
		if e != nil || len(env.Chart.Result) != 1 {
			continue
		}
		c := env.Chart.Result[0]
		if !strings.EqualFold(c.Meta.Symbol, ticker) || c.Meta.Currency != currency || len(c.Timestamp) == 0 {
			continue
		}
		return c.snapshot(now)
	}
	return Corporate{}, errors.New("查無相符權息")
}
func (c chart) snapshot(now time.Time) (Corporate, error) {
	dayOf := func(t int64) string { return time.Unix(t, 0).UTC().Format(time.DateOnly) }
	out := Corporate{sessions: c.Timestamp, Source: "Yahoo Finance/" + c.Meta.Symbol, First: dayOf(c.Timestamp[0]), Last: dayOf(c.Timestamp[len(c.Timestamp)-1]), AsOf: now.UTC().Format(time.DateOnly), Instrument: c.Meta.InstrumentType}
	byDay := map[string]Distribution{}
	for _, r := range c.Events.Splits {
		if r.Date <= 0 || r.Numerator <= 0 || r.Denominator <= 0 {
			return Corporate{}, errors.New("分割資料無效")
		}
		day := dayOf(r.Date)
		v := byDay[day]
		v.Day = day
		v.Split = r.Numerator / r.Denominator
		byDay[day] = v
	}
	for _, r := range c.Events.Dividends {
		if r.Date <= 0 || r.Amount < 0 {
			return Corporate{}, errors.New("股息資料無效")
		}
		day := dayOf(r.Date)
		v := byDay[day]
		v.Day = day
		v.Dividend += r.Amount
		byDay[day] = v
	}
	for _, v := range byDay {
		out.Events = append(out.Events, v)
	}
	sort.Slice(out.Events, func(i, j int) bool { return out.Events[i].Day < out.Events[j].Day })
	// Chart cash distributions use today's share count. Restore ex-date units.
	scale := 1.
	for i := len(out.Events) - 1; i >= 0; i-- {
		v := &out.Events[i]
		v.Dividend *= scale
		if v.Split > 0 {
			scale *= v.Split
		}
	}
	return out, nil
}

// A suspended security can split on a date without a quote.
func (c Corporate) At(prev, day, vintage string) (split, dividend, multiplier float64) {
	multiplier = 1
	for _, e := range c.Events {
		if e.Day > day {
			if e.Day <= vintage && e.Split > 0 {
				multiplier *= e.Split
			}
			continue
		}
		if e.Day <= prev || prev == "" && e.Day != day {
			continue
		}
		dividend += e.Dividend
		if e.Split > 0 {
			if split == 0 {
				split = 1
			}
			split *= e.Split
			dividend /= e.Split
		}
	}
	return
}

// Standard TW stock and domestic ETF schedules. Explicit exchange limits take precedence.
func Limits(day string, ref float64, etf bool) (float64, float64) {
	if ref <= 0 || day < "2005-03-01" {
		return 0, 0
	}
	tick := func(c int) int {
		if etf {
			if c < 5000 {
				return 1
			}
			return 5
		}
		switch {
		case c < 1000:
			return 1
		case c < 5000:
			return 5
		case c < 10000:
			return 10
		case c < 50000:
			return 50
		case c < 100000:
			return 100
		}
		return 500
	}
	base := ref * 100
	pct := 10
	if day < "2015-06-01" {
		pct = 7
	}
	up := int(math.Floor(base*float64(100+pct)/100 + 1e-7))
	down := int(math.Ceil(base*float64(100-pct)/100 - 1e-7))
	up -= up % tick(up)
	step := tick(down)
	down = (down + step - 1) / step * step
	if float64(up) <= base {
		n := int(math.Floor(base))
		up = n + tick(n) - n%tick(n)
	}
	if float64(down) >= base {
		n := int(math.Ceil(base)) - 1
		down = n - n%tick(n)
	}
	return float64(up) / 100, float64(max(1, down)) / 100
}
