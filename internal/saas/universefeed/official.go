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
	"regexp"
	"sort"
	"strconv"
	"strings"

	"time"
)

type Notice struct{ First, Last, Reason string }
type reportTable struct {
	Data   [][]string
	Fields []string
}
type exchangeReply struct {
	Stat string
	reportTable
	Tables []reportTable
}

var tags = regexp.MustCompile("<[^>]+>")
var digits = regexp.MustCompile("[0-9]+")
var valueRE = regexp.MustCompile("[0-9]+(?:[.][0-9]+)?")

func exchange(ctx context.Context, endpoint string) (reportTable, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil {
		return reportTable{}, e
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, e := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if e != nil {
		return reportTable{}, e
	}
	defer resp.Body.Close()
	var reply exchangeReply
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&reply) != nil || !strings.EqualFold(reply.Stat, "ok") {
		return reportTable{}, errors.New("交易所報表無法核對")
	}
	if len(reply.Tables) > 0 {
		return reply.Tables[0], nil
	}
	return reply.reportTable, nil
}
func rocDay(raw string) string {
	s := strings.Join(digits.FindAllString(raw, -1), "")
	if len(s) == 7 {
		year, _ := strconv.Atoi(s[:3])
		s = fmt.Sprint(year+1911) + s[3:]
	}
	t, e := time.Parse("20060102", s)
	if e != nil {
		return ""
	}
	return t.Format(time.DateOnly)
}
func number(raw string) (float64, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if strings.HasPrefix(s, "-") {
		return 0, false
	}
	v, e := strconv.ParseFloat(valueRE.FindString(s), 64)
	return v, e == nil
}

// Reuse a market-wide list for all symbols. Do not cache network errors as empty reports.
func report(ctx context.Context, source string, year int) (map[string][][]string, error) {
	key := source + strconv.Itoa(year)
	return annual.get(ctx, key, func() (map[string][][]string, error) {
		return loadReport(ctx, source, year)
	})
}
func loadReport(ctx context.Context, source string, year int) (map[string][][]string, error) {
	var endpoint string
	switch source {
	case "TWT49U":
		endpoint = "https://www.twse.com.tw/rwd/zh/exRight/TWT49U"
	case "TWTAUU":
		endpoint = "https://www.twse.com.tw/exchangeReport/TWTAUU"
	default:
		endpoint = "https://www.tpex.org.tw/www/zh-tw/bulletin/" + source
	}
	sep := ""
	if strings.Contains(endpoint, "tpex") {
		sep = "/"
	}
	t, e := exchange(ctx, fmt.Sprintf("%s?startDate=%d%s01%s01&endDate=%d%s12%s31&response=json", endpoint, year, sep, sep, year, sep, sep))
	if e != nil {
		return nil, e
	}
	rows := map[string][][]string{}
	if len(t.Fields) < 10 || len(t.Data) == 0 || !strings.Contains(t.Fields[1], "代號") {
		return nil, errors.New("報表未提供可核對欄位")
	}
	for _, r := range t.Data {
		if len(r) < 11 || !strings.HasPrefix(rocDay(r[0]), strconv.Itoa(year)) {
			return nil, errors.New("交易所資料格式或期間不符")
		}
		// TPEx has published both layouts. In historical tables column 15
		// is the employee bonus, not a rights issue. Resolve by header.
		if source == "exDailyQ" {
			if err := normalizeOTC(t.Fields, r); err != nil {
				return nil, err
			}
		}
		k := strings.TrimSpace(r[1])
		rows[k] = append(rows[k], r)
	}
	return rows, nil
}
func officialEvent(ctx context.Context, source string, r []string) (Distribution, bool) {
	return eventWithReference(ctx, source, r, matchesReference)
}
func eventWithReference(ctx context.Context, source string, r []string, check func([]string, float64, float64) bool) (Distribution, bool) {
	d := Distribution{Day: rocDay(r[0]), Official: source}
	hi := 5
	if source == "TWT49U" {
		hi = 7
	}
	if source == "exDailyQ" {
		hi = 9
	}
	d.Upper, _ = number(r[hi])
	d.Lower, _ = number(r[hi+1])
	var cash, shares string
	switch source {
	case "TWT49U":
		if strings.TrimSpace(r[6]) == "息" {
			cash = r[5]
			shares = "0"
			break
		}
		if len(r) < 12 {
			return d, false
		}
		row := detail(ctx, "exRight/TWT49UDetail", "T1", r[11], func(row []string) bool {
			cash, cok := number(row[2])
			shares, sok := number(row[4])
			paid, pok := number(row[6])
			return cok && sok && pok && (paid > 0 || shares > 0 && check(r, cash, 1+shares/1000))
		})
		if len(row) < 7 {
			return d, false
		}
		paid, _ := number(row[6])
		d.PaidIssue = paid > 0
		cash, shares = row[2], row[4]
	case "TWTAUU":
		row := detail(ctx, "reducation/TWTAVUDetail", "FILE_DATE", r[10], func(row []string) bool {
			n, ok := number(row[3])
			_, cok := number(row[4])
			_, pok := number(row[6])
			return ok && n > 0 && cok && pok
		})
		if len(row) < 7 {
			return d, false
		}
		paid, _ := number(row[6])
		d.PaidIssue = paid > 0
		shares, cash = row[3], row[4]
		extra, _ := number(row[5])
		d.Dividend = extra
	case "exDailyQ":
		if len(r) < 16 {
			return d, false
		}
		paid, ok := number(r[15])
		if !ok {
			return d, false
		}
		d.PaidIssue = paid > 0
		cash, shares = r[13], r[14]
	case "revivt":
		s := tags.ReplaceAllString(r[10], " ")
		value := func(label string) string {
			_, v, ok := strings.Cut(s, label)
			if !ok {
				return ""
			}
			return valueRE.FindString(v)
		}
		shares = value("每壹仟股換發新股票")
		cash = value("每股退還股款")
	}
	v, ok := number(cash)
	n, known := number(shares)
	if !ok || !known {
		return d, false
	}
	d.Dividend += v
	if source == "TWTAUU" || source == "revivt" {
		if n <= 0 {
			return d, false
		}
		d.Split = n / 1000
	} else if n > 0 {
		d.Split = 1 + n/1000
	}
	if d.PaidIssue {
		before, b := number(r[3])
		ref, a := number(r[4])
		if !b || !a || before <= 0 || ref <= 0 {
			return d, false
		}
		d.SignalFactor = before / ref
		return d, true
	}
	if source == "TWT49U" && !check(r, d.Dividend, max(1., d.Split)) {
		return d, false
	}
	return d, d.Split > 0 || d.Dividend > 0
}
func detail(ctx context.Context, path, dateKey, key string, valid func([]string) bool) []string {
	id, day, ok := strings.Cut(key, ",")
	if !ok {
		return nil
	}
	id = strings.TrimSpace(id)
	args := url.Values{"STK_NO": {id}, dateKey: {strings.TrimSpace(day)}, "response": {"json"}}
	endpoint := "https://www.twse.com.tw/rwd/zh/" + path + "?" + args.Encode()
	row, _ := details.get(ctx, endpoint, func() ([]string, error) {
		t, e := exchange(ctx, endpoint)
		if e != nil || len(t.Data) != 1 || len(t.Data[0]) < 7 || strings.TrimSpace(t.Data[0][0]) != id || !valid(t.Data[0]) {
			return nil, errors.New("明細無法核對")
		}
		return t.Data[0], nil
	})
	if row != nil && !valid(row) {
		details.drop(endpoint)
		return nil
	}
	return row
}
func (c *Corporate) mergeOfficial(d Distribution, complete bool) {
	if !complete {
		d.Incomplete = true
		c.Pending = append(c.Pending, PendingAction{d.Official, d.Day, d.Day})
	}
	c.alignSession(&d, complete)
	idx := sort.Search(len(c.Events), func(i int) bool { return c.Events[i].Day >= d.Day })
	notice := func(reason string) { c.Notices = append(c.Notices, Notice{d.Day, d.Day, d.Official + reason}) }
	if !complete {
		notice(" 未完成，請單獨補抓 " + firstDate(d) + " 明細或人工核對股數與現金")
	}
	if d.PaidIssue && complete {
		notice(" 有償現金增資，假設不認購，僅計入無償股數與現金，訊號按官方參考價還原")
	}
	if idx < len(c.Events) && c.Events[idx].Day == d.Day {
		old := c.Events[idx]
		if !complete {
			d.Split = old.Split
			d.Dividend = old.Dividend
		} else if math.Abs(d.Split-old.Split) > 1e-6 || math.Abs(d.Dividend-old.Dividend) > 1e-4 {
			notice(" 與備援不符，已採官方資料")
		}
		c.Events[idx] = d
	} else {
		notice(" 備援漏列，請核對事件")
		c.Events = append(c.Events, Distribution{})
		copy(c.Events[idx+1:], c.Events[idx:])
		c.Events[idx] = d
	}
}

func Actions(ctx context.Context, key, first string, now time.Time) (Corporate, error) {
	return ActionsThrough(ctx, key, first, now.UTC().Format(time.DateOnly), now)
}
func ActionsThrough(ctx context.Context, key, first, last string, now time.Time) (Corporate, error) {
	c, e := chartActions(ctx, key, first, now)
	if !strings.HasPrefix(key, "TW/") || !day(first) || !day(last) || last < first {
		return c, e
	}
	symbol := strings.TrimPrefix(key, "TW/")
	sources := []string{"TWT49U", "TWTAUU"}
	if strings.HasSuffix(c.Source, ".TWO") {
		sources = []string{"exDailyQ", "revivt"}
	}
	if e != nil {
		sources = append(sources, "exDailyQ", "revivt")
		c = Corporate{First: first, Last: last, AsOf: now.UTC().Format(time.DateOnly), Source: "TWSE/TPEx"}
		c.Notices = append(c.Notices, Notice{first, last, "備援權息無法取得"})
	}
	c.Revision = ActionRevision
	c.Audit = strings.Join(sources, "+")
	c.Source = c.Audit + " · " + c.Source
	if e == nil && c.First > first {
		c.Notices = append(c.Notices, Notice{first, c.First, "備援早期行情未涵蓋，請核對"})
	}
	if e == nil && c.Last < last {
		c.Notices = append(c.Notices, Notice{c.Last, last, "備援末期行情未涵蓋，請核對"})
	}
	from, _ := strconv.Atoi(first[:4])
	to, _ := strconv.Atoi(last[:4])
	success := false
	for y := from; y <= to; y++ {
		start, end := max(first, fmt.Sprintf("%04d-01-01", y)), min(last, fmt.Sprintf("%04d-12-31", y))
		for _, src := range sources {
			if (src == "exDailyQ" && y < 2008) || (src == "revivt" && y < 2013) {
				c.Notices = append(c.Notices, Notice{start, end, src + " 官方報表起始年前"})
				continue
			}
			if ctx.Err() != nil {
				return Corporate{}, ctx.Err()
			}
			rows, err := report(ctx, src, y)
			if err != nil {
				c.Pending = append(c.Pending, PendingAction{src, start, end})
				c.Notices = append(c.Notices, Notice{start, end, src + " 未完成，請補抓年度報表"})
				continue
			}
			success = true
			for _, r := range rows[symbol] {
				d := rocDay(r[0])
				if d < start || d > end {
					continue
				}
				event, complete := officialEvent(ctx, src, r)
				c.mergeOfficial(event, complete)
			}
		}
	}
	if ctx.Err() != nil {
		return Corporate{}, ctx.Err()
	}
	c.sessions = nil
	if !success && e != nil {
		return Corporate{}, e
	}
	for _, d := range c.Events {
		if d.Day >= first && d.Day <= last && d.Official == "" {
			c.Notices = append(c.Notices, Notice{d.Day, d.Day, "官方未匹配，使用備援權息"})
		}
	}
	c.First = first
	c.Last = last
	return c, nil
}
