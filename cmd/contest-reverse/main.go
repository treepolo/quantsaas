// The command packages training evidence already authorised by the official API.
// No direct access to application tables or credentials on disk.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	train "quantsaas/internal/saas/contesttrain"
	rev "quantsaas/internal/saas/reversal"
	feed "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
	"slices"
	"time"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(b bool, what string) {
	if !b {
		panic(what)
	}
}

var client = http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func get(path string, out any) {
	token := os.Getenv("QUANTSAAS_API_TOKEN")
	require(token != "", "未登入")
	req, e := http.NewRequest("GET", "http://127.0.0.1:8080/api/v1/lab/universe/runs/1"+path, nil)
	check(e)
	req.Header.Set("Authorization", "Bearer "+token)
	res, e := client.Do(req)
	check(e)
	defer res.Body.Close()
	require(res.StatusCode == 200, fmt.Sprint("查詢工作 #1 ", res.StatusCode))
	check(json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out))
}
func source() train.Index {
	var meta struct {
		Run struct {
			Status, Kind, Digest, Version string
			Done, Total                   int
		}
		Input struct{ Source string }
	}
	get("?input=1", &meta)
	m := meta.Run
	require(m.Kind == "segments" && m.Status == "completed" && m.Version == "universe-6" && m.Digest == rev.Digest && m.Done == rev.Stocks && m.Total == rev.Stocks && meta.Input.Source == rev.Source, "正式工作不符")
	src, e := train.Open(train.Root, train.ArchiveOwner, rev.Source)
	check(e)
	require(len(src.Members) == rev.Stocks && len(src.Calendar) == rev.Days && src.Calendar[rev.Warm-1] < train.Start && src.Calendar[rev.Warm] >= train.Start && src.Calendar[rev.Days-1] <= train.End, "封存範圍不符")
	return src
}

type detail struct {
	Symbol, Source, Edition string
	Calendar                []string
	Grid                    u.SegmentGrid
	train.Series
	u.SegmentEvidence
}

func evidence(i int, src train.Index) detail {
	var r struct {
		Rows []struct {
			Candidate int
			Status    string
			Detail    []detail
		}
	}
	get(fmt.Sprintf("/results?offset=%d&limit=1&detail=1", i), &r)
	require(len(r.Rows) == 1 && r.Rows[0].Candidate == i && r.Rows[0].Status == "valid" && len(r.Rows[0].Detail) == 1, fmt.Sprintf("原結果 %d", i))
	x := r.Rows[0].Detail[0]
	require(x.Source == rev.Source && x.Symbol == src.Members[i].Symbol && x.Edition == train.Edition && slices.Equal(x.Calendar, src.Calendar[rev.Warm:]) && slices.Equal(x.Grid.Offsets, u.TrainingGrid().Offsets) && len(x.Close) == rev.Days-rev.Warm, "事件資料不符")
	return x
}
func bars(src train.Index, id int, d detail) ([]rev.Bar, int) {
	s, e := train.Load(train.Root, train.ArchiveOwner, src.Members[id])
	check(e)
	ser, e := train.Path(src.Calendar, s)
	check(e)
	require(slices.Equal(ser.Close, d.Close) && ser.Status == d.Status, "價格不符")
	var ord [rev.Days]int
	var obs []rev.Bar
	warm, a := 0, 0
	prev, scale, prior := "", 1., 0.
	for _, x := range s.Bars {
		if x.C == 0 {
			continue
		}
		day := src.Calendar[x.I]
		upper, lower := feed.Limits(day, prior, false)
		for a < len(s.Events) && s.Events[a].Day <= day {
			ev := s.Events[a]
			a++
			if prev == "" && ev.Day != day {
				continue
			}
			act := feed.Corporate{Events: []feed.Distribution{ev.Distribution}}
			split, div, _ := act.At(prev, day, "")
			scale = (u.Price{Close: x.C, Split: split, Dividend: div, SignalFactor: ev.SignalFactor}).SignalScale(scale)
			upper, lower = feed.Limits(day, ev.Reference, false)
			if ev.Upper > 0 {
				upper = ev.Upper
			}
			if ev.Lower > 0 {
				lower = ev.Lower
			}
		}
		item := rev.Bar{Time: uint16(x.I), O: x.O * scale, H: x.H * scale, L: x.L * scale, C: x.C * scale, RawO: x.O, RawC: x.C}
		if x.I < rev.Warm {
			warm++
		} else {
			require(item.C == d.Close[x.I-rev.Warm], "還原不符")
		}
		if x.Volume < 10 || upper > 0 && x.L >= upper {
			item.Flags |= rev.NoBuy
		}
		if x.Volume < 10 || lower > 0 && x.H <= lower {
			item.Flags |= rev.NoSell
		}
		if upper == 0 || lower == 0 || x.H > upper+1e-6 || x.L < lower-1e-6 {
			item.Flags |= rev.Uncertain
		}
		obs = append(obs, item)
		ord[x.I] = len(obs)
		prev, prior = day, x.C
	}
	bar := func(k int) *rev.Bar { return &obs[ord[rev.Warm+k]-1] }
	for _, v := range d.Rallies {
		bar(v.Start).Role |= 1
		bar(v.Peak).Role |= 2
	}
	for _, v := range d.Pauses {
		bar(v.First).Role |= 4
	}
	for _, v := range d.Highs {
		bar(v.At).Flags |= rev.High
	}
	for t := warm; t < len(obs); t++ {
		fate, f := rev.FlagFuture(obs, t)
		obs[t].Flags |= f
		if obs[t].Role&4 != 0 {
			obs[t].Fate = fate
		}
	}
	return obs, warm
}

type tape struct{ prices, columns, logs *bufio.Reader }

func read(r io.Reader, v any) { check(binary.Read(r, rev.Order, v)) }
func verify(in tape, b []rev.Bar, start int) int {
	var n, k int32
	read(in.prices, &n)
	read(in.prices, &k)
	require(int(n) == len(b) && int(k) == start, "筆數")
	vals := make([]float64, n)
	for h := 0; h < 4; h++ {
		read(in.prices, vals)
		for j, x := range b {
			require(vals[j] == [4]float64{x.C, x.O, x.H, x.L}[h], "摘要行情不同")
		}
	}
	days := make([]uint16, n)
	read(in.columns, days)
	read(in.logs, vals)
	var pos [rev.Days]int
	for j, x := range b {
		require(x.Time == days[j] && (j == 0 || math.Abs(math.Log(x.C/b[j-1].C)-vals[j]) <= 1e-15), "日期或對數變動不同")
		pos[x.Time] = j + 1
	}
	count := 0
	for role := 0; role < 3; role++ {
		for _, off := range u.TrainingGrid().Offsets {
			var size int32
			read(in.prices, &size)
			require(size >= 0 && size <= n, "事件筆數")
			items := make([]uint16, size)
			read(in.prices, items)
			l := 0
			for _, x := range b[start:] {
				t := int(x.Time) + off
				if x.Role&(1<<role) == 0 || t < rev.Warm || t >= rev.Days || pos[t] == 0 {
					continue
				}
				require(l < len(items) && int(items[l]) == pos[t]-1, "角色或位置不同")
				count++
				l++
			}
			require(l == len(items), "缺少角色")
		}
	}
	return count
}

type key struct {
	Err float64
	At  uint32
}

func save(file string, write func(io.Writer)) {
	target := filepath.Join(rev.Dir, file)
	_, e := os.Stat(target)
	require(os.IsNotExist(e), "拒絕覆寫 "+file)
	f, e := os.OpenFile(target+".partial", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	check(e)
	w := bufio.NewWriterSize(f, 1<<20)
	write(w)
	check(w.Flush())
	check(f.Sync())
	check(f.Close())
	check(os.Rename(target+".partial", target))
}
func saveJSON(name string, x any) {
	save(name, func(w io.Writer) { check(json.NewEncoder(w).Encode(x)) })
}
func openTape() tape {
	open := func(name string) *bufio.Reader {
		f, e := os.Open(".cache/fast2/" + name + ".bin")
		check(e)
		r := bufio.NewReaderSize(f, 1<<18)
		if name != "logret" {
			var id [64]byte
			read(r, &id)
			require(string(id[:]) == rev.Digest, "工作指紋")
		}
		return r
	}
	in := tape{open("tape"), open("columns"), open("logret")}
	var num int32
	read(in.prices, &num)
	require(num == rev.Stocks, "股票數")
	return in
}
func prepare(pilot bool) {
	src := source()
	idx := rev.Index{Version: rev.Edition, Parent: rev.Digest, Source: rev.Source, Calendar: src.Calendar}
	in := openTape()
	var ranks [3][]key
	n := 0
	transfer := func(out io.Writer) {
		for j, m := range src.Members {
			d := evidence(j, src)
			b, warm := bars(src, j, d)
			idx.Visits += verify(in, b, warm)
			idx.Members = append(idx.Members, rev.Stock{Symbol: m.Symbol, Start: warm, Count: len(b), From: n})
			for k := warm; k < len(b); k++ {
				x := b[k]
				idx.Observed++
				if x.Flags&rev.High != 0 {
					idx.Highs++
				}
				if x.Flags&rev.Uncertain != 0 {
					idx.Uncertain++
				}
				if x.Fate != 0 {
					idx.Fates[x.Fate-1]++
				}
				for r := 0; r < 3; r++ {
					if x.Role&(1<<r) == 0 {
						continue
					}
					idx.Roles[r]++
					if k <= warm || !rev.Adjacent(b, k) || rev.Executable(b, k-1, r) != k || x.Flags&rev.Uncertain != 0 {
						continue
					}
					// Rank clean next-day fills by distance to the corresponding anchor close.
					ranks[r] = append(ranks[r], key{math.Abs(x.O/x.C - 1), uint32(n + k - 1)})
				}
			}
			n += len(b)
			check(binary.Write(out, rev.Order, b))
			if pilot && j == 2 {
				return
			}
		}
		require(idx.Valid(), "不完整的工作")
	}
	if pilot {
		transfer(io.Discard)
		fmt.Printf("first three %.0f observed %d visits OK\n", float64(idx.Observed), idx.Visits)
		return
	}
	check(os.MkdirAll(rev.Dir, 0700))
	save("bars.bin", transfer)
	var lookup [3][]uint32
	for r := range ranks {
		slices.SortStableFunc(ranks[r], func(a, b key) int {
			if a.Err > b.Err {
				return -1
			}
			if a.Err < b.Err {
				return 1
			}
			return int(b.At) - int(a.At)
		})
		lookup[r] = append(lookup[r], 0)
		for _, x := range ranks[r] {
			lookup[r] = append(lookup[r], x.At)
		}
	}
	save("labels.bin", func(w io.Writer) {
		check(binary.Write(w, rev.Order, []byte(rev.Digest)))
		for _, date := range src.Calendar {
			check(binary.Write(w, rev.Order, uint8(date[3]-'2')))
		}
		for _, v := range lookup {
			check(binary.Write(w, rev.Order, uint32(len(v))))
			check(binary.Write(w, rev.Order, v))
		}
	})
	saveJSON("index.json", idx)
	fmt.Printf("stocks=%d bars=%d visits=%d roles=%v fates=%v flagged=%d\n", len(idx.Members), n, idx.Visits, idx.Roles, idx.Fates, idx.Uncertain)
}
func main() {
	finish := protect()
	defer finish()
	require(len(os.Args) == 2, "指定作業")
	switch os.Args[1] {
	case "relations-pilot":
		relations(true)
	case "relations":
		relations(false)
	case "audit-windows":
		auditWindows()
	case "check-single":
		replay(true)
	case "check-pairs":
		replay(false)
	case "counts-pilot":
		counts(true)
	case "counts":
		counts(false)
	case "seal":
		seal()
	case "shapes-pilot":
		runProfiles(true)
	case "shapes":
		runProfiles(false)
	case "prepare":
		prepare(false)
	case "pilot":
		prepare(true)
	default:
		panic("未識別的反查作業")
	}
}
