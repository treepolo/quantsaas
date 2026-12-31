// Package reversal owns the read-only, training-only evidence for the TW event study.
// Its fixed paths and IDs cannot be replaced with an arbitrary data set by an API client.
package reversal

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const (
	Dir     = "data/contest-training/1/reverse-v1"
	Digest  = "e84e0e615ee20192daefa21577568de15d6982940755dca335128bcf308a48ff"
	Source  = "d6af6055169a925c481b262a68aaafe4078a069c890d37f0a7bf7f9de64dd458"
	Edition = "tw-reverse-1"
	Stocks  = 1707
	Days    = 1478
	Warm    = 250
	Quoted  = 1873975
	AllBars = 2219604
	Columns = 13658139
	Pairs   = 28441
)

var Err = errors.New("反查檔案未完成或版本不符")
var Order = binary.LittleEndian

// Time is an index in the trading calendar, never a quote number. Flags are
// retrospective evidence, except for the two mechanical execution constraints.
type Bar struct {
	Time                   uint16
	Role                   uint8 // trough, peak, pause start
	Fate                   uint8 // pause only. 1 up first, 2 down first, 3 neither, 4 censored
	Flags                  uint32
	O, H, L, C, RawO, RawC float64
}

const (
	NoBuy = 1 << iota
	NoSell
	High
	Uncertain
	NoRally60
	NoFall20
	Continues
)

type Stock struct {
	Symbol             string
	Start, Count, From int
}
type Index struct {
	Version, Parent, Source            string
	Calendar                           []string
	Members                            []Stock
	Roles                              [3]int
	Fates                              [4]int
	Highs, Visits, Observed, Uncertain int
}

func (i Index) Valid() bool {
	if i.Version != Edition || i.Parent != Digest || i.Source != Source || len(i.Calendar) != Days || i.Calendar[0] < "2012-01-01" || i.Calendar[Warm-1] >= "2013-01-01" || i.Calendar[Warm] != "2013-01-02" || i.Calendar[Days-1] != "2017-12-29" || len(i.Members) != Stocks || i.Observed != Quoted || i.Visits != 2485166 || i.Highs != 88420 {
		return false
	}
	for k, d := range i.Calendar {
		if len(d) != 10 || k > 0 && i.Calendar[k-1] >= d {
			return false
		}
	}
	n, q := 0, 0
	for id, m := range i.Members {
		if len(m.Symbol) != 4 || id > 0 && i.Members[id-1].Symbol >= m.Symbol || m.Start < 0 || m.Count <= m.Start || m.Start > Warm || m.Count > Days || m.From != n {
			return false
		}
		n += m.Count
		q += m.Count - m.Start
	}
	return n == AllBars && q == Quoted
}
func Open(dir string) (Index, error) {
	var i Index
	b, e := os.ReadFile(filepath.Join(dir, "index.json"))
	if e != nil || json.Unmarshal(b, &i) != nil || !i.Valid() {
		return i, Err
	}
	return i, nil
}
func ReadAt(f *os.File, offset int64, dest any) error {
	return binary.Read(io.NewSectionReader(f, offset, int64(binary.Size(dest))), Order, dest)
}
func ReadBars(f *os.File, m Stock) ([]Bar, error) {
	if m.Count <= 0 || m.Count > Days || m.Start < 0 || m.Start >= m.Count || m.From < 0 || m.From+m.Count > AllBars {
		return nil, Err
	}
	b := make([]Bar, m.Count)
	if e := ReadAt(f, int64(m.From*binary.Size(Bar{})), b); e != nil {
		return nil, Err
	}
	for j, x := range b {
		if x.Time >= Days || j > 0 && b[j-1].Time >= x.Time || (j < m.Start) != (x.Time < Warm) || x.C <= 0 || x.Role > 7 || x.Fate > 4 {
			return nil, Err
		}
	}
	return b, nil
}
func Executable(b []Bar, t, side int) int {
	block := uint32(NoBuy)
	if side != 0 {
		block = NoSell
	}
	for k := t + 1; k < len(b); k++ {
		if b[k].Flags&block == 0 {
			return k
		}
	}
	return -1
}
func Adjacent(b []Bar, i int) bool { return i > 0 && i < len(b) && b[i-1].Time+1 == b[i].Time }
func FlagFuture(b []Bar, at int) (uint8, uint32) {
	var flags uint32
	var fate uint8
	end := min(at+60, len(b)-1)
	noRise, noFall := true, true
	for j := at + 1; j <= end; j++ {
		if !Adjacent(b, j) {
			break
		}
		p := b[j].C / b[at].C
		if p >= 1.2*(1-1e-12) {
			noRise = false
		}
		if j <= at+20 {
			if p <= .95*(1+1e-12) {
				noFall = false
			}
			if p >= 1.05*(1-1e-12) {
				flags |= Continues
			}
			if fate == 0 {
				if p >= 1.1*(1-1e-12) {
					fate = 1
				} else if p <= .9*(1+1e-12) {
					fate = 2
				}
			}
			if j == at+20 {
				if noFall {
					flags |= NoFall20
				}
				if fate == 0 {
					fate = 3
				}
			}
		}
		if j == at+60 && noRise {
			flags |= NoRally60
		}
	}
	if fate == 0 {
		fate = 4
	}
	return fate, flags
}
