package main

import "testing"

func TestRetryDate(t *testing.T) {
	for m, want := range map[string]bool{"2020-12-09 twse 下載或封存失敗": true, "2021-01-01 twse 下載或封存失敗": false, "2015-12 交易日曆缺漏": false, "2018-09-28 ../ 下載或封存失敗": false} {
		if _, _, ok := retryDate(m); ok != want {
			t.Fatal(m)
		}
	}
}
