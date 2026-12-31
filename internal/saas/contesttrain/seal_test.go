package contesttrain

import (
	"math"
	"os"
	"testing"

	feed "quantsaas/internal/saas/universefeed"
)

func TestTrainingPriceContinuity(t *testing.T) {
	cal := []string{"2012-12-28", "2013-01-02", "2013-01-03", "2013-01-04", "2013-01-07"}
	ev := func(day string, split, cash float64) feed.TrainingAction {
		return feed.TrainingAction{Symbol: "1111", Distribution: feed.Distribution{Day: day, Split: split, Dividend: cash}}
	}
	bar := func(i int, p float64) Bar { return Bar{i, "twse", p, p, p, p, 1} }
	s := Stock{"1111", []Bar{bar(0, 102), bar(1, 50), bar(2, 0), bar(3, 25)}, []feed.TrainingAction{ev("2013-01-01", 2, 2), ev(cal[2], 2, 0)}}
	got, e := Path(cal, s)
	if e != nil || len(got.Close) != 4 || got.Close[0] != 102 || got.Close[1] != 0 || got.Close[2] != 102 || got.Status != "SXSM" || len(got.Flags) != 3 || got.Flags[2].Day != cal[3] {
		t.Fatal(got, e)
	}
	s.Bars = []Bar{bar(0, 102), bar(1, 50), bar(4, 25)}
	got, e = Path(cal, s)
	if e != nil || got.Status != "SMMS" || len(got.Flags) != 3 || got.Flags[1].Day != cal[4] || got.Close[3] != 102 {
		t.Fatal(got, e)
	}
	s.Bars = []Bar{bar(0, 397), bar(1, 381.8)}
	a := ev(cal[1], 0, 12)
	a.PaidIssue = true
	a.Before = 397
	a.Reference = 381.8
	a.SignalFactor = 397 / 381.8
	s.Events = []feed.TrainingAction{a}
	got, e = Path(cal, s)
	if e != nil || math.Abs(got.Close[0]-397) > 1e-8 || got.Status != "SMMM" {
		t.Fatal(got, e)
	}
	s.Events = append(s.Events, a)
	if _, e = Path(cal, s); e == nil {
		t.Fatal("duplicate")
	}
	s.Events[1].Day = "2018-01-01"
	if _, e = Path(cal, s); e == nil {
		t.Fatal("holdout")
	}
	s.Events = s.Events[:1]
	s.Events[0].Incomplete = true
	if _, e = Path(cal, s); e == nil {
		t.Fatal("incomplete")
	}
}
func TestTrainingRepeatedFilings(t *testing.T) {
	x := feed.TrainingAction{Symbol: "3536", Before: 6.58, Reference: 13.33, Distribution: feed.Distribution{Official: "TWTAUU", Day: "2015-03-20", Split: .4934778797}}
	y := x
	y.PaidIssue = true
	y.SignalFactor = y.Before / y.Reference
	for _, list := range [][]feed.TrainingAction{{x, y, y}, {y, x, y}, {y, y, x}} {
		out, e := combineFilings(list)
		if e != nil || len(out) != 1 || out[0] != y {
			t.Fatal(out, e)
		}
	}
	y.Split = .88
	if _, e := combineFilings([]feed.TrainingAction{x, y}); e == nil {
		t.Fatal("conflicting filings")
	}
}

func TestTrainingIntegrity(t *testing.T) {
	root := t.TempDir()
	dir := account(root, ArchiveOwner)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	idx := Index{Edition: Edition, Calendar: []string{"2013-01-02"}, Members: []Entry{{"2330", "x"}}}
	id, e := store(dir, idx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Open(root, ArchiveOwner, id); e != nil {
		t.Fatal(e)
	}
	if _, e = Open(root, 2, id); e == nil {
		t.Fatal("another account")
	}
	if _, e = Open(root, 1, "../"+id); e == nil {
		t.Fatal("unsafe path")
	}
	for _, d := range []string{"2011-01-01", "2018-01-01", "2021-01-01", "2017-02-29"} {
		idx.Calendar[0] = d
		bad, _ := store(dir, idx)
		if _, e = Open(root, 1, bad); e == nil {
			t.Fatal(d)
		}
	}
	if e = os.WriteFile(dir+"/"+id+".json", []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Open(root, 1, id); e == nil {
		t.Fatal("modified source")
	}
	if _, _, e = Seal(root); e == nil {
		t.Fatal("no raw index")
	}
	for _, s := range []string{"0050", "9103", "1234A", "900A", "../1"} {
		if validID(s) {
			t.Fatal(s)
		}
	}
}
