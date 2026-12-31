//go:build capacity && windows

package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"testing"
)

const (
	fullDir   = ".cache/fast2/full/"
	pairBytes = 6*73*48 + 239*73*40
)

type signalRecord struct {
	Positive, HistPositive       uint32
	Low, High, HistLow, HistHigh float64
}
type powerRecord struct{ Sum, Square, HistSum, HistSquare float64 }

// Output order is descending first valid bar k, descending slow period, then ascending fast period.
// All non-coincident triples share their N vector for the same k.
func powerOffset(f, l, g int, pilot bool) (counts, values int64) {
	var at int64
	for k := 478; k >= 3; k-- {
		counts = at
		at += 73 * 4
		for s := min(240, k); s >= max(3, k+2-240); s-- {
			a := k + 2 - s
			if pilot && !slices.Contains([]int{2, 3, 9, 47, 116, 173, 239, 240, 23}, a) {
				continue
			}
			if a == s {
				continue
			}
			if s == l && a == g {
				j := f - 2
				if g < f {
					j--
				}
				return counts, at + int64(j)*73*32
			}
			width := s - 2
			if a < s {
				width--
			}
			at += int64(width) * 73 * 32
		}
	}
	return -1, at
}
func readAt(t *testing.T, in *os.File, offset int64, dest any) {
	t.Helper()
	check(t, binary.Read(io.NewSectionReader(in, offset, int64(binary.Size(dest))), binary.LittleEndian, dest))
}
func readMACD(t *testing.T, f, l, g int) (sig, hist summary) {
	t.Helper()
	if f < 2 || l <= f || l > 240 || g < 2 || g > 240 {
		t.Fatal("bad period")
	}
	index := (l-2)*(l-3)/2 + f - 2
	edges, e := os.Open(fmt.Sprintf("%sedges%d.bin", fullDir, index/512))
	check(t, e)
	defer edges.Close()
	base := int64(index%512) * pairBytes
	if f == g || l == g {
		col := 2
		if l == g {
			col = 4
		}
		readAt(t, edges, base+int64(col)*73*48, &sig)
		readAt(t, edges, base+int64(col+1)*73*48, &hist)
		return
	}
	var rows [73]signalRecord
	readAt(t, edges, base+int64(6*73*48+(g-2)*73*40), &rows)
	sums, e := os.Open(fullDir + "moments.bin")
	check(t, e)
	defer sums.Close()
	var n [73]uint32
	var values [73]powerRecord
	countAt, sumAt := powerOffset(f, l, g, false)
	readAt(t, sums, countAt, &n)
	readAt(t, sums, sumAt, &values)
	for i, r := range rows {
		v := values[i]
		sig[i] = moment{int64(n[i]), int64(r.Positive), v.Sum, v.Square, r.Low, r.High}
		hist[i] = moment{int64(n[i]), int64(r.HistPositive), v.HistSum, v.HistSquare, r.HistLow, r.HistHigh}
	}
	return
}

func TestCapacityRead(t *testing.T) {
	a := loadSample(t)
	size := func(name string, want int64) {
		f, e := os.Stat(name)
		check(t, e)
		if f.Size() != want {
			t.Fatalf("size mismatch %s", name)
		}
	}
	size(".cache/fast2/allcols.bin", 6459*73*48)
	for i := 0; i < 28441; i += 512 {
		size(fmt.Sprintf("%sedges%d.bin", fullDir, i/512), int64(min(28441-i, 512))*pairBytes)
	}
	_, last := powerOffset(0, 0, 0, false)
	if last != 15745986704 {
		t.Fatal("triple coverage")
	}
	size(fullDir+"moments.bin", last)
	var worst float64
	compare := func(x, y summary) {
		for i, m := range x {
			ref := y[i]
			if m.N != ref.N || m.Positive != ref.Positive || m.Low != ref.Low || m.High != ref.High {
				t.Fatalf("count/extrema mismatch at %d", i)
			}
			delta := math.Max(math.Abs(m.Sum-ref.Sum)/math.Max(1, math.Sqrt(float64(ref.N)*ref.Square)), math.Abs(m.Square-ref.Square)/math.Max(1, ref.Square))
			if !(delta <= 1e-10) {
				t.Fatalf("sum/square mismatch at %d, normalized error %g", i, delta)
			}
			worst = max(worst, delta)
		}
	}
	cases := [][3]int{{2, 3, 2}, {2, 3, 3}, {2, 3, 4}, {2, 3, 240}, {2, 4, 3}, {12, 26, 9}, {9, 35, 35}, {32, 34, 33}, {4, 120, 121}, {111, 112, 110}, {132, 133, 2}, {2, 240, 239}, {238, 239, 240}, {238, 240, 239}, {239, 240, 2}, {239, 240, 238}, {239, 240, 239}, {239, 240, 240}}
	for _, p := range cases {
		sig, hist := readMACD(t, p[0], p[1], p[2])
		directSig, directHist := referenceMACD(a, p[0], p[1], p[2])
		compare(sig, directSig)
		compare(hist, directHist)
	}
	t.Logf("6860740 combinations, 13658139 columns, %d MACD spot checks, normalized error %.3g", len(cases), worst)
}

// Validate the storage layout before a full run, particularly adjacent long periods.
func TestCapacityPilot(t *testing.T) {
	a := loadSample(t)
	in, e := os.Open(".cache/fast2/pilot/moments.bin")
	check(t, e)
	defer in.Close()
	var worst float64
	for _, p := range [][3]int{{2, 3, 9}, {2, 4, 3}, {12, 26, 9}, {114, 115, 116}, {238, 239, 240}, {238, 240, 239}, {239, 240, 2}, {239, 240, 3}, {2, 240, 239}} {
		f, l, g := p[0], p[1], p[2]
		countAt, sumAt := powerOffset(f, l, g, true)
		var n [73]uint32
		var values [73]powerRecord
		readAt(t, in, countAt, &n)
		readAt(t, in, sumAt, &values)
		sig, hist := referenceMACD(a, f, l, g)
		for j, m := range values {
			for u, r := range []moment{sig[j], hist[j]} {
				x, y := m.Sum, m.Square
				if u == 1 {
					x, y = m.HistSum, m.HistSquare
				}
				delta := math.Max(math.Abs(x-r.Sum)/math.Max(1, math.Sqrt(float64(r.N)*r.Square)), math.Abs(y-r.Square)/math.Max(1, r.Square))
				if r.N != int64(n[j]) || !(delta <= 1e-10) {
					t.Fatalf("pilot mismatch %v role=%d output=%d delta=%g", p, j, u, delta)
				}
				worst = max(worst, delta)
			}
		}
	}
	t.Logf("pilot near-pole normalized error %.3g", worst)
}
