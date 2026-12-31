package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Only revisit failed daily reports. Never infer missing trading days from
// filenames. A month with a missing calendar requires the full calendar check.
func refill() error {
	lock, e := os.OpenFile(root+"/running", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	lock.Close()
	defer os.Remove(root + "/running")
	b, e := os.ReadFile(root + "/gaps.json")
	if e != nil {
		return e
	}
	var out report
	if e = json.Unmarshal(b, &out); e != nil {
		return e
	}
	if len(out.Years) != 9 || len(out.Missing) < 2 {
		return errors.New("全期匯入未完成")
	}
	for len(out.Missing) > 2 {
		msg := out.Missing[2]
		d, src, ok := retryDate(msg)
		if !ok {
			return errors.New("需另核日曆或報表")
		}
		day, _ := time.Parse(time.DateOnly, d)
		c := out.Years[day.Year()][src]
		if c == nil || c.Missing <= 0 {
			return errors.New("缺日清單不符")
		}
		r, e := daily(d, src)
		if e != nil {
			return e
		}
		files, e := filepath.Glob(filepath.Join(root, "pool", src+"-"+d[:4]+"-??-??.json"))
		if e != nil || len(files) != c.Days+1 {
			return errors.New("年度名冊不符")
		}
		seen := map[string]bool{}
		for _, path := range files {
			var v record
			data, e := os.ReadFile(path)
			if e != nil || json.Unmarshal(data, &v) != nil || v.Market != src || filepath.Base(path) != src+"-"+v.Day+".json" {
				return errors.New("名冊版本錯誤")
			}
			for _, k := range v.Members {
				seen[k] = true
			}
		}
		c.Days++
		c.Missing--
		c.Symbols = len(seen)
		c.Issues += len(r.Errors)
		out.Errors = append(out.Errors, r.Errors...)
		out.Missing = append(out.Missing[:2], out.Missing[3:]...)
		if e = save(root+"/gaps.json", out); e != nil {
			return e
		}
	}
	return nil
}
func retryDate(msg string) (string, string, bool) {
	f := strings.Fields(msg)
	if len(f) != 3 || f[2] != "下載或封存失敗" || (f[1] != "twse" && f[1] != "tpex") {
		return "", "", false
	}
	d, e := time.Parse(time.DateOnly, f[0])
	return f[0], f[1], e == nil && d.Year() >= 2012 && d.Year() <= 2020
}
