//go:build capacity && windows

package main

import (
	"bufio"
	"encoding/binary"
	"math"
	"os"
	"testing"
)

// Calendar alignment, plus independent checks for the native feature pass.
func TestCapacityColumns(t *testing.T) {
	a := loadSample(t)
	check(t, os.MkdirAll(".cache/fast2", 0700))
	f, e := os.OpenFile(".cache/fast2/columns.bin", os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	check(t, e)
	defer f.Close()
	w := bufio.NewWriter(f)
	write := func(x any) { check(t, binary.Write(w, binary.LittleEndian, x)) }
	write([]byte(digest1))
	for _, s := range a.Stocks {
		dates := make([]uint16, len(s.Days))
		for j, d := range s.Days {
			dates[j] = uint16(d)
		}
		write(dates)
	}
	periods := []int{2, 17, 120, 240}
	write(localPass(a, periods))
	write(marketPass(a, periods))
	for _, p := range []span{{2, 3}, {12, 26}, {90, 120}, {239, 240}} {
		write(batch(a, []span{p}, 0))
	}
	check(t, w.Flush())
	check(t, f.Sync())
}

// Use the very same Go log function in both paths, including flat returns.
func TestCapacityLog(t *testing.T) {
	a := loadSample(t)
	check(t, os.MkdirAll(".cache/fast2", 0700))
	f, e := os.OpenFile(".cache/fast2/logret.bin", os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	check(t, e)
	defer f.Close()
	for _, s := range a.Stocks {
		r := make([]float64, len(s.C))
		for i := 1; i < len(s.C); i++ {
			r[i] = math.Log(s.C[i] / s.C[i-1])
		}
		check(t, binary.Write(f, binary.LittleEndian, r))
	}
	check(t, f.Sync())
}
