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
	Upper, Lower           float64
	NoLimit                bool
	FX, Split, Dividend    float64
	RawMultiplier          float64
	KnownMS                int64
	Blocked, NoBuy, NoSell bool
	Lot                    int
	FXKnownMS              int64
	Settlement             *float64
}
type universeSpec struct {
	ReferenceKey              string
	Corporate                 map[string]feed.Corporate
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
	vintage              map[string]string
	previous             map[string]feed.Quote
	levels               map[string]float64
	baseLevel, prevLevel float64
	open                 map[string]map[string]bool
	issues               map[string]string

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
		if sealedSpec(s.spec) {
			return nil, errSealed
		}
		if e := s.spec.validateCalendar(); e != nil {
			return nil, e
		}
		s.vintage = map[string]string{}
		if s.spec.Corporate == nil {
			s.spec.Corporate = map[string]feed.Corporate{}
		}
		if s.spec.ReferenceKey != "" && kind != "events" && s.spec.ReferenceKey != s.spec.Trial.Plan.Benchmark {
			return nil, errors.New("基準代號已變更，請重新帶入行情")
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
			if sealedManifest(m) {
				return nil, errSealed
			}
			for _, p := range m.Parts {
				s.vintage[p.Hash] = time.UnixMilli(m.RetrievedMS).UTC().Format(time.DateOnly)
				if a := m.Corporate; a != nil && m.Request.Symbol != "" {
					k := p.Market + "/" + m.Request.Symbol
					if old := s.spec.Corporate[k]; old.Source == "" || old.Revision <= a.Revision && old.First > a.First && old.Last <= a.Last && (a.Audit != "" || old.Audit == "") {
						s.spec.Corporate[k] = *a
					}
				}
				if p.Year > until.Year() {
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
	if year == s.years[0] {
		s.previous = map[string]feed.Quote{}
		s.issues = map[string]string{}
		s.baseLevel = 0
		s.prevLevel = 0
	}
	s.levels = map[string]float64{}
	days := map[string][]u.Price{}
	type sample struct {
		q       feed.Quote
		vintage string
	}
	var samples []sample
	markets := map[string]map[string]bool{}
	var dates []string
	for _, part := range s.parts[year] {
		rows, e := s.archive.Read(part)
		if e != nil {
			return nil, e
		}
		for _, q := range rows {
			if sealed(q.Date, q.Date) {
				return nil, errSealed
			}
			if q.Date > s.spec.End {
				continue
			}
			if markets[q.Date] == nil {
				markets[q.Date] = map[string]bool{}
			}
			markets[q.Date][q.Market] = true
			k := q.Market + "/" + q.Symbol
			if k == s.spec.ReferenceKey || s.spec.Members[k] != "" || len(s.spec.History[k]) > 0 {
				samples = append(samples, sample{q, s.vintage[part.Hash]})
			}
		}
	}
	sort.Slice(samples, func(i, j int) bool {
		a, b := samples[i].q, samples[j].q
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		if a.Market != b.Market {
			return a.Market < b.Market
		}
		return a.Symbol < b.Symbol
	})
	for _, sample := range samples {
		q := sample.q
		key := q.Market + "/" + q.Symbol
		span := s.spec.resolve(key, q.Date)
		id := span.ID
		member := id != "" && !s.excluded[id]
		ref := key == s.spec.ReferenceKey && s.kind != "events"
		if !member && !ref {
			continue
		}
		if id == "" {
			id = key
		}
		act := s.spec.Actions[q.Date][id]
		prior := s.previous[key]
		if prior.Date == q.Date {
			return nil, fmt.Errorf("%s %s 行情重複", key, q.Date)
		}
		a := s.spec.Corporate[key]
		var signalFactor float64
		if q.Market == "TW" {
			if a.Source != "" && a.Audit == "" {
				s.warn("舊權息未經官方核對，請重新帶入 "+key, q.Date)
			}
			for _, n := range a.Notices {
				if n.First <= q.Date && (n.Last >= q.Date || prior.Date != "" && prior.Date < n.First) {
					s.warn(n.Reason+" "+key, q.Date)
				}
			}
			if !act.NoLimit && act.Upper == 0 && act.Lower == 0 {
				for _, v := range a.Events {
					if v.Day == q.Date && v.Official != "" {
						act.Upper = v.Upper
						act.Lower = v.Lower
						break
					}
				}
			}
		}
		if a.Source == "" || q.Date < a.First || q.Date > a.Last {
			s.warn("權息未覆蓋 "+key, q.Date)
		} else {
			if missing := a.MissingRatio(prior.Date, q.Date); act.Split == 0 && missing != "" {
				return nil, fmt.Errorf("%s %s 配股比例未完成，請補抓明細後重新帶入", key, missing)
			}
			split, dividend, mul := a.At(prior.Date, q.Date, sample.vintage)
			for _, v := range a.Events {
				if v.SignalFactor > 0 && !v.Incomplete && v.Day <= q.Date && (v.Day == q.Date || prior.Date != "" && v.Day > prior.Date) {
					if signalFactor == 0 {
						signalFactor = 1
					}
					signalFactor *= v.SignalFactor
				}
			}
			if act.Split == 0 {
				act.Split = split
			}
			if act.Dividend == 0 {
				act.Dividend = dividend
			}
			if act.RawMultiplier == 0 && sample.vintage >= q.Date {
				act.RawMultiplier = mul
			}
		}
		if act.Upper < 0 || act.Lower < 0 || act.Upper > 0 && act.Lower > act.Upper || act.NoLimit && (act.Upper != 0 || act.Lower != 0) {
			return nil, fmt.Errorf("%s %s 漲跌停設定無效", key, q.Date)
		}
		if act.Split < 0 || act.Dividend < 0 || act.RawMultiplier < 0 {
			return nil, fmt.Errorf("%s 權息設定無效", key)
		}
		if q.Basis != "raw" && act.RawMultiplier == 0 && s.kind == "events" {
			act.Split = 0
			s.warn("事件僅使用拆股調整價 "+key, q.Date)
		}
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
		if q.Date < s.spec.Start && act.FX <= 0 {
			if !ref {
				act.FX = 1
			}
		}
		if act.FX <= 0 && q.Date >= s.spec.Start {
			return nil, fmt.Errorf("%s %s 缺匯率", id, q.Date)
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
		s.previous[key] = q
		if ref {
			if s.baseLevel == 0 {
				s.baseLevel = q.Close
			} else {
				ratio := act.Split
				if ratio == 0 {
					ratio = 1
				}
				s.baseLevel *= ratio * (q.Close + act.Dividend) / prior.Close
			}
			s.levels[q.Date] = s.baseLevel * act.FX
		}
		if !member {
			continue
		}

		if q.Volume <= 0 {
			s.warn("成交量缺失或零，禁止成交 "+key, q.Date)
		}
		if q.Market == "TW" && !act.NoLimit && act.Upper == 0 && act.Lower == 0 {
			ratio := act.Split
			if ratio == 0 {
				ratio = 1
			}
			act.Upper, act.Lower = feed.Limits(q.Date, prior.Close/ratio-act.Dividend, a.Instrument == "ETF")
			if act.Upper == 0 || q.High > act.Upper+1e-6 || q.Low < act.Lower-1e-6 {
				if prior.Date != "" || q.Date > s.spec.Start {
					s.warn("無法推算漲跌停 "+key, q.Date)
				}
				act.Upper = 0
				act.Lower = 0
			}
		}
		days[q.Date] = append(days[q.Date], u.Price{Volume: q.Volume, SignalFactor: signalFactor, Upper: act.Upper, Lower: act.Lower, Groups: span.Groups, Last: span.Last, ObserveOnly: span.ObserveOnly || s.observe[id], NoBuy: act.NoBuy, NoSell: act.NoSell, Lot: act.Lot, Settlement: act.Settlement, Foreign: q.Market == "TW" && s.spec.BaseCurrency == "USD" || q.Market == "US" && s.spec.BaseCurrency == "TWD", OpenMS: open, KnownMS: max(known, act.KnownMS), Symbol: id, Market: q.Market, Tradable: !act.Blocked, Open: q.Open, Close: q.Close, High: q.High, Low: q.Low, FX: act.FX, Split: act.Split, Dividend: act.Dividend})
	}
	needed := map[string]bool{}
	for k := range s.spec.Members {
		if len(k) > 2 {
			needed[k[:2]] = true
		}
	}
	for k := range s.spec.History {
		if len(k) > 2 {
			needed[k[:2]] = true
		}
	}
	for m, calendar := range s.spec.Calendar {
		for day, session := range calendar {
			if len(day) != 10 || day[:4] != fmt.Sprint(year) || day > s.spec.End {
				continue
			}
			if session.Closed {
				delete(markets[day], m)
				continue
			}
			if markets[day] == nil {
				markets[day] = map[string]bool{}
			}
			markets[day][m] = true
		}
	}
	for day, ms := range markets {
		for m := range needed {
			if ms[m] && !s.spec.Calendar[m][day].Closed {
				dates = append(dates, day)
				break
			}
		}
	}
	s.open = markets
	sort.Strings(dates)
	if s.kind != "events" {
		if e := s.align(dates, markets, year); e != nil {
			return nil, e
		}
	}
	for _, day := range dates {
		if len(days[day]) == 0 && day >= s.spec.Start {
			s.warn("股票集合缺報", day)
		}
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
	Warnings []string `json:",omitempty"`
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
			scan.Start = s.spec.Start
			if err = scan.Add(chunk); err != nil {
				return invalid(err)
			}
			for _, f := range chunk {
				if f.Day >= s.spec.Start {
					n += len(f.Bars)
				}
			}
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
		observed := 0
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
				book.Markets(s.open[f.Day])
				if f.Day < s.spec.Start {
					if e = book.Warm(f); e != nil {
						return invalid(e)
					}
					continue
				}
				observed += len(f.Bars)
				if s.levels[f.Day] <= 0 {
					return "", nil, nil, fmt.Errorf("%s 缺基準", f.Day)
				}
				if e = book.Step(f, s.levels[f.Day]); e != nil {
					return invalid(e)
				}
			}
		}
		report := book.Result()
		if report.Days < 2 || observed == 0 {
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
		if report.ColdStarts > 0 {
			m.Warnings = append(m.Warnings, fmt.Sprintf("%s 起始暖機不足 %d 檔（至少 %d 根），績效待核", report.First, report.ColdStarts, report.RequiredBars))
		}
		if report.Last < s.spec.End {
			m.Warnings = append(m.Warnings, "最後可估值日 "+report.Last+"，請核對期末休市或缺報")
		}
		m.Performance = &report
	}
	for k, dates := range s.issues {
		m.Warnings = append(m.Warnings, k+" "+dates)
	}
	sort.Strings(m.Warnings)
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

func (s *studyTask) warn(key, day string) {
	if old := s.issues[key]; old != "" {
		if old == day {
			return
		}
		day = old[:10] + "…" + day
	}
	s.issues[key] = day
}

// Never backfill from a later quote. Explicit holidays permit carry.
// Uncertain closures and missing benchmark sessions remain visible.
func (s *studyTask) align(dates []string, markets map[string]map[string]bool, year int) error {
	market := s.spec.ReferenceKey
	if market == "" {
		market = s.spec.Trial.Plan.Benchmark
		for d, v := range s.spec.Benchmark {
			if len(d) == 10 && d[:4] == fmt.Sprint(year) && d <= s.spec.End {
				s.levels[d] = v
			}
		}
		if len(dates) > 0 {
			s.warn("外部基準須自行確認含息及幣別", dates[0])
		}
	}
	if len(market) < 3 || market[2] != '/' {
		market = ""
	} else {
		market = market[:2]
	}
	var keys []string
	for d := range s.levels {
		keys = append(keys, d)
	}
	sort.Strings(keys)
	j := 0
	for _, d := range dates {
		for j < len(keys) && keys[j] <= d {
			s.prevLevel = s.levels[keys[j]]
			j++
		}
		if d < s.spec.Start {
			continue
		}
		if s.levels[d] > 0 {
			continue
		}
		if s.prevLevel <= 0 {
			return fmt.Errorf("%s 缺起始基準，不能用未來行情回填", d)
		}
		session, known := s.spec.Calendar[market][d]
		if !session.Closed {
			if markets[d][market] || known || market == "" {
				s.warn("基準缺報，暫沿用前值，績效待核", d)
			} else {
				s.warn("基準市場無報價，休市待核", d)
			}
		}
		s.levels[d] = s.prevLevel
	}
	if j < len(keys) {
		s.prevLevel = s.levels[keys[len(keys)-1]]
	}
	return nil
}
