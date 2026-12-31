package contesttrain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	feed "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
)

func annualActions(root string) (map[string][]feed.TrainingAction, int, error) {
	bySymbol := make(map[string][]feed.TrainingAction)
	count := 0
	for year := 2012; year <= 2017; year++ {
		for _, src := range []string{"TWT49U", "TWTAUU", "exDailyQ", "revivt"} {
			if src == "revivt" && year == 2012 {
				continue
			}
			file := fmt.Sprintf("%s-%d.json", src, year)
			b, e := os.ReadFile(filepath.Join(root, "actions", file))
			var rows []feed.TrainingAction
			if e != nil || json.Unmarshal(b, &rows) != nil || len(rows) == 0 {
				return nil, 0, fmt.Errorf("年度明細尚未齊備 %s", file)
			}
			for _, v := range rows {
				if !validID(v.Symbol) || v.Official != src || !strings.HasPrefix(v.Day, strconv.Itoa(year)) || !validEvent(v) {
					return nil, 0, fmt.Errorf("權息未確認 %s %s %s", file, v.Symbol, v.Day)
				}
				bySymbol[v.Symbol] = append(bySymbol[v.Symbol], v)
			}
			count++
		}
	}
	return bySymbol, count, nil
}

// A TWTAUU reopening can have several filings. It is one reduction only
// when the day, reference, price limits, free shares and cash all agree.
// A secondary rights disclosure is retained for the no-subscription policy.
func combineFilings(list []feed.TrainingAction) ([]feed.TrainingAction, error) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Day < list[j].Day })
	out := list[:0]
	for _, a := range list {
		if len(out) == 0 || out[len(out)-1].Day != a.Day {
			out = append(out, a)
			continue
		}
		x := &out[len(out)-1]
		b, c := *x, a
		b.PaidIssue, c.PaidIssue = false, false
		b.SignalFactor, c.SignalFactor = 0, 0
		if b.Official != "TWTAUU" || b != c {
			return nil, fmt.Errorf("同日權息不一致 %s %s", a.Symbol, a.Day)
		}
		if a.PaidIssue {
			*x = a
		}
	}
	return out, nil
}

func validEvent(v feed.TrainingAction) bool {
	_, e := time.Parse(time.DateOnly, v.Day)
	return e == nil && v.Day >= Warm && v.Day <= End && !v.Incomplete && v.Dividend >= 0 && v.Split >= 0 &&
		(v.Dividend > 0 || v.Split > 0 || v.PaidIssue) && ((v.PaidIssue && v.SignalFactor > 0 && v.Reference > 0 && v.Before > 0 && math.Abs(v.SignalFactor*v.Reference-v.Before) < 1e-6) || (!v.PaidIssue && v.SignalFactor == 0))
}

// Seal only publishes a new index after every required annual table and
// every action in it are accounted for. The raw archive is never modified.
func Seal(root string) (string, Index, error) {
	dir := account(root, ArchiveOwner)
	var id string
	var idx Index
	b, e := os.ReadFile(filepath.Join(root, "bars.json"))
	if e != nil || json.Unmarshal(b, &id) != nil || read(dir, id, &idx) != nil || idx.Edition != "raw-training-1" || len(idx.Calendar) != 1478 || len(idx.Members) == 0 {
		return "", idx, errors.New("日報索引不符")
	}
	events, n, e := annualActions(root)
	if e != nil {
		return "", idx, e
	}
	idx.Edition, idx.Reports = Edition, n
	idx.Missing = []string{"2012 上櫃減資表未涵蓋，僅暖機"}
	for i, m := range idx.Members {
		s, e := Load(root, ArchiveOwner, m)
		if e != nil {
			return "", idx, e
		}
		s.Events = events[m.Symbol]
		delete(events, m.Symbol)
		nEvents := len(s.Events)
		s.Events, e = combineFilings(s.Events)
		if e != nil {
			return "", idx, e
		}
		idx.DuplicateFilings += nEvents - len(s.Events)
		for _, a := range s.Events {
			idx.Actions++
			if a.PaidIssue {
				idx.PaidIssues++
			}
			if a.Reconciled {
				idx.Reconciled++
			}
		}
		if _, e := Path(idx.Calendar, s); e != nil {
			return "", idx, e
		}
		h, e := store(dir, s)
		if e != nil {
			return "", idx, e
		}
		idx.Members[i].Hash = h
	}
	for _, list := range events {
		idx.OutsidePool += len(list)
	}
	hash, e := store(dir, idx)
	if e == nil {
		_, e = Open(root, ArchiveOwner, hash)
	}
	return hash, idx, e
}

type Flag struct{ Day, Reason string }
type Series struct {
	Close []float64
	// M = absent from daily roster, X = no bar, S / O = listed / OTC.
	Status string
	Flags  []Flag
}

// Path reuses the portfolio signal adjustment, never fills a missing close
// and never labels warm-up sessions. Flags are not selection criteria.
func Path(cal []string, s Stock) (Series, error) {
	start := sort.SearchStrings(cal, Start)
	if start >= len(cal) || len(s.Bars) == 0 || !validID(s.Symbol) {
		return Series{}, errors.New("缺少訓練日曆或名冊")
	}
	for j, v := range s.Events {
		if v.Symbol != s.Symbol || !validEvent(v) || j > 0 && v.Day <= s.Events[j-1].Day {
			return Series{}, fmt.Errorf("權息衝突 %s %s", s.Symbol, v.Day)
		}
	}
	result := Series{Close: make([]float64, len(cal)-start)}
	status := []byte(strings.Repeat("M", len(result.Close)))
	scale := 1.
	prev := -1
	prevDay := ""
	lastPrice := 0.
	a := 0
	for k, b := range s.Bars {
		if b.I < 0 || b.I >= len(cal) || k > 0 && b.I <= s.Bars[k-1].I || b.Market != "twse" && b.Market != "tpex" || b.C < 0 || b.C > 0 && (b.L <= 0 || b.C < b.L || b.C > b.H || b.O < b.L || b.O > b.H) {
			return Series{}, fmt.Errorf("日線次序或價格不符 %s", s.Symbol)
		}
		day := cal[b.I]
		i := b.I - start
		if k > 0 && i >= 0 && b.I > s.Bars[k-1].I+1 {
			from := s.Bars[k-1].I + 1
			result.Flags = append(result.Flags, Flag{day, fmt.Sprintf("重回日報名冊，%s 至 %s 未列入（%d 個交易日）", cal[from], cal[b.I-1], b.I-from)})
		}
		if b.C == 0 {
			if i >= 0 {
				status[i] = 'X'
			}
			continue
		}
		first := a
		for a < len(s.Events) && s.Events[a].Day <= day {
			a++
		}
		for j := first; j < a; j++ {
			v := s.Events[j]
			if prev < 0 && v.Day != day {
				continue
			}
			act := feed.Corporate{Events: []feed.Distribution{v.Distribution}}
			split, dividend, _ := act.At(prevDay, day, "")
			scale = (u.Price{Close: b.C, Split: split, Dividend: dividend, SignalFactor: v.SignalFactor}).SignalScale(scale)
			if i >= 0 && !v.PaidIssue && v.Reference > 0 && v.Before > 0 {
				ratio := v.Split
				if ratio == 0 {
					ratio = 1
				}
				expected := (v.Before - v.Dividend) / ratio
				if math.Abs(expected-v.Reference) > .01 && !v.Reconciled {
					result.Flags = append(result.Flags, Flag{day, "明細與參考價差逾一分"})
				}
			}
			if i >= 0 && v.Day != day {
				result.Flags = append(result.Flags, Flag{day, "權息移至恢復報價日"})
			}
		}
		if i >= 0 {
			if b.Market == "twse" {
				status[i] = 'S'
			} else {
				status[i] = 'O'
			}
			result.Close[i] = b.C * scale
			if prev >= 0 && a == first {
				up, down := feed.Limits(day, lastPrice, false)
				if b.C > up+1e-6 || b.C < down-1e-6 {
					result.Flags = append(result.Flags, Flag{day, "無已知權息且超出一般漲跌幅"})
				}
			}
		}
		prev, prevDay, lastPrice = b.I, day, b.C
	}
	if s.Bars[len(s.Bars)-1].I < start {
		return Series{}, fmt.Errorf("%s 僅有暖機名冊", s.Symbol)
	}
	if last := s.Bars[len(s.Bars)-1].I; last+1 < len(cal) {
		result.Flags = append(result.Flags, Flag{cal[last], "末次列入名冊，之後至訓練期末未再出現，原因待核"})
	}
	result.Status = string(status)
	return result, nil
}
