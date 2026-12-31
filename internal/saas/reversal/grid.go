package reversal

import (
	"fmt"
	"math"
	"quantsaas/internal/universe"
)

const (
	Single    = 6459
	Width     = 480
	Chunk     = 512
	Families  = 37
	Cells     = Columns * 73
	PairBytes = 718904
	BothBytes = 416
)

var Names = [Families]string{
	"收盤位置", "實體", "上影線", "下影線", "跳空", "上漲家數比",
	"SMA", "EMA", "ROC", "RSI", "ATR", "區間最高價", "區間最低價", "區間位置", "效率比", "年化波動", "下行波動",
	"SMA 斜率", "EMA 斜率", "SMA 乖離", "EMA 乖離", "上漲日占比", "收盤標準差", "布林帶寬", "距前高", "距前低", "收盤回撤", "收盤百分位",
	"站上均線比", "創新高比", "漲幅排名", "相對市場動能", "排名變化", "SMA 雙線差", "DIF", "MACD 訊號線", "MACD 柱體",
}

type Feature struct {
	Column, Family int
	Name, State    string
	N, F, L, G     int
}

func Rule(k int) string {
	switch k {
	case 0, 5, 13, 14, 21, 27, 28, 30:
		return "高於 50%"
	case 9:
		return "高於 50"
	case 6, 7:
		return "收盤高於均線"
	case 26:
		return "收盤等於區間最高收盤"
	case 2, 3, 10, 11, 12, 15, 16, 22, 23, 29:
		return "高於上次數值"
	default:
		return "大於零"
	}
}
func At(f, l int) int { return (l-2)*(l-3)/2 + f - 2 }
func ID(k, n, f, l, g int) int {
	switch {
	case k < 0 || k >= Families:
		return -1
	case k < 6:
		return k
	case k < 33:
		if n < 2 || n > 240 {
			return -1
		}
		return k + (n-2)*27
	default:
		if f < 2 || l > 240 || f >= l {
			return -1
		}
		x := Single + At(f, l)*Width + k - 33
		if k > 34 {
			if g < 2 || g > 240 {
				return -1
			}
			x += 2 * (g - 2)
		}
		return x
	}
}
func Describe(id int) Feature {
	x := Feature{Column: id, Family: -1}
	if id < 0 || id >= Columns {
		return x
	}
	switch {
	case id < 6:
		x.Family = id
	case id < Single:
		x.Family = 6 + (id-6)%27
		x.N = 2 + (id-6)/27
	default:
		p, b := (id-Single)/Width, (id-Single)%Width
		x.L = 3 + int((math.Sqrt(float64(8*p+1))-1)/2)
		x.F = 2 + p - At(2, x.L)
		if b < 2 {
			x.Family = 33 + b
		} else {
			x.Family = 35 + b%2
			x.G = 2 + (b-2)/2
		}
	}
	x.Name = Names[x.Family]
	x.State = Rule(x.Family)
	return x
}
func (x Feature) Nearby() []int {
	out := []int{}
	for _, step := range []int{-1, 1} {
		for _, id := range []int{ID(x.Family, x.N+step, x.F, x.L, x.G), ID(x.Family, x.N, x.F+step, x.L, x.G), ID(x.Family, x.N, x.F, x.L+step, x.G), ID(x.Family, x.N, x.F, x.L, x.G+step)} {
			if id >= 0 && id != x.Column {
				out = append(out, id)
			}
		}
	}
	return out
}

type Moment struct {
	N, Positive            int64
	Sum, Square, Low, High float64
}
type Table [73]Moment
type Edge struct {
	Positive, HistPositive       uint32
	Low, High, HistLow, HistHigh float64
}
type Power struct{ Sum, Square, HistSum, HistSquare float64 }
type Probe struct {
	Total, Known, Full5    uint32
	Hit, Same, Late, Early [3]uint32
	Fate                   [4]uint32
	Stocks                 [3]uint32
	Years                  [5][3]uint32
	Expected               [3]float32
	Best, Miss             [3]uint32    `json:"-"`
	More                   [3][2]uint32 `json:"-"`
}
type Both [2]Probe

func (q Probe) Valid() bool {
	if q.Total > Quoted || q.Known > q.Total || q.Full5 > q.Known || q.Fate[0]+q.Fate[1]+q.Fate[2]+q.Fate[3] != q.Hit[2] {
		return false
	}
	for r := 0; r < 3; r++ {
		var n uint32
		for _, y := range q.Years {
			n += y[r]
		}
		if n != q.Hit[r] || n > q.Known || q.Stocks[r] > min(Stocks, n) || q.Early[r] > q.Full5 || q.Late[r] > q.Total || q.Same[r] > q.Total || !(q.Expected[r] >= 0 && q.Expected[r] <= float32(q.Known)+1) || q.Best[r] < q.More[r][0] || q.More[r][0] < q.More[r][1] || q.Miss[r] > AllBars {
			return false
		}
	}
	return true
}

func PairFile(index int) string   { return fmt.Sprintf("edges%d.bin", index/Chunk) }
func SignalFile(index int) string { return fmt.Sprintf("cross%d.bin", index/Chunk) }
func PowerOffset(f, l, g int) (n, data int64) {
	for k := 478; k >= 3; k-- {
		n = data
		data += 73 * 4
		for s := min(240, k); s >= max(3, k+2-240); s-- {
			a := k + 2 - s
			if a == s {
				continue
			}
			if s == l && a == g {
				j := f - 2
				if g < f {
					j--
				}
				return n, data + int64(j)*73*32
			}
			width := s - 2
			if a < s {
				width--
			}
			data += int64(width) * 73 * 32
		}
	}
	return -1, data
}

// A read never accepts a path from an HTTP client.
type Reader func(file string, at int64, dest any) error

func (read Reader) Signals(id int) (Both, error) {
	var q Both
	if id < 0 || id >= Columns {
		return q, Err
	}
	path, idx := "singles.bin", id
	if id >= Single {
		path = SignalFile((id - Single) / Width)
		idx = (id - Single) % (Width * Chunk)
	}
	if e := read(path, int64(idx)*BothBytes, &q); e != nil || !q[0].Valid() || !q[1].Valid() {
		return q, Err
	}
	return q, nil
}
func (read Reader) Profile(id int) (Table, error) {
	var m Table
	x := Describe(id)
	if x.Family < 0 {
		return m, Err
	}
	if id < Single {
		return loadTable(read, "allcols.bin", int64(id)*73*48)
	}
	pair := (id - Single) / Width
	file := PairFile(pair)
	base := int64(pair%Chunk) * PairBytes
	if x.G == 0 {
		return loadTable(read, file, base+int64(x.Family-33)*73*48)
	}
	if x.G == x.F || x.G == x.L {
		col := 2 + x.Family - 35
		if x.G == x.L {
			col += 2
		}
		return loadTable(read, file, base+int64(col)*73*48)
	}
	var edge [73]Edge
	var n [73]uint32
	var p [73]Power
	countAt, valueAt := PowerOffset(x.F, x.L, x.G)
	if read(file, base+int64(6*73*48+(x.G-2)*73*40), &edge) != nil || read("moments.bin", countAt, &n) != nil || read("moments.bin", valueAt, &p) != nil {
		return m, Err
	}
	for k, v := range edge {
		w := p[k]
		if x.Family == 35 {
			m[k] = Moment{int64(n[k]), int64(v.Positive), w.Sum, w.Square, v.Low, v.High}
		} else {
			m[k] = Moment{int64(n[k]), int64(v.HistPositive), w.HistSum, w.HistSquare, v.HistLow, v.HistHigh}
		}
	}
	return m, nil
}
func loadTable(r Reader, file string, at int64) (Table, error) {
	var x Table
	e := r(file, at, &x)
	return x, e
}

type Point struct {
	Offset                        int
	N, Positive                   int64
	Mean, SD, Low, High, Other, Z float64
}

func (m Moment) Point(ref Moment, offset int) Point {
	n := float64(m.N)
	avg := m.Sum / n
	p := Point{offset, m.N, m.Positive, avg, math.Sqrt(max(0, m.Square/n-avg*avg)), m.Low, m.High, 0, 0}
	if ref.N > m.N {
		p.Other = (ref.Sum - m.Sum) / float64(ref.N-m.N)
		v := ref.Square/float64(ref.N) - math.Pow(ref.Sum/float64(ref.N), 2)
		if v > 0 {
			p.Z = (p.Mean - p.Other) / math.Sqrt(v)
		}
	}
	return p
}
func (src Table) Series(role int) (out [24]Point) {
	for j, offset := range universe.TrainingGrid().Offsets {
		out[j] = src[role*24+j].Point(src[72], offset)
	}
	return
}
