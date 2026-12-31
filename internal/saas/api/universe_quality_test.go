package api

import (
	"context"
	"encoding/json"
	"math"
	"os"
	feed "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
	"strings"
	"testing"
	"time"
)

func TestUniverseCorporateWindow(t *testing.T) {
	t.Chdir(t.TempDir())
	var s universeSpec
	if err := json.Unmarshal([]byte(`{"Trial":{"Plan":{"Capital":1000,"Benchmark":"test","Overlap":"reject","Gap":"cash","Nodes":[{"ID":"c","Op":"close"},{"ID":"yes","Op":"constant","Value":1},{"ID":"no","Op":"constant"}],"Routes":[{"When":"yes","Model":{"Rule":"or","Missing":"skip","Engines":[{"Entry":"or","Exit":"and","Factors":[{"Entry":"yes","Exit":"no"}]}]}}],"Allocation":{"Score":"c","Weight":"yes","Exposure":"yes","Compare":"eligible","Shortage":"cash","Schedule":"daily","Limit":1}}},"Search":{"Method":"adaptive","Budget":2,"Axes":[{"Path":"Plan.Allocation.Limit","Values":[1,2]}]},"Members":{"TW/X":"X"},"BaseCurrency":"TWD","Start":"2020-01-01","End":"2020-01-03","Role":"train"}`), &s); err != nil {
		t.Fatal(err)
	}
	s.Search = u.Search{Method: "full"}
	s.ReferenceKey = "TW/X"
	s.Trial.Plan.Benchmark = s.ReferenceKey
	s.Role = "test"
	s.Start = "2020-01-02"
	s.End = "2020-01-06"
	a := feed.Corporate{Source: "fixture", First: "2020-01-01", Last: s.End, Events: []feed.Distribution{{Day: "2020-01-03", Split: 4}, {Day: s.End, Dividend: 1}}}
	b := feed.Batch{Corporate: &a}
	for i, d := range []string{"2020-01-01", "2020-01-02", "2020-01-06"} {
		p := 100.
		if i == 2 {
			p = 24
		}
		b.Quotes = append(b.Quotes, feed.Quote{Volume: 1000000, Date: d, Market: "TW", Symbol: "X", Source: "finmind-tw", Basis: "raw", Open: p, High: p, Low: p, Close: p})
	}
	h, err := universeArchive(1).Save(feed.Request{Source: "finmind-tw", Symbol: "X", Date: a.First, End: a.Last}, b)
	if err != nil {
		t.Fatal(err)
	}
	s.Manifests = []string{h}
	raw, _ := json.Marshal(s)
	task, err := studyBuilder("portfolio")(1, raw)
	if err != nil {
		t.Fatal(err)
	}
	state, out, tr, err := task.(*studyTask).evaluate(0, true)
	if err != nil || state != "valid" {
		t.Fatal(err, out)
	}
	p := out.(studySummary).Performance
	if p.WarmDays != 1 || p.Days != 2 || p.Trades < 1 || math.Abs(p.Equity-1000) > 1e-7 || math.Abs(p.Reference) > 1e-7 || math.Abs(tr.([]u.Ledger)[1].Signals["c"]["X"]-100) > 1e-7 {
		t.Fatal(p, tr)
	}
	s.BaseCurrency = "USD"
	s.Actions = map[string]map[string]action{s.Start: {"X": {FX: .03}}, s.End: {"X": {FX: .032}}}
	raw, _ = json.Marshal(s)
	task, err = studyBuilder("portfolio")(1, raw)
	if err != nil {
		t.Fatal(err)
	}
	state, out, tr, err = task.(*studyTask).evaluate(0, true)
	if err != nil || state != "valid" {
		t.Fatal(err, out)
	}
	l := tr.([]u.Ledger)
	if math.Abs(l[1].Benchmark/l[0].Benchmark-.032/.03) > 1e-8 {
		t.Fatal(l)
	}
	s.Trial.Plan.Nodes = append(s.Trial.Plan.Nodes, u.Expr{ID: "slow", Op: "sma", N: 200, Args: []string{"c"}})
	s.Trial.Plan.Allocation.Score = "slow"
	raw, _ = json.Marshal(s)
	task, err = studyBuilder("portfolio")(1, raw)
	if err != nil {
		t.Fatal(err)
	}
	state, out, _, err = task.(*studyTask).evaluate(0, false)
	if err != nil || state != "valid" || out.(studySummary).Performance.ColdStarts != 1 || len(out.(studySummary).Warnings) == 0 {
		t.Fatal(err, out)
	}
}
func TestUniverseReferenceCalendar(t *testing.T) {
	s := studyTask{spec: universeSpec{Start: "2020-01-01", End: "2020-01-03", ReferenceKey: "TW/X", Calendar: map[string]map[string]sessionOverride{"TW": {"2020-01-02": {Closed: true}}}}, issues: map[string]string{}, levels: map[string]float64{"2020-01-01": 100}}
	err := s.align([]string{"2020-01-01", "2020-01-02", "2020-01-03"}, map[string]map[string]bool{"2020-01-03": {"TW": true}}, 2020)
	if err != nil || s.levels["2020-01-02"] != 100 || len(s.issues) != 1 {
		t.Fatal(err, s.issues)
	}
}

// Compare pre- and post-split prices against real raw trading ranges,
// and compare reference return to the held split-adjusted share count.
func TestUniverseLiveSplit(t *testing.T) {
	if os.Getenv("U4_LIVE") != "1" {
		t.Skip()
	}
	t.Chdir(t.TempDir())
	for _, x := range []struct {
		market, symbol, source, start, end, currency string
		low, high                                    float64
	}{
		{"TW", "0050", "finmind-tw", "2025-06-09", "2025-06-18", "TWD", 170, 210},
		{"US", "AAPL", "finmind-us", "2020-08-27", "2020-08-31", "USD", 450, 550},
	} {
		r := feed.Request{Source: x.source, Symbol: x.symbol, Date: x.start, End: x.end}
		time.Sleep(reserveFeed(r.Source))
		b, e := (feed.Client{}).Fetch(r, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		key := x.market + "/" + x.symbol
		a, e := feed.Actions(context.Background(), key, x.start, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		b.Corporate = &a
		hash, e := universeArchive(1).Save(r, b)
		if e != nil {
			t.Fatal(e)
		}
		var s universeSpec
		if e = json.Unmarshal([]byte(`{"Trial":{"Plan":{"Capital":1000,"Benchmark":"test","Overlap":"reject","Gap":"cash","Nodes":[{"ID":"c","Op":"close"},{"ID":"yes","Op":"constant","Value":1},{"ID":"no","Op":"constant"}],"Routes":[{"When":"yes","Model":{"Rule":"or","Missing":"skip","Engines":[{"Entry":"or","Exit":"and","Factors":[{"Entry":"yes","Exit":"no"}]}]}}],"Allocation":{"Score":"c","Weight":"yes","Exposure":"yes","Compare":"eligible","Shortage":"cash","Schedule":"daily","Limit":1}}},"Search":{"Method":"adaptive","Budget":2,"Axes":[{"Path":"Plan.Allocation.Limit","Values":[1,2]}]},"Members":{"TW/X":"X"},"BaseCurrency":"TWD","Start":"2020-01-01","End":"2020-01-03","Role":"train"}`), &s); e != nil {
			t.Fatal(e)
		}
		s.Members = map[string]string{key: key}
		s.ReferenceKey = key
		s.Trial.Plan.Benchmark = key
		s.BaseCurrency = x.currency
		s.Start = x.start
		s.End = x.end
		s.Manifests = []string{hash}
		s.Search = u.Search{Method: "full"}
		raw, _ := json.Marshal(s)
		task, e := studyBuilder("portfolio")(1, raw)
		if e != nil {
			t.Fatal(e)
		}
		state, out, detail, e := task.(*studyTask).evaluate(0, true)
		if e != nil || state != "valid" {
			t.Fatal(state, e, out)
		}
		l := detail.([]u.Ledger)
		if len(l) < 3 {
			t.Fatal(key, len(l))
		}
		last := l[len(l)-1]
		before := l[len(l)-2]
		ref := before.Marks[key]
		if ref < x.low || ref > x.high || last.Actions[key].Split != 4 || math.Abs(last.Benchmark/before.Benchmark-last.Marks[key]*4/ref) > 1e-8 || math.Abs(last.Equity/before.Equity-last.Benchmark/before.Benchmark) > 1e-8 {
			t.Fatal(key, ref, last.Marks[key], last.Actions[key].Split, last.Benchmark, before.Benchmark, last.Equity, before.Equity)
		}
		t.Logf("%s %s %.3f -> %s %.3f equity ratio %.6f reference %.6f", key, before.Day, ref, last.Day, last.Marks[key], last.Equity/before.Equity, last.Benchmark/before.Benchmark)
	}
}

func TestUniversePaidRights(t *testing.T) {
	t.Chdir(t.TempDir())
	var s universeSpec
	if err := json.Unmarshal([]byte(`{"Trial":{"Plan":{"Capital":404,"Lot":1,"Benchmark":"test","Overlap":"reject","Gap":"cash","Nodes":[{"ID":"c","Op":"close"},{"ID":"yes","Op":"constant","Value":1},{"ID":"no","Op":"constant"}],"Routes":[{"When":"yes","Model":{"Rule":"or","Missing":"skip","Engines":[{"Entry":"or","Exit":"and","Factors":[{"Entry":"yes","Exit":"no"}]}]}}],"Allocation":{"Score":"c","Weight":"yes","Exposure":"yes","Compare":"eligible","Shortage":"cash","Schedule":"daily","Limit":1}}},"Search":{"Method":"adaptive","Budget":2,"Axes":[{"Path":"Plan.Allocation.Limit","Values":[1,2]}]},"Members":{"TW/8478":"8478"},"BaseCurrency":"TWD","Start":"2020-01-01","End":"2020-01-03","Role":"train"}`), &s); err != nil {
		t.Fatal(err)
	}
	s.Start, s.End = "2019-07-08", "2019-07-10"
	s.Search = u.Search{Method: "full"}
	s.ReferenceKey = "TW/8478"
	s.Trial.Plan.Benchmark = s.ReferenceKey
	a := feed.Corporate{First: s.Start, Last: s.End, Source: "TWSE", Audit: "TWT49U", Revision: feed.ActionRevision, Events: []feed.Distribution{{Day: s.End, Official: "TWT49U", Dividend: 12, PaidIssue: true, SignalFactor: 397 / 381.8}}, Notices: []feed.Notice{{First: s.End, Last: s.End, Reason: "不認購"}}}
	if os.Getenv("U7") == "1" {
		t.Skip("驗收二封存期間禁止實際案例重跑")

		var err error
		a, err = feed.ActionsThrough(context.Background(), s.ReferenceKey, s.Start, s.End, time.Now())
		if err != nil || len(a.Pending) > 0 {
			t.Fatal(err, a.Pending)
		}
	}
	for _, closePx := range []float64{381.8, 394} {
		b := feed.Batch{Corporate: &a}
		for i, r := range [][4]float64{{403, 404.5, 392.5, 403}, {404, 404, 394, 397}, {390, 403.5, math.Min(closePx, 390), closePx}} {
			b.Quotes = append(b.Quotes, feed.Quote{Volume: 1000000, Market: "TW", Symbol: "8478", Source: "finmind-tw", Basis: "raw", Date: []string{s.Start, "2019-07-09", s.End}[i], Open: r[0], High: r[1], Low: r[2], Close: r[3]})
		}
		h, err := universeArchive(1).Save(feed.Request{Source: "finmind-tw", Symbol: "8478", Date: s.Start, End: s.End}, b)
		if err != nil {
			t.Fatal(err)
		}
		s.Manifests = []string{h}
		raw, _ := json.Marshal(s)
		task, err := studyBuilder("portfolio")(1, raw)
		if err != nil {
			t.Fatal(err)
		}
		state, out, tr, err := task.(*studyTask).evaluate(0, true)
		if err != nil || state != "valid" {
			t.Fatal(err, state, out)
		}
		l := tr.([]u.Ledger)
		last := l[len(l)-1]
		signal := last.Signals["c"]["8478"]
		t.Log(state, closePx, last.Equity, last.Income, signal, out.(studySummary).Warnings)
		if last.Held["8478"] != 1 || last.Income["8478"] != 12 || math.Abs(last.Equity-closePx-12) > 1e-7 || math.Abs(signal-closePx*397/381.8) > 1e-7 || !strings.Contains(strings.Join(out.(studySummary).Warnings, ""), "不認購") {
			t.Fatal(last)
		}
	}
}
