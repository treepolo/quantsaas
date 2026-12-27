package universefeed

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// A directory is a dated snapshot, never an assertion of past membership.
type Directory struct {
	Source, Market, Date string
	Symbols              []string
	Unclassified         []string
}

func DirectorySnapshot(source string) (Directory, error) {
	url := map[string]string{"twse": "https://openapi.twse.com.tw/v1/opendata/t187ap03_L", "tpex": "https://www.tpex.org.tw/openapi/v1/mopsfin_t187ap03_O", "nasdaq": "https://www.nasdaqtrader.com/dynamic/SymDir/nasdaqtraded.txt"}[source]
	if url == "" {
		return Directory{}, errors.New("未知名冊")
	}
	c := http.Client{Timeout: 20 * time.Second}
	resp, e := c.Get(url)
	if e != nil {
		return Directory{}, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Directory{}, errors.New("名冊取得失敗")
	}
	return parseDirectory(source, resp.Body)
}
func parseDirectory(source string, r io.Reader) (Directory, error) {
	d := Directory{Source: source, Market: "TW"}
	seen := map[string]bool{}
	add := func(id string) {
		if id != "" && !seen[id] {
			d.Symbols = append(d.Symbols, id)
			seen[id] = true
		}
	}
	if source == "nasdaq" {
		d.Market = "US"
		sc := bufio.NewScanner(r)
		if !sc.Scan() || !strings.HasPrefix(sc.Text(), "Nasdaq Traded|Symbol|Security Name|Listing Exchange|Market Category|ETF|Round Lot Size|Test Issue|") {
			return d, errors.New("證券類型欄位已改變")
		}
		for sc.Scan() {
			row := strings.Split(sc.Text(), "|")
			if strings.HasPrefix(row[0], "File Creation Time:") {
				d.Date = strings.TrimSpace(strings.TrimPrefix(row[0], "File Creation Time:"))
				continue
			}
			if len(row) < 8 || row[0] != "Y" || row[5] != "N" || row[7] != "N" {
				continue
			}
			name := strings.ToLower(row[2])
			if (strings.Contains(name, "common stock") || strings.Contains(name, "ordinary shares") || strings.Contains(name, "common shares")) && !strings.Contains(name, "warrant") && !strings.Contains(name, "unit consisting") && !strings.Contains(name, "preferred") {
				add(row[1])
			} else {
				d.Unclassified = append(d.Unclassified, row[1])
			}
		}
		if e := sc.Err(); e != nil {
			return d, e
		}
	} else {
		var rows []struct {
			Code                        string `json:"公司代號"`
			Report                      string `json:"出表日期"`
			SecuritiesCompanyCode, Date string
		}
		if e := json.NewDecoder(r).Decode(&rows); e != nil {
			return d, e
		}
		for _, row := range rows {
			date, id := row.Date, row.SecuritiesCompanyCode
			if source == "twse" {
				date, id = row.Report, row.Code
			}
			if date == "" || d.Date != "" && d.Date != date {
				return d, errors.New("名冊日期不一致")
			}
			d.Date = date
			add(strings.TrimSpace(id))
		}
	}
	if len(d.Symbols) == 0 || d.Date == "" {
		return d, errors.New("缺少名冊或日期")
	}
	sort.Strings(d.Symbols)
	sort.Strings(d.Unclassified)
	return d, nil
}
