// Command contest-audit imports into an isolated archive with no preview route.
// Only counts, dates and diagnostic codes may leave the archive.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	feed "quantsaas/internal/saas/universefeed"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const root = "data/contest-v11"

var client = http.Client{Timeout: 25 * time.Second}

type table struct {
	Fields []string
	Data   [][]any
}
type reply struct {
	Date   string
	Tables []table
	Data   [][]any
}
type record struct {
	Day, Market, Hash string
	Members           []string
	Errors            []feed.Gap
}
type counts struct{ Days, Symbols, Missing, Issues int }

var ticker = regexp.MustCompile("^[1-9][0-9]{3}$")

func ordinary(s string) bool { return ticker.MatchString(s) && !strings.HasPrefix(s, "91") }
func request(url string, parse func(reply) bool) bool {
	for attempt := 0; attempt < 3; attempt++ {
		time.Sleep(650 * time.Millisecond << attempt)
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("User-Agent", "Mozilla/5.0")
		res, e := client.Do(req)
		if e != nil {
			continue
		}
		var v reply
		e = json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&v)
		res.Body.Close()
		if e == nil && res.StatusCode == 200 && parse(v) {
			return true
		}
	}
	return false
}
func calendar(y, m int) []string {
	if y >= 2021 {
		return nil
	}
	var days []string
	prefix := fmt.Sprintf("%04d-%02d-", y, m)
	request(fmt.Sprintf("https://www.twse.com.tw/rwd/zh/afterTrading/FMTQIK?date=%04d%02d01&response=json", y, m), func(v reply) bool {
		var dates []string
		for _, r := range v.Data {
			if len(r) == 0 {
				return false
			}
			var yy, mm, dd int
			if n, _ := fmt.Sscanf(fmt.Sprint(r[0]), "%d/%d/%d", &yy, &mm, &dd); n != 3 || yy+1911 != y || mm != m {
				return false
			}
			day := prefix + fmt.Sprintf("%02d", dd)
			if _, e := time.Parse(time.DateOnly, day); e != nil || len(dates) > 0 && day <= dates[len(dates)-1] {
				return false
			}
			dates = append(dates, day)
		}
		days = dates
		return len(days) > 0
	})
	return days
}
func decode(v reply, market, day string) (record, feed.Batch) {
	rec := record{Day: day, Market: market}
	b := feed.Batch{RetrievedMS: time.Now().UnixMilli()}
	if v.Date != strings.ReplaceAll(day, "-", "") {
		return rec, b
	}
	for _, t := range v.Tables {
		idx := map[string]int{}
		for i, k := range t.Fields {
			idx[strings.TrimSpace(k)] = i + 1
		}
		keys := []string{"證券代號", "開盤價", "最高價", "最低價", "收盤價", "成交股數"}
		if market == "tpex" {
			keys = []string{"代號", "開盤", "最高", "最低", "收盤", "成交股數"}
		}
		ok := true
		for _, k := range keys {
			if idx[k] == 0 {
				ok = false
			}
		}
		if !ok {
			continue
		}
		seen := map[string]bool{}
		for _, r := range t.Data {
			get := func(i int) string {
				n := idx[keys[i]] - 1
				if n >= len(r) {
					return ""
				}
				return strings.TrimSpace(strings.ReplaceAll(fmt.Sprint(r[n]), ",", ""))
			}
			id := get(0)
			if !ordinary(id) {
				continue
			}
			if seen[id] {
				return record{}, feed.Batch{}
			}
			seen[id] = true
			rec.Members = append(rec.Members, id)
			num := func(i int) float64 { n, _ := strconv.ParseFloat(get(i), 64); return n }
			q := feed.Quote{Symbol: id, Market: "TW", Source: market, Basis: "raw", Date: day, AvailableMS: b.RetrievedMS, Open: num(1), High: num(2), Low: num(3), Close: num(4)}
			q.Volume, _ = strconv.ParseInt(get(5), 10, 64)
			gap := func(reason string) { rec.Errors = append(rec.Errors, feed.Gap{Date: day, Symbol: id, Reason: reason}) }
			if q.Volume <= 0 {
				if get(5) == "0" {
					gap("零成交，待核是否停牌")
				} else {
					gap("成交股數缺漏")
				}
				q.Volume = 0
			}
			if !(q.Low > 0 && q.Open >= q.Low && q.Close >= q.Low && q.Open <= q.High && q.Close <= q.High) {
				gap("日線不完整")
				continue
			}
			b.Quotes = append(b.Quotes, q)
		}
		b.Gaps = rec.Errors
		break
	}
	return rec, b
}
func save(path string, x any) error {
	data, e := json.Marshal(x)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".partial", data, 0600); e != nil {
		return e
	}
	return os.Rename(path+".partial", path)
}
func daily(day, market string) (record, error) {
	if _, err := time.Parse(time.DateOnly, day); err != nil || day >= "2021-01-01" {
		return record{}, fmt.Errorf("封鎖日期或日期無效")
	}
	a := feed.Archive{Root: root + "/archive", Owner: 1}
	path := root + "/pool/" + market + "-" + day + ".json"
	var r record
	if data, e := os.ReadFile(path); e == nil && json.Unmarshal(data, &r) == nil && r.Day == day && r.Market == market {
		if m, e := a.Open(r.Hash); e == nil && len(m.Parts) == 1 {
			if rows, e := a.Read(m.Parts[0]); e == nil && len(rows) > 0 {
				return r, nil
			}
		}
	}
	url := "https://www.twse.com.tw/rwd/zh/afterTrading/MI_INDEX?type=ALLBUT0999&response=json&date=" + strings.ReplaceAll(day, "-", "")
	if market == "tpex" {
		url = "https://www.tpex.org.tw/www/zh-tw/afterTrading/dailyQuotes?id=&response=json&date=" + strings.ReplaceAll(day, "-", "/")
	}
	var b feed.Batch
	if !request(url, func(v reply) bool { r, b = decode(v, market, day); return len(b.Quotes) > 0 }) {
		return record{}, errors.New("來源失敗或交易日、欄位不符")
	}
	hash, e := a.Save(feed.Request{Date: day, Source: market}, b)
	if e != nil {
		return record{}, errors.New("封存失敗")
	}
	r.Hash = hash
	return r, save(path, r)
}

type report struct {
	Years   map[int]map[string]*counts
	Missing []string
	Errors  []feed.Gap
}

func check() error {
	if err := os.MkdirAll(filepath.Join(root, "pool"), 0700); err != nil {
		return err
	}
	f, e := os.OpenFile(root+"/running", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	f.Close()
	defer os.Remove(root + "/running")
	out := report{Years: map[int]map[string]*counts{}, Missing: []string{"2012 上櫃減資表未涵蓋，暖機缺口", "日報名冊仍需核對證券類別、下市及公司行動明細"}}
	for y := 2012; y < 2021; y++ {
		out.Years[y] = map[string]*counts{"twse": {}, "tpex": {}}
		seen := map[string]map[string]bool{"twse": {}, "tpex": {}}
		for m := 1; m <= 12; m++ {
			days := calendar(y, m)
			if len(days) == 0 {
				out.Missing = append(out.Missing, fmt.Sprintf("%04d-%02d 交易日曆缺漏", y, m))
			}
			for _, day := range days {
				for _, market := range []string{"twse", "tpex"} {
					c := out.Years[y][market]
					r, e := daily(day, market)
					if e != nil {
						out.Missing = append(out.Missing, day+" "+market+" 下載或封存失敗")
						c.Missing++
						continue
					}
					c.Days++
					for _, id := range r.Members {
						seen[market][id] = true
					}
					c.Symbols = len(seen[market])
					c.Issues += len(r.Errors)
					out.Errors = append(out.Errors, r.Errors...)
				}
			}
			if e := save(root+"/gaps.json", out); e != nil {
				return e
			}
		}
	}
	if len(out.Missing) > 2 {
		return errors.New("缺日")
	}
	return nil
}
func main() {
	work := check
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "-refill" {
			os.Exit(2)
		}
		work = refill
	}
	if work() != nil {
		fmt.Println("未完成，請核對缺口清單或執行鎖")
		os.Exit(1)
	}
	fmt.Println("下載完成，缺口見 data/contest-v11/gaps.json")
}
