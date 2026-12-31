//go:build capacity && windows

package main

import (
	"bufio"
	"encoding/binary"
	"math/bits"
	"os"
	"testing"
)

// Export only job #1's validated training tape and reference moments for the
// native capacity harness. No quote, feature or outcome is printed.
func TestCapacityTape(t *testing.T) {
	a := loadSample(t)
	check(t, os.MkdirAll(".cache/fast2", 0700))
	f, e := os.OpenFile(".cache/fast2/tape.bin", os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	check(t, e)
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<18)
	write := func(x any) { check(t, binary.Write(w, binary.LittleEndian, x)) }
	write([]byte(digest1))
	write(int32(len(a.Stocks)))
	for _, s := range a.Stocks {
		write(int32(len(s.C)))
		write(int32(s.Start))
		for _, v := range [][]float64{s.C, s.O, s.H, s.L} {
			write(v)
		}
		var buckets [72][]uint16
		for _, r := range s.Refs {
			for b := r.Roles; b != 0; b &= b - 1 {
				j := 24*bits.TrailingZeros8(b) + int(r.Offset)
				buckets[j] = append(buckets[j], uint16(r.Bar))
			}
		}
		for _, bucket := range buckets {
			write(int32(len(bucket)))
			write(bucket)
		}
	}
	// Both very short / long periods and equal fast/signal, slow/signal.
	cases := [][3]int{{2, 3, 2}, {2, 3, 240}, {12, 26, 9}, {2, 26, 26}, {25, 26, 25}, {18, 84, 47}, {108, 159, 173}, {123, 197, 2}, {149, 207, 116}, {2, 240, 239}, {239, 240, 240}, {239, 240, 3}}
	write(int32(len(cases)))
	for _, c := range cases {
		fast, slow, g := c[0], c[1], c[2]
		write([3]int32{int32(fast), int32(slow), int32(g)})
		sig, hist := referenceMACD(a, fast, slow, g)
		write(sig)
		write(hist)
	}
	check(t, w.Flush())
	check(t, f.Sync())
}

// Direct Go recurrence, independent of the native moment decomposition.
func referenceMACD(a sample, fast, slow, g int) (sig, hist summary) {
	var buf [4][1478]float64
	for i := range a.Stocks {
		s := &a.Stocks[i]
		n := len(s.C)
		fi := slow - 1
		if n < fi+g {
			continue
		}
		x, y, d, z := buf[0][:n], buf[1][:n], buf[2][:n], buf[3][:n]
		avg(s.C, x, fast, true)
		avg(s.C, y, slow, true)
		diff(x, y, d, fi)
		avg(d[fi:], z[fi:], g, true)
		diff(d, z, x, fi+g-1)
		sig.collect(s, z, fi+g-1)
		hist.collect(s, x, fi+g-1)
	}
	return sig, hist
}
