package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestContestSynthetic(t *testing.T) {
	if _, err := daily("2026-01-01", "twse"); err == nil || calendar(2021, 1) != nil {
		t.Fatal("sealed download")
	}
	for _, market := range []string{"twse", "tpex"} {
		fields := []string{"證券代號", "開盤價", "最高價", "最低價", "收盤價", "成交股數"}
		if market == "tpex" {
			fields = []string{"代號", "開盤", "最高", "最低", "收盤", "成交股數"}
		}
		v := reply{Date: "20120102", Tables: []table{{Fields: fields, Data: [][]any{{"2330", "3", "5", "1", "2", "1,000"}, {"0050"}, {"9103"}, {"1234A"}, {"1234", "3", "5", "1", "2", "--"}}}}}
		r, b := decode(v, market, "2012-01-02")
		if len(r.Members) != 2 || len(b.Quotes) != 2 || b.Quotes[0].Volume != 1000 || b.Quotes[1].Volume != 0 || len(r.Errors) != 1 {
			t.Fatal(market)
		}
		data, _ := json.Marshal(report{Errors: r.Errors})
		if strings.Contains(string(data), "Close") || strings.Contains(string(data), "Volume") {
			t.Fatal("unsafe report")
		}
	}
}
func TestContestImport(t *testing.T) {
	if os.Getenv("CHECK_IMPORT") != "1" {
		t.Skip()
	}
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(root+"/pool", 0700); err != nil {
		t.Fatal(err)
	}
	dates := calendar(2012, 1)
	if len(dates) == 0 {
		t.Fatal("calendar")
	}
	for _, market := range []string{"twse", "tpex"} {
		r, e := daily(dates[0], market)
		if e != nil {
			t.Fatal(market, e)
		}
		t.Log(market, len(r.Members), len(r.Errors))
	}
}
