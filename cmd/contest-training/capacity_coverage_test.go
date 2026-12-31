//go:build capacity && windows

package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"os"
	"testing"
)

// Independently count the bars and role memberships surviving each possible
// warm-up. There is no dependence on the native data layout here.
type census [479][73]uint32

func countPositions(a sample) (c census) {
	for _, s := range a.Stocks {
		for day := s.Start; day < len(s.C); day++ {
			c[min(day, 478)][72]++
		}
		for _, r := range s.Refs {
			for mask := r.Roles; mask != 0; mask &= mask - 1 {
				c[min(r.Bar, 478)][24*bits.TrailingZeros8(mask)+int(r.Offset)]++
			}
		}
	}
	for k := 477; k >= 0; k-- {
		for b := range c[k] {
			c[k][b] += c[k+1][b]
		}
	}
	return
}

func (c *census) checkColumn(t *testing.T, m summary, k int) {
	t.Helper()
	for b, x := range m {
		if x.N != int64(c[k][b]) || x.N <= 0 || x.Positive < 0 || x.Positive > x.N ||
			(x.Positive > 0) != (x.High > 0) || (x.Positive == x.N) != (x.Low > 0) ||
			!(x.Low <= x.High && x.Square >= 0) || math.IsNaN(x.Sum+x.Square+x.Low+x.High) || math.IsInf(x.Sum+x.Square+x.Low+x.High, 0) {
			t.Fatalf("invalid count, sign or range at warm-up=%d bucket=%d", k, b)
		}
		n := float64(x.N)
		if x.Sum*x.Sum > n*x.Square+1e-10*max(1, n*x.Square) || max(x.Low*x.Low, x.High*x.High) > x.Square+1e-10*max(1, x.Square) {
			t.Fatalf("inconsistent square at warm-up=%d bucket=%d", k, b)
		}
	}
}

func TestCapacityCoverage(t *testing.T) {
	c := countPositions(loadSample(t))
	for _, name := range []string{".cache/fast2/allcols.bin", fullDir + "moments.bin"} {
		info, err := os.Stat(name)
		check(t, err)
		want := int64(15745986704)
		if name == ".cache/fast2/allcols.bin" {
			want = 6459 * 73 * 48
		}
		if info.Size() != want {
			t.Fatalf("wrong size for %s", name)
		}
	}
	if c[0][72] != 1873975 {
		t.Fatal("control coverage")
	}
	var visits int
	for _, v := range c[0][:72] {
		visits += int(v)
	}
	if visits != 2485166 {
		t.Fatal("role coverage")
	}

	columns, e := os.Open(".cache/fast2/allcols.bin")
	check(t, e)
	defer columns.Close()
	r := bufio.NewReaderSize(columns, 1<<17)
	inspect := func(k int) {
		var m summary
		check(t, binary.Read(r, binary.LittleEndian, &m))
		c.checkColumn(t, m, k)
	}
	for _, k := range []int{0, 0, 0, 0, 1, 0} {
		inspect(k)
	}
	for p := 2; p <= 240; p++ {
		for j := 0; j < 27; j++ {
			k := p - 1
			switch j {
			case 2, 3, 8, 9, 10, 11, 12, 15, 18, 19, 24, 25:
				k = p
			case 22, 23:
				k = 0
			case 26:
				k = p + 1
			}
			inspect(k)
		}
	}

	// Check both ends of each disk chunk, including the final short chunk.
	var triples [479]int64
	pairs, near := 0, 0
	for l := 3; l <= 240; l++ {
		for f := 2; f < l; f++ {
			for g := 2; g <= 240; g++ {
				if g == f || g == l {
					continue
				}
				triples[l+g-2]++
				if max(g, l)-min(g, f) <= 16 {
					near++
				}
			}
			i := pairs
			pairs++
			if i%512 != 0 && i%512 != 511 && i != 28440 {
				continue
			}
			file, err := os.Open(fmt.Sprintf("%sedges%d.bin", fullDir, i/512))
			check(t, err)
			info, err := file.Stat()
			check(t, err)
			if info.Size() != int64(min(512, 28441-i/512*512))*pairBytes {
				t.Fatalf("incomplete chunk %d", i/512)
			}
			var records [6]summary
			readAt(t, file, int64(i%512)*pairBytes, &records)
			check(t, file.Close())
			for j, k := range []int{l - 1, l - 1, l + f - 2, l + f - 2, l + l - 2, l + l - 2} {
				c.checkColumn(t, records[j], k)
			}
		}
	}

	powers, e := os.Open(fullDir + "moments.bin")
	check(t, e)
	defer powers.Close()
	var offset, num int64
	for k := 478; k >= 3; k-- {
		var got [73]uint32
		readAt(t, powers, offset, &got)
		if got != c[k] {
			t.Fatalf("incorrect warm-up coverage at %d", k)
		}
		num += triples[k]
		offset += 73*4 + triples[k]*73*32
	}
	if pairs != 28441 || num != 6740517 || near != 81960 || offset != 15745986704 {
		t.Fatal("incomplete parameter space")
	}
	t.Logf("verified 6459 feature columns, 56 chunk boundaries, %d warm-up counts, %d regular and %d coincident triples", 476*73, num, 2*pairs)
}
