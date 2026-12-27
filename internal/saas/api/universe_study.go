package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"gorm.io/gorm"
	"quantsaas/internal/saas/store"
	feed "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
)

type action struct {
	FX, Split, Dividend    float64
	RawMultiplier          float64
	KnownMS                int64
	Blocked, NoBuy, NoSell bool
	Lot                    int
	FXKnownMS              int64
	Settlement             *float64
}
type universeSpec struct {
	Excluded, ObservationOnly []string
	LegacyID                  uint
	LegacyDigest              string
	History                   map[string][]memberInterval
	Calendar                  map[string]map[string]sessionOverride
	References                map[string]map[string]float64
	Trial                     u.Trial
	Search                    u.Search
	Manifests                 []string
	Members                   map[string]string
	Actions                   map[string]map[string]action
	Benchmark                 map[string]float64
	BaseCurrency              string
	Start, End, Role          string
}
type studyTask struct {
	spec              universeSpec
	explorer          *u.Explorer
	years             []int
	excluded, observe map[string]bool
	parts             map[int][]feed.Partition
	archive           feed.Archive
	kind              string
	cacheYear         int
	frames            []u.Frame
}

func studyBuilder(kind string) universeBuilder {
	return func(owner uint, input json.RawMessage) (universeTask, error) {
		s := &studyTask{archive: universeArchive(owner), parts: map[int][]feed.Partition{}, kind: kind}
		if e := decodeUniverse(input, &s.spec); e != nil {
			return nil, e
		}
		if e := s.spec.validateCalendar(); e != nil {
			return nil, e
		}
		spec := s.spec
		s.excluded = map[string]bool{}
		s.observe = map[string]bool{}
		for _, id := range spec.Excluded {
			s.excluded[id] = true
		}
		for _, id := range spec.ObservationOnly {
			s.observe[id] = true
		}
		from, e := time.Parse(time.DateOnly, spec.Start)
		if e != nil {
			return nil, e
		}
		until, e := time.Parse(time.DateOnly, spec.End)
		if e != nil || until.Before(from) {
			return nil, errors.New("研究期間無效")
		}
		if spec.Role != "train" && spec.Role != "validation" && spec.Role != "test" {
			return nil, errors.New("未指定資料角色")
		}
		if kind == "events" && spec.Role != "train" {
			return nil, errors.New("事件發現只允許在訓練期間")
		}
		if len(spec.Members) == 0 && len(spec.History) == 0 {
			return nil, errors.New("缺少已識別的股票集合")
		}
		if kind != "events" && (spec.Trial.Plan.Benchmark == "" || spec.BaseCurrency != "USD" && spec.BaseCurrency != "TWD") {
			return nil, errors.New("請提供基準與計價幣別")
		}
		s.explorer, e = u.NewExplorer(spec.Trial, spec.Search)
		if e != nil {
			return nil, e
		}
		if spec.Role != "train" && spec.Search.Method == "adaptive" && s.explorer.Count > 1 {
			return nil, errors.New("驗證或測驗不能以當期績效改動候選，請使用已凍結的候選集合")
		}
		for _, id := range spec.Manifests {
			m, e := s.archive.Open(id)
			if e != nil {
				return nil, e
			}
			for _, p := range m.Parts {
				if p.Year < from.Year() || p.Year > until.Year() {
					continue
				}
				if s.parts[p.Year] == nil {
					s.years = append(s.years, p.Year)
				}
				s.parts[p.Year] = append(s.parts[p.Year], p)
			}
		}
		sort.Ints(s.years)
		if len(s.years) == 0 {
			return nil, errors.New("無對應期間行情")
		}
		return s, nil
	}
}
func (s *studyTask) Count() int { return s.explorer.Count }
func (s *studyTask) load(year int) ([]u.Frame, error) {
	if s.cacheYear == year {
		return s.frames, nil
	}
	s.frames = nil
	s.cacheYear = 0
	days := map[string][]u.Price{}
	var dates []string
	for _, part := range s.parts[year] {
		rows, e := s.archive.Read(part)
		if e != nil {
			return nil, e
		}
		for _, q := range rows {
			if q.Date < s.spec.Start || q.Date > s.spec.End {
				continue
			}
			key := q.Market + "/" + q.Symbol
			span := s.spec.resolve(key, q.Date)
			id := span.ID
			if id == "" || s.excluded[id] {
				continue
			}
			act := s.spec.Actions[q.Date][id]
			if q.Basis != "raw" {
				if act.RawMultiplier <= 0 && s.kind != "events" {
					return nil, errors.New("需有依據的原價換算係數，不可直接混用拆股調整價")
				}
				if act.RawMultiplier > 0 {
					q.Open *= act.RawMultiplier
					q.High *= act.RawMultiplier
					q.Low *= act.RawMultiplier
					q.Close *= act.RawMultiplier
				}
			}
			if s.kind == "events" || q.Market == "TW" && s.spec.BaseCurrency == "TWD" || q.Market == "US" && s.spec.BaseCurrency == "USD" {
				act.FX = 1
			}
			if act.FX <= 0 {
				return nil, fmt.Errorf("%s %s 缺匯率", id, q.Date)
			}
			if days[q.Date] == nil {
				dates = append(dates, q.Date)
			}
			open, known, e := s.spec.session(q)
			if e != nil {
				return nil, e
			}
			if act.FXKnownMS > open && s.kind != "events" {
				return nil, fmt.Errorf("%s %s 開盤匯率尚不可知", id, q.Date)
			}
			if act.KnownMS > open && (act.Split != 0 || act.Dividend != 0 || act.Settlement != nil || act.RawMultiplier != 0) {
				return nil, fmt.Errorf("%s %s 公司行動時間不明", id, q.Date)
			}
			days[q.Date] = append(days[q.Date], u.Price{Groups: span.Groups, Last: span.Last, ObserveOnly: span.ObserveOnly || s.observe[id], NoBuy: act.NoBuy, NoSell: act.NoSell, Lot: act.Lot, Settlement: act.Settlement, Foreign: q.Market == "TW" && s.spec.BaseCurrency == "USD" || q.Market == "US" && s.spec.BaseCurrency == "TWD", OpenMS: open, KnownMS: max(known, act.KnownMS), Symbol: id, Market: q.Market, Tradable: !act.Blocked, Open: q.Open, Close: q.Close, High: q.High, Low: q.Low, FX: act.FX, Split: act.Split, Dividend: act.Dividend})
		}
	}
	sort.Strings(dates)
	for _, day := range dates {
		s.frames = append(s.frames, u.Frame{Day: day, Bars: days[day]})
	}
	s.cacheYear = year
	return s.frames, nil
}
func (s *studyTask) Restore(db *gorm.DB, r store.UniverseRun) error {
	if s.spec.Search.Method != "adaptive" && s.spec.Search.Method != "random" && s.spec.Search.Method != "uniform" {
		return nil
	}
	rows, e := db.Model(&store.UniverseResult{}).Select("step,summary").Where("run_id = ?", r.ID).Order("step").Rows()
	if e != nil {
		return e
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var step int
		var raw []byte
		var row studySummary
		if e = rows.Scan(&step, &raw); e != nil {
			return e
		}
		if json.Unmarshal(raw, &row) != nil || step != count || s.explorer.Next(step) != row.Index {
			return errors.New("已保存搜尋路徑不符")
		}
		if row.Score != nil {
			s.explorer.Observe(row.Index, *row.Score)
		}
		count++
	}
	if count != r.Done {
		return errors.New("已保存進度不符")
	}
	return rows.Err()
}

type studySummary struct {
	u.Metrics
	Score        *float64 `json:",omitempty"`
	Period, Role string
}

func (s *studyTask) Step(i int) (string, any, any, error) {
	idx := s.explorer.Next(i)
	state, value, detail, e := s.evaluate(idx, false)
	if e != nil {
		params, _ := s.explorer.Resolve(idx, &u.Trial{})
		return "failed", studySummary{Metrics: u.Metrics{Index: idx, Params: params, Error: e.Error()}, Role: s.spec.Role, Period: s.spec.Start + ".." + s.spec.End}, nil, nil
	}
	return state, value, detail, nil
}
func (s *studyTask) evaluate(idx int, detail bool) (string, any, any, error) {
	var trial u.Trial
	params, e := s.explorer.Resolve(idx, &trial)
	m := studySummary{Metrics: u.Metrics{Index: idx, Params: params}, Period: s.spec.Start + ".." + s.spec.End, Role: s.spec.Role}
	invalid := func(e error) (string, any, any, error) { m.Error = e.Error(); return "conflict", m, nil, nil }
	if e != nil {
		return invalid(e)
	}
	var trace any
	if s.kind == "events" {
		scan, err := u.NewEventScan(trial.Plan.Nodes, trial.Event)
		if err != nil {
			return invalid(err)
		}
		scan.Detail = detail
		n := 0
		for _, year := range s.years {
			chunk, e := s.load(year)
			if e != nil {
				return "", nil, nil, e
			}
			if err = scan.Add(chunk); err != nil {
				return invalid(err)
			}
			n += len(chunk)
		}
		if n == 0 {
			return "", nil, nil, errors.New("觀察範圍無行情")
		}
		result, e := scan.Result()
		if e != nil {
			return invalid(e)
		}
		m.Events = &result
		trace = result.Cases
	} else {
		book, e := u.NewBook(trial.Plan, detail)
		if e != nil {
			return invalid(e)
		}
		for _, year := range s.years {
			chunk, e := s.load(year)
			if e != nil {
				return "", nil, nil, e
			}
			for _, f := range chunk {
				if s.spec.Benchmark[f.Day] <= 0 {
					return "", nil, nil, fmt.Errorf("%s 缺基準", f.Day)
				}
				if e = book.Step(f, s.spec.Benchmark[f.Day]); e != nil {
					return invalid(e)
				}
			}
		}
		report := book.Result()
		if report.Days < 2 {
			return "", nil, nil, errors.New("回測有效日期不足")
		}
		trace = report.Ledger
		report.Ledger = nil
		report.Stats.Stocks = nil
		if len(s.spec.References) > 0 {
			report.References = map[string]u.Reference{}
			a, _ := time.Parse(time.DateOnly, report.First)
			z, _ := time.Parse(time.DateOnly, report.Last)
			for name, series := range s.spec.References {
				first, last := series[report.First], series[report.Last]
				if first <= 0 || last <= 0 {
					return "", nil, nil, fmt.Errorf("基準 %s 未涵蓋首尾", name)
				}
				annual := math.Pow(last/first, 365.25*24/z.Sub(a).Hours()) - 1
				report.References[name] = u.Reference{Annual: annual, Excess: report.Annual - annual}
			}
		}
		m.Performance = &report
	}
	score := m.Metrics.Score()
	if s.spec.Role == "train" && !math.IsInf(score, 0) && !math.IsNaN(score) {
		m.Score = &score
		s.explorer.Observe(idx, score)
	}
	if m.Events != nil {
		m.Events.Cases = nil
	}
	if !detail {
		trace = nil
	}
	return "valid", m, trace, nil
}
