//go:build !windows

package api

import "log"

func watchResearch(id uint) func(string, int, int) {
	return func(status string, done, failures int) {
		log.Printf("研究 #%d %s 已算 %d 組，計算失敗 %d 筆", id, status, done, failures)
	}
}
